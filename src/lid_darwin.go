package main

import (
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode"
)

const lidSocket = "/var/run/local.maccast.lid.sock"
const lidPlist = "/Library/LaunchDaemons/local.maccast.lid.plist"
const lidApp = "/Applications/MacCast.app/Contents/MacOS/MacCast"

var lidDigest string // sha256 of the packaged helper, pinned by the build
var lidStatus, lidInstall, lidRemove, lidLast ID
var lidBusy bool

func willSleep(_ ID, _ SEL, _ ID) {
	if d := currentCapture.Load(); d != nil && d.lidState != 0 {
		d.sleepAt = time.Since(d.began).Milliseconds()
	}
}

func lidLabel(s string) { call(lidStatus, "setTitle:", ns("合盖 · "+s)) }
func lidLastStop(reason string) {
	call(lidLast, "setTitle:", ns("上次直连 · "+reason))
	call(lidLast, "setHidden:", false)
}
func lidIdle() {
	if lidBusy {
		return
	}
	if load("autolid") == "1" {
		lidLabel("正在检查助手…")
		go probeLid()
	} else {
		lidLabel("未启用")
	}
}

func lidRequest(c net.Conn, command byte) byte {
	b := [1]byte{command}
	_, err := c.Write(b[:])
	if err == nil {
		_, err = io.ReadFull(c, b[:])
	}
	if err == nil {
		return b[0]
	}
	if command == 'S' && (errors.Is(err, io.EOF) || errors.Is(err, syscall.ECONNRESET) || errors.Is(err, syscall.EPIPE)) {
		return 'M'
	}
	return 'E'
}

func probeLid() {
	// launchctl may return before the daemon has bound its socket.
	until := time.Now().Add(1500 * time.Millisecond)
	state := byte('D')
	for {
		c, err := net.DialTimeout("unix", lidSocket, 500*time.Millisecond)
		if err == nil {
			c.SetDeadline(time.Now().Add(3 * time.Second))
			state = lidRequest(c, 'S')
			c.Close()
			break
		}
		if time.Now().After(until) {
			break
		}
		time.Sleep(150 * time.Millisecond)
	}
	actions <- func() {
		if !lidBusy && currentCapture.Load() == nil && load("autolid") == "1" {
			lidLabel(lidMessage(state))
		}
	}
}

func lidInstalled() bool {
	resolve := func(path string) string {
		if resolved, err := filepath.EvalSymlinks(path); err == nil {
			return resolved
		}
		return path
	}
	path, err := os.Executable()
	return err == nil && resolve(path) == resolve(lidApp)
}

func lidAsk() {
	if inDialog || lidBusy || load("autolid") != "" || load("trusted") == "" {
		return
	}
	if !lidInstalled() {
		lidLabel("请先移到「应用程序」")
		return
	}
	save("autolid", "off")
	lidClick(0, 0, lidInstall)
}
func lidClick(_ ID, _ SEL, item ID) {
	if lidBusy {
		return
	}
	if currentCapture.Load() != nil {
		notice("请先停止直连投屏", "结束投屏后可以安装或移除合盖助手。")
		return
	}
	remove := item == lidRemove
	if !remove && !lidInstalled() {
		notice("请先安装 MacCast", "将 MacCast.app 移到「应用程序」文件夹并重新打开。")
		return
	}
	title, desc, button := "启用自动合盖投屏？", "首次安装本机助手需要管理员授权。接电且扩展屏传输正常时，助手会暂时禁止系统睡眠。断开、拔电或接收端停止响应后自动恢复。请保持散热，勿在包中合盖投屏。以后无需每次确认。", "安装并启用"
	if remove {
		title, desc, button = "移除合盖助手？", "将恢复由 MacCast 更改的睡眠设置，并移除系统助手。", "移除"
	}
	if _, ok := dialog(title, desc, button, false); !ok {
		return
	}
	lidBusy = true
	lidLabel("等待管理员授权…")
	go func() {
		script, err := powerScript(remove)
		var out []byte
		if err == nil {
			// Authorization is performed by macOS. The app does not handle passwords.
			out, err = exec.Command("/usr/bin/osascript", "-e", "on run argv", "-e", "do shell script (item 1 of argv) with administrator privileges", "-e", "end run", "--", script).CombinedOutput()
		}
		actions <- func() {
			lidBusy = false
			if err != nil {
				detail := string(out)
				if strings.Contains(detail, "-128") || strings.Contains(detail, "User canceled") {
					lidLabel("已取消授权")
					return
				}
				if strings.TrimSpace(detail) == "" {
					detail = err.Error()
				}
				detail = strings.Join(strings.FieldsFunc(detail, func(r rune) bool {
					return !unicode.IsPrint(r) || unicode.IsSpace(r)
				}), " ")
				if r := []rune(detail); len(r) > 180 {
					detail = string(r[:180]) + "…"
				}
				lidLabel("授权未完成，请检查设置")
				if !inDialog {
					prompt(func() {
						notice("合盖助手操作未完成", "请先开盖使用。可以稍后重新授权，普通投屏仍可使用。\n\n"+detail)
					})
				}
				return
			}
			value := "1"
			if remove {
				value = "off"
			}
			if save("autolid", value) != nil {
				lidLabel("无法保存合盖设置")
				return
			}
			lidIdle()
		}
	}()
}

// Only fixed paths, numeric UID and validated build hashes enter the root script.
func powerScript(remove bool) (string, error) {
	const pre = `set -eu
export PATH=/usr/bin:/bin:/usr/sbin:/sbin
umask 022
helper=/Library/PrivilegedHelperTools/local.maccast.lid
plist=/Library/LaunchDaemons/local.maccast.lid.plist
marker=/var/db/local.maccast.lid.active
job=system/local.maccast.lid
`
	const stop = `if /bin/launchctl print "$job" >/dev/null 2>&1; then
 /bin/launchctl bootout "$job" || true
 i=0
 while /bin/launchctl print "$job" >/dev/null 2>&1; do
  [ "$i" -lt 20 ] || exit 1
  /bin/sleep 0.25
  i=$((i+1))
 done
else
 /bin/launchctl bootout system "$plist" >/dev/null 2>&1 || true
fi
if [ -f "$marker" ]; then
 /usr/bin/pmset -a disablesleep 0
 /bin/rm -f "$marker"
fi
`
	if remove {
		return pre + stop + `/bin/rm -f "$plist" "$helper" /var/run/local.maccast.lid.sock
`, nil
	}
	if os.Getuid() < 1 || len(lidDigest) != 64 || strings.Trim(lidDigest, "0123456789abcdef") != "" {
		return "", fmt.Errorf("invalid build")
	}
	b, e := os.ReadFile(lidApp)
	if e != nil {
		return "", e
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(b))
	xml := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict>
<key>Label</key><string>local.maccast.lid</string>
<key>ProgramArguments</key><array><string>/Library/PrivilegedHelperTools/local.maccast.lid</string><string>%d</string><string>%s</string></array>
<key>RunAtLoad</key><true/><key>KeepAlive</key><true/>
<key>StandardErrorPath</key><string>/var/log/local.maccast.lid.log</string>
<key>ThrottleInterval</key><integer>5</integer><key>ExitTimeOut</key><integer>12</integer>
</dict></plist>`, os.Getuid(), digest)
	return pre + `/bin/mkdir -p /Library/PrivilegedHelperTools
stage=$(/usr/bin/mktemp -d /private/var/root/maccast.XXXXXX)
trap '/bin/rm -f "$stage/tool" "$stage/job"; /bin/rmdir "$stage"' EXIT
/usr/bin/install -o root -g wheel -m 0755 /Applications/MacCast.app/Contents/Resources/MacCastLid "$stage/tool"
actual=$(/usr/bin/shasum -a 256 "$stage/tool" | /usr/bin/awk '{print $1}')
[ "$actual" = "` + lidDigest + `" ]
/bin/echo '` + base64.StdEncoding.EncodeToString([]byte(xml)) + `' | /usr/bin/base64 -D > "$stage/job"
/usr/bin/plutil -lint "$stage/job"
` + stop + `/usr/bin/install -o root -g wheel -m 0755 "$stage/tool" "$helper"
/usr/bin/install -o root -g wheel -m 0644 "$stage/job" "$plist"
/bin/launchctl enable "$job" >/dev/null 2>&1 || true
i=1
until /bin/launchctl bootstrap system "$plist"; do
 [ "$i" -lt 3 ] || exit 1
 /bin/sleep 0.3
 i=$((i+1))
done
`, nil
}

func (d *capture) recordEcho(msg string) {
	if !d.started.Load() || !d.extended || !d.modern {
		return
	}
	a := strings.Fields(msg)
	if len(a) != 3 || a[2] != "0" && a[2] != "1" {
		return
	}
	ms, e := strconv.ParseInt(a[1], 10, 48)
	elapsed := time.Since(d.began).Milliseconds()
	if e == nil && liveEcho(elapsed, ms) && ms > d.lastEcho.Load() {
		d.lastEcho.Store(ms)
	}
}
func (d *capture) lidWatch() {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	var mu sync.Mutex
	var c net.Conn
	closeLink := func() {
		mu.Lock()
		defer mu.Unlock()
		if c != nil {
			c.Close()
			c = nil
		}
	}
	defer closeLink()
	// Closing the connection interrupts a heartbeat blocked in Read or Write.
	go func() {
		<-d.stop
		closeLink()
	}()
	prev := byte(0)
	for {
		if currentCapture.Load() != d {
			return
		}
		state := byte('W')
		if d.window.renewable(time.Since(d.began).Milliseconds(), d.lastEcho.Load()) {
			mu.Lock()
			if c == nil {
				c, _ = net.DialTimeout("unix", lidSocket, 500*time.Millisecond)
			}
			link := c
			mu.Unlock()
			select {
			case <-d.stop:
				return
			default:
			}
			state = 'D'
			if link != nil {
				link.SetDeadline(time.Now().Add(10 * time.Second))
				state = lidRequest(link, 'H')
				if state == 'E' {
					closeLink()
				}
			}
		} else {
			closeLink()
		}
		if d.window.observe(state, time.Since(d.began).Milliseconds(), d.lastEcho.Load()) {
			// The write that stalled may already be in progress when the lid closes.
			now := time.Now()
			d.socket.SetWriteDeadline(d.window.deadline(d.began, now.Add(4*time.Second)))
			d.control.SetReadDeadline(d.window.deadline(d.began, now.Add(6*time.Second)))
		}
		if state != prev {
			prev = state
			message := lidMessage(state)
			select {
			case <-d.stop:
				return
			case actions <- func() {
				if currentCapture.Load() == d {
					d.lidState = state
					lidLabel(message)
				}
			}:
			}
		}
		select {
		case <-d.stop:
			return
		case <-tick.C:
		}
	}
}
