// MacCast's local, single-purpose power helper. No network listener, no command
// arguments from clients, no modifications to the user's idle-sleep timers.
package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/ebitengine/purego"
)

const socketPath = "/var/run/local.maccast.lid.sock"
const marker = "/var/db/local.maccast.lid.active"
const appPath = "/Applications/MacCast.app/Contents/MacOS/MacCast"

func pm(args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/usr/bin/pmset", args...)
	cmd.Env = []string{"PATH=/usr/bin:/bin:/usr/sbin:/sbin", "LC_ALL=C"}
	b, e := cmd.Output()
	return string(b), e
}
func get() (bool, error) {
	s, e := pm("-g")
	if e != nil {
		return false, e
	}
	return readStatus(s)
}
func set(on bool) error {
	value := "0"
	if on {
		value = "1"
	}
	_, e := pm("-a", "disablesleep", value)
	return e
}
func mark(on bool) error {
	if !on {
		e := os.Remove(marker)
		if os.IsNotExist(e) {
			return nil
		}
		return e
	}
	f, e := os.OpenFile(marker, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	defer f.Close()
	if _, e = f.WriteString("restore-default\n"); e != nil {
		return e
	}
	return f.Sync()
}

var (
	info             func() uintptr
	source           func(uintptr) uintptr
	equal            func(uintptr, uintptr) bool
	cfRelease        func(uintptr)
	cfString         func(uintptr, string, uint32) uintptr
	createAssertion  func(uintptr, uint32, uintptr, *uint32) int32
	releaseAssertion func(uint32) int32
	matchService     func(string) uintptr
	getService       func(uint32, uintptr) uint32
	getProperty      func(uint32, uintptr, uintptr, uint32) uintptr
	releaseService   func(uint32) int32
	cfType           func(uintptr) uintptr
	booleanType      func() uintptr
	booleanValue     func(uintptr) bool
	lidKey           uintptr
	procPath         func(int32, *byte, uint32) int32
	acName, reason   uintptr
	prevent          [2]uintptr
	assertions       [2]uint32
)

func setup() {
	kit, e := purego.Dlopen("/System/Library/Frameworks/IOKit.framework/IOKit", purego.RTLD_NOW)
	if e != nil {
		panic(e)
	}
	cf, e := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", purego.RTLD_NOW)
	if e != nil {
		panic(e)
	}
	proc, e := purego.Dlopen("/usr/lib/libproc.dylib", purego.RTLD_NOW)
	if e != nil {
		panic(e)
	}
	purego.RegisterLibFunc(&procPath, proc, "proc_pidpath")
	purego.RegisterLibFunc(&info, kit, "IOPSCopyPowerSourcesInfo")
	purego.RegisterLibFunc(&source, kit, "IOPSGetProvidingPowerSourceType")
	purego.RegisterLibFunc(&equal, cf, "CFEqual")
	purego.RegisterLibFunc(&cfRelease, cf, "CFRelease")
	purego.RegisterLibFunc(&cfString, cf, "CFStringCreateWithCString")
	purego.RegisterLibFunc(&createAssertion, kit, "IOPMAssertionCreateWithName")
	purego.RegisterLibFunc(&releaseAssertion, kit, "IOPMAssertionRelease")
	purego.RegisterLibFunc(&matchService, kit, "IOServiceMatching")
	purego.RegisterLibFunc(&getService, kit, "IOServiceGetMatchingService")
	purego.RegisterLibFunc(&getProperty, kit, "IORegistryEntryCreateCFProperty")
	purego.RegisterLibFunc(&releaseService, kit, "IOObjectRelease")
	lidKey = cfString(0, "AppleClamshellState", 0x08000100)
	purego.RegisterLibFunc(&cfType, cf, "CFGetTypeID")
	purego.RegisterLibFunc(&booleanType, cf, "CFBooleanGetTypeID")
	purego.RegisterLibFunc(&booleanValue, cf, "CFBooleanGetValue")
	acName = cfString(0, "AC Power", 0x08000100)
	prevent[0] = cfString(0, "PreventSystemSleep", 0x08000100)
	prevent[1] = cfString(0, "PreventUserIdleDisplaySleep", 0x08000100)
	reason = cfString(0, "MacCast connected 2K display", 0x08000100)
}

// A missing lid sensor must not enable the extra transition interval.
func lidClosed() bool {
	match := matchService("IOPMrootDomain")
	if match == 0 {
		return false
	}
	service := getService(0, match) // consumes match
	if service == 0 {
		return false
	}
	defer releaseService(service)
	value := getProperty(service, lidKey, 0, 0)
	if value == 0 {
		return false
	}
	defer cfRelease(value)
	return cfType(value) == booleanType() && booleanValue(value)
}
func powered() bool {
	snapshot := info()
	if snapshot == 0 {
		return false
	}
	defer cfRelease(snapshot)
	name := source(snapshot)
	return name != 0 && equal(name, acName)
}
func hold(on bool) bool {
	for i, kind := range prevent {
		if on && assertions[i] == 0 {
			var id uint32
			if rc := createAssertion(kind, 255, reason, &id); rc != 0 || id == 0 {
				fmt.Fprintf(os.Stderr, "power assertion %d failed: %#x\n", i, uint32(rc))
				return false
			}
			assertions[i] = id
		} else if !on && assertions[i] != 0 {
			releaseAssertion(assertions[i])
			assertions[i] = 0
		}
	}
	return true
}

// The socket is mode 0600 for the installing user. Also check the peer's
// kernel-reported executable and the hash pinned during administrator approval.
func match(c *net.UnixConn, digest string) bool {
	raw, e := c.SyscallConn()
	if e != nil {
		return false
	}
	var pid int
	err := raw.Control(func(fd uintptr) { pid, e = syscall.GetsockoptInt(int(fd), 0, 2) })
	if err != nil || e != nil || pid <= 0 {
		return false
	}
	var buf [4096]byte
	n := procPath(int32(pid), &buf[0], uint32(len(buf)))
	if n <= 0 || n >= int32(len(buf)) {
		return false
	}
	if buf[n-1] == 0 {
		n--
	}
	if string(buf[:n]) != appPath {
		return false
	}
	f, e := os.Open(appPath)
	if e != nil {
		return false
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil || !st.Mode().IsRegular() || st.Size() > 64<<20 {
		return false
	}
	h := sha256.New()
	if _, e = io.Copy(h, f); e != nil {
		return false
	}
	return hex.EncodeToString(h.Sum(nil)) == digest
}

// Only a heartbeat session needs to restore power settings on disconnect.
func serve(c *net.UnixConn, l *lease, digest string) bool {
	defer c.Close()
	if !match(c, digest) {
		return false
	}
	var b [1]byte
	heartbeat := false
	for {
		c.SetReadDeadline(time.Now().Add(8 * time.Second))
		if _, e := io.ReadFull(c, b[:]); e != nil {
			break
		}
		if !heartbeat && b[0] == 'S' {
			b[0] = l.probe(powered())
			c.SetWriteDeadline(time.Now().Add(time.Second))
			c.Write(b[:])
			return false
		}
		if b[0] != 'H' {
			break
		}
		heartbeat = true
		ac := powered()
		b[0] = l.heartbeat(ac, ac && lidClosed())
		c.SetWriteDeadline(time.Now().Add(time.Second))
		if _, e := c.Write(b[:]); e != nil || b[0] == 'E' {
			break
		}
	}
	return heartbeat
}
func run() error {
	if os.Geteuid() != 0 || len(os.Args) != 3 || len(os.Args[2]) != 64 {
		return errors.New("invalid install")
	}
	uid, e := strconv.Atoi(os.Args[1])
	if e != nil || uid < 1 {
		return errors.New("invalid uid")
	}
	l := lease{powerOps: powerOps{
		read: get, set: set, mark: mark, hold: hold,
		pause: func() { time.Sleep(150 * time.Millisecond) },
		note:  func(s string) { fmt.Fprintln(os.Stderr, s) },
	}}
	if _, e := os.Lstat(marker); e == nil {
		l.owned = true
		if err := l.restore(); err != nil {
			fmt.Fprintln(os.Stderr, "startup restore:", err)
		}
	} else if !os.IsNotExist(e) {
		return e
	}
	setup()
	syscall.Umask(0077)
	if s, e := os.Lstat(socketPath); e == nil {
		if s.Mode()&os.ModeSocket == 0 {
			return errors.New("unexpected socket path")
		}
		if err := os.Remove(socketPath); err != nil {
			return err
		}
	}
	ln, e := net.ListenUnix("unix", &net.UnixAddr{Name: socketPath, Net: "unix"})
	if e != nil {
		return e
	}
	defer ln.Close()
	if e = os.Chmod(socketPath, 0600); e != nil {
		return e
	}
	if e = os.Chown(socketPath, uid, -1); e != nil {
		return e
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	context.AfterFunc(ctx, func() { ln.Close() })
	for {
		c, e := ln.AcceptUnix()
		if e != nil {
			if ctx.Err() != nil {
				return nil
			}
			return e
		}
		cancel := context.AfterFunc(ctx, func() { c.Close() })
		heartbeat := serve(c, &l, os.Args[2])
		cancel()
		if heartbeat {
			if err := l.restore(); err != nil {
				return err
			}
		}
		if ctx.Err() != nil {
			return nil
		}
	}
}
func main() {
	if e := run(); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
