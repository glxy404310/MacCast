package main

import (
	"crypto/tls"
	"encoding/base64"
	"fmt"
	"github.com/ebitengine/purego/objc"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

type ID = objc.ID
type SEL = objc.SEL

var selector = objc.RegisterName

func cl(n string) ID                   { return ID(objc.GetClass(n)) }
func call(o ID, n string, a ...any) ID { return o.Send(selector(n), a...) }
func ns(t string) ID                   { return call(cl("NSString"), "stringWithUTF8String:", t) }
func str(v ID) string {
	if v == 0 {
		return ""
	}
	return objc.Send[string](v, selector("UTF8String"))
}

var app, delegate, bar, info, autostart, access, board ID
var actions = make(chan func(), 512)
var cert tls.Certificate
var conn *tls.Conn
var controlsNow controls
var acknowledged, active, clipboard, busy, paused, allowed bool
var lastChange ID
var status = "等待配对"
var generation int
var nextTry, checkAccess, checkClip time.Time

func label(t string) {
	status = t
	call(info, "setTitle:", ns(t))
	call(call(bar, "button"), "setTitle:", ns(menuTitle()))
}
func dialog(title, detail, ok string, input bool) (string, bool) {
	a := call(cl("NSAlert"), "new")
	defer call(a, "release")
	call(a, "setMessageText:", ns(title))
	call(a, "setInformativeText:", ns(detail))
	call(a, "addButtonWithTitle:", ns(ok))
	call(a, "addButtonWithTitle:", ns("取消"))
	var tf ID
	if input {
		tf = call(call(cl("NSTextField"), "alloc"), "initWithFrame:", rectangle{0, 0, 300, 26})
		defer call(tf, "release")
		call(tf, "setPlaceholderString:", ns("例如 192.168.1.20"))
		call(tf, "setStringValue:", ns(load("host")))
		call(a, "setAccessoryView:", tf)
		call(call(a, "window"), "setInitialFirstResponder:", tf)
	}
	call(app, "activateIgnoringOtherApps:", true)
	yes := call(a, "runModal") == 1000
	if input {
		return strings.TrimSpace(str(call(tf, "stringValue"))), yes
	}
	return "", yes
}
func stop() {
	endDirect("")
	generation++
	busy = false
	if conn != nil {
		conn.Close()
		conn = nil
	}
	controlsNow.reset()
	active = false
	clipboard = false
}
func start(host string, pin string) {
	stop()
	paused = false
	busy = true
	g := generation
	nextTry = time.Now().Add(5 * time.Second)
	label("正在连接 " + host)
	go func() {
		cfg := &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS13,
			// Self-signed peers use an out-of-band TLS exporter check on the first pairing.
			InsecureSkipVerify: true, VerifyConnection: func(st tls.ConnectionState) error {
				if fingerprint(st) == "" || (pin != "" && fingerprint(st) != pin) {
					return fmt.Errorf("identity mismatch")
				}
				return nil
			}}
		failed := func(detail string) {
			actions <- func() {
				if generation != g {
					return
				}
				busy = false
				label(detail)
				if pin == "" {
					paused = true
					dialog("配对未完成", "检查 Windows 地址和防火墙，点击「配对 Mac」后，在菜单栏 MC 中重新配对。", "知道了", false)
				}
			}
		}
		c, err := tls.DialWithDialer(&net.Dialer{Timeout: 4 * time.Second}, "tcp4", net.JoinHostPort(host, port), cfg)
		if err != nil {
			failed("连接失败 · 请检查 Windows 地址或配对")
			return
		}
		id, code, err := auth(c)
		if err != nil {
			c.Close()
			failed("连接未通过验证")
			return
		}
		if pin == "" {
			done := make(chan bool, 1)
			actions <- func() {
				if generation != g {
					done <- false
					return
				}
				_, yes := dialog("核对配对码   "+code, "请在 Windows 上核对这 6 位数字。两边一致才可确认。配对后，Windows 可以在投屏时操作 Mac 并按设置同步纯文本。", "一致，允许控制", false)
				done <- yes
			}
			if !<-done {
				c.Close()
				actions <- func() {
					if generation == g {
						stop()
						paused = true
						label("已取消配对")
					}
				}
				return
			}
		}
		s := lineReader(c)
		if !s.Scan() || s.Text() != "OK" {
			c.Close()
			failed("等待 Windows 确认或重新配对")
			return
		}
		actions <- func() {
			if generation != g {
				c.Close()
				return
			}
			if pin == "" {
				if save("host", host) != nil || save("trusted", id) != nil {
					c.Close()
					stop()
					label("无法保存配对信息")
					return
				}
			}
			busy = false
			conn = c
			allowed = inputAllowed()
			send(conn, "input_v4")
			notifyAccess()
			if pin == "" && load("autolid") == "" {
				lidAsk()
			}
		}
		for {
			c.SetReadDeadline(time.Now().Add(6 * time.Second))
			if !s.Scan() {
				break
			}
			msg := s.Text()
			if strings.HasPrefix(msg, "rate ") {
				if d := currentCapture.Load(); d != nil {
					d.recordEcho(msg)
				}
			}
			if msg == "ping" {
				if send(c, "pong") != nil {
					break
				}
				continue
			}
			actions <- func() {
				if generation == g && conn == c {
					receive(msg)
				}
			}
		}
		c.Close()
		actions <- func() {
			if generation == g {
				stop()
				label("连接中断 · 正在重试")
			}
		}
	}()
}
func notifyAccess() {
	if conn == nil {
		return
	}
	if allowed {
		send(conn, "access")
		label("已连接 · " + load("host"))
	} else {
		controlsNow.reset()
		active = false
		showRemotePointer(true)
		send(conn, "denied")
		label("请打开辅助功能权限")
	}
}
func receive(msg string) {
	if strings.HasPrefix(msg, "rate ") {
		feedback(msg)
		return
	}
	switch msg {
	case "focus":
		allowed = inputAllowed()
		if !allowed {
			notifyAccess()
			return
		}
		controlsNow.reset()
		active = true
		acknowledged = false
		if c := currentCapture.Load(); c != nil && c.extended {
			controlsNow.first.arm(c.target)
		} else {
			showRemotePointer(false)
		}
		send(conn, "focus_ok")
		label("Windows 正在控制 Mac")
	case "blur":
		showRemotePointer(true)
		controlsNow.reset()
		active = false
		clipboard = false
		notifyAccess()
	case "sync 0":
		clipboard = false
	case "sync 1":
		if active {
			clipboard = true
			lastChange = call(board, "changeCount")
		}
	default:
		if !active || !allowed {
			return
		}
		if strings.HasPrefix(msg, "clip ") {
			if !clipboard {
				return
			}
			b, e := base64.StdEncoding.DecodeString(msg[5:])
			if e != nil || len(b) > 262144 || len(b) == 0 || strings.IndexByte(string(b), 0) >= 0 {
				return
			}
			call(board, "clearContents")
			call(board, "setString:forType:", ns(string(b)), ns("public.utf8-plain-text"))
			lastChange = call(board, "changeCount")
		} else {
			controlsNow.posted = false
			controlsNow.input(msg)
			if !acknowledged && controlsNow.posted {
				acknowledged = true
				send(conn, "input_ok")
			}
		}
	}
}
func tick(_ ID, _ SEL, _ ID) {
	for i := 0; i < 150; i++ {
		select {
		case fn := <-actions:
			fn()
		default:
			goto out
		}
	}
out:
	now := time.Now()
	if !busy && !paused && conn == nil && now.After(nextTry) {
		nextTry = now.Add(5 * time.Second)
		if local(load("host")) && load("trusted") != "" {
			start(load("host"), load("trusted"))
		}
	}
	if now.After(checkAccess) {
		checkAccess = now.Add(time.Second)
		ok := inputAllowed()
		if ok != allowed {
			allowed = ok
			notifyAccess()
		}
		if ok {
			call(access, "setTitle:", ns("辅助功能已授权"))
		} else {
			call(access, "setTitle:", ns("打开辅助功能授权…"))
		}
	}
	controlsNow.advance(now)
	controlsNow.verify(now)
	if now.After(checkClip) && conn != nil && active && clipboard {
		checkClip = now.Add(time.Millisecond * 220)
		v := call(board, "changeCount")
		if v == lastChange {
			return
		}
		lastChange = v
		types := call(board, "types")
		for _, t := range []string{"public.file-url", "NSFilenamesPboardType", "public.png", "public.tiff", "org.nspasteboard.ConcealedType", "org.nspasteboard.TransientType"} {
			if call(types, "containsObject:", ns(t)) != 0 {
				return
			}
		}
		t := str(call(board, "stringForType:", ns("public.utf8-plain-text")))
		if len(t) > 0 && len(t) <= 262144 {
			send(conn, "clip "+base64.StdEncoding.EncodeToString([]byte(t)))
		}
	}
}
func pair(_ ID, _ SEL, _ ID) {
	if busy {
		return
	}
	stop()
	paused = true
	label("等待配对")
	host, ok := dialog("连接 Windows", "先在 MacCast 里点「配对 Mac」，再输入它显示的局域网 IPv4 地址。", "连接", true)
	if !ok {
		paused = false
		return
	}
	if !local(host) || net.ParseIP(host).To4() == nil || net.ParseIP(host).IsLoopback() {
		label("地址无效 · 请重新配对")
		return
	}
	start(host, load("trusted"))
}
func permissions(_ ID, _ SEL, _ ID) {
	if !canPost() {
		requestPost()
	}
	exec.Command("/usr/bin/open", "x-apple.systempreferences:com.apple.preference.security?Privacy_Accessibility").Run()
}
func forget(_ ID, _ SEL, _ ID) {
	stop()
	paused = true
	save("trusted", "")
	save("host", "")
	label("配对已清除")
}
func exitApp(_ ID, _ SEL, _ ID) { stop(); os.Exit(0) }
func launchFile() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Library", "LaunchAgents", "local.maccast.link.plist")
}
func login(_ ID, _ SEL, _ ID) {
	f := launchFile()
	if _, err := os.Stat(f); err == nil {
		if os.Remove(f) == nil {
			call(autostart, "setState:", 0)
		}
		return
	}
	p, _ := os.Executable()
	if strings.Contains(p, "AppTranslocation") || strings.ContainsAny(p, "&<>") {
		dialog("请先安装 MacCast", "将应用移到「应用程序」后再设置登录时启动。", "好", false)
		return
	}
	os.MkdirAll(filepath.Dir(f), 0755)
	doc := "<?xml version=\"1.0\" encoding=\"UTF-8\"?><plist version=\"1.0\"><dict><key>Label</key><string>local.maccast.link</string><key>ProgramArguments</key><array><string>" + p + "</string></array><key>RunAtLoad</key><true/></dict></plist>"
	if os.WriteFile(f, []byte(doc), 0600) == nil {
		call(autostart, "setState:", 1)
	} else {
		label("无法保存登录项")
	}
}
func init() { runtime.LockOSThread() }
func main() {
	native()
	setupCapture()
	cert = setup()
	pool := call(cl("NSAutoreleasePool"), "new")
	defer call(pool, "drain")
	app = call(cl("NSApplication"), "sharedApplication")
	call(app, "setActivationPolicy:", 1)
	cls, err := objc.RegisterClass("MacCastDelegate", objc.GetClass("NSObject"), nil, nil, []objc.MethodDef{
		{Cmd: selector("lid:"), Fn: lidClick}, {Cmd: selector("mode:"), Fn: changeMode}, {Cmd: selector("compatible:"), Fn: compatibleClick}, {Cmd: selector("direct:"), Fn: directClick}, {Cmd: selector("sound:"), Fn: soundClick}, {Cmd: selector("tick:"), Fn: tick}, {Cmd: selector("pair:"), Fn: pair}, {Cmd: selector("permissions:"), Fn: permissions}, {Cmd: selector("forget:"), Fn: forget}, {Cmd: selector("login:"), Fn: login}, {Cmd: selector("exitApp:"), Fn: exitApp},
	})
	if err != nil {
		panic(err)
	}
	delegate = call(ID(cls), "new")
	bar = call(call(cl("NSStatusBar"), "systemStatusBar"), "statusItemWithLength:", float64(-1))
	call(bar, "retain")
	menu := call(cl("NSMenu"), "new")
	item := func(title, fn string) ID {
		var action SEL
		if fn != "" {
			action = selector(fn + ":")
		}
		i := call(menu, "addItemWithTitle:action:keyEquivalent:", ns(title), action, ns(""))
		if fn != "" {
			call(i, "setTarget:", delegate)
		}
		return i
	}
	info = item("MacCast", "")
	item("MacCast 0.5.2", "")
	label("等待配对")
	directItem = item("开始直连投屏", "direct")
	virtualItem = item("2K 扩展屏 · 2560 × 1440", "mode")
	mirrorItem = item("主屏镜像 · 保持比例", "mode")
	markMode()
	smoothItem = item("扩展屏优先 120 FPS", "mode")
	if load("fixed60") != "1" {
		call(smoothItem, "setState:", 1)
	}
	lidStatus = item("合盖", "")
	lidInstall = item("启用或修复自动合盖…", "lid")
	lidRemove = item("移除合盖助手…", "lid")
	lidIdle()
	soundItem = item("直连时共享系统声音", "sound")
	if load("mute") != "1" {
		call(soundItem, "setState:", 1)
	}
	hevcItem = item("优先 HEVC · 节省带宽", "mode")
	if load("hevc") == "1" {
		call(hevcItem, "setState:", 1)
	}
	compatibleItem = item("JPEG 兼容模式", "compatible")
	if load("jpeg") == "1" {
		call(compatibleItem, "setState:", 1)
	}
	item("连接 Windows…", "pair")
	access = item("打开辅助功能授权…", "permissions")
	autostart = item("登录时启动", "login")
	if _, err := os.Stat(launchFile()); err == nil {
		call(autostart, "setState:", 1)
	}
	item("忘记配对", "forget")
	item("退出 MacCast", "exitApp")
	call(bar, "setMenu:", menu)
	board = call(cl("NSPasteboard"), "generalPasteboard")
	call(cl("NSTimer"), "scheduledTimerWithTimeInterval:target:selector:userInfo:repeats:", float64(0.006), delegate, selector("tick:"), ID(0), true)
	if load("trusted") == "" {
		actions <- func() { pair(0, 0, 0) }
	} else if load("autolid") == "" {
		actions <- lidAsk
	}
	call(app, "run")
}
