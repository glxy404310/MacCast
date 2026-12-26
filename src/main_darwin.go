package main

import (
	"bufio"
	"crypto/tls"
	"encoding/base64"
	"fmt"
	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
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
var conn, connecting *tls.Conn
var connectedHost string
var incoming chan string
var controlsNow controls
var acknowledged, active, clipboard, busy, paused, allowed, inDialog bool
var accessTitle string
var lastChange ID
var status = "等待配对"
var generation int
var nextTry, checkAccess, checkClip time.Time

func label(t string) {
	status = t
	dot := "○ "
	if conn != nil {
		dot = "● "
	}
	call(info, "setTitle:", ns(dot+t))
	call(call(bar, "button"), "setTitle:", ns(menuTitle()))
}

// Leave tick before entering runModal. A firing NSTimer cannot fire recursively.
func prompt(fn func()) {
	block := objc.NewBlock(func(_ objc.Block) { fn() })
	defer block.Release()
	call(call(cl("NSRunLoop"), "mainRunLoop"), "performBlock:", block)
}
func notice(title, detail string) { dialog(title, detail, "", false) }
func dialog(title, detail, ok string, input bool) (string, bool) {
	if inDialog {
		return "", false
	}
	if active {
		controlsNow.reset()
		if d := currentCapture.Load(); d != nil && d.extended {
			controlsNow.first.arm(d.target)
		}
	}
	inDialog = true
	defer func() { inDialog = false }()
	a := call(cl("NSAlert"), "new")
	defer call(a, "release")
	call(a, "setMessageText:", ns(title))
	call(a, "setInformativeText:", ns(detail))
	if ok == "" {
		call(a, "addButtonWithTitle:", ns("好"))
	} else {
		call(a, "addButtonWithTitle:", ns(ok))
		call(a, "addButtonWithTitle:", ns("取消"))
	}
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
	generation++
	busy = false
	if connecting != nil {
		connecting.Close()
		connecting = nil
	}
	if conn != nil {
		conn.Close()
		conn = nil
	}
	incoming = nil
	connectedHost = ""
	endDirect("")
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
				connecting = nil
				label(detail)
				if pin == "" {
					paused = true
					prompt(func() {
						if generation == g {
							notice("配对未完成", "检查 Windows 地址和防火墙，点击「配对 Mac」后，在菜单栏 MC 中重新配对。")
						}
					})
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
		confirmed := make(chan bool, 1)
		actions <- func() {
			if generation != g {
				c.Close()
				return
			}
			connecting = c
			if pin != "" {
				return
			}
			prompt(func() {
				if connecting != c {
					return
				}
				_, yes := dialog("核对配对码   "+code, "请在 Windows 上核对这 6 位数字。两边一致才可确认。配对后，Windows 可以在投屏时操作 Mac 并按设置同步纯文本。", "一致，允许控制", false)
				if connecting != c {
					return
				}
				if !yes {
					stop()
					paused = true
					label("已取消配对")
				}
				confirmed <- yes
			})
		}
		// Read OK while the user checks the code, then keep scanning so a remote
		// cancel or 90s timeout is noticed without cutting user confirmation short.
		s := lineReader(c)
		if !s.Scan() || s.Text() != "OK" {
			c.Close()
			failed("等待 Windows 确认或重新配对")
			return
		}
		var live atomic.Bool
		raw := scanLines(c, s, &live)
		if pin == "" {
			for {
				select {
				case yes := <-confirmed:
					if !yes {
						c.Close()
						return
					}
					goto accepted
				case msg, ok := <-raw:
					if !ok || msg != "ping" {
						c.Close()
						failed("配对已超时或已取消，请重试")
						return
					}
				}
			}
		}
	accepted:
		live.Store(true)
		c.SetReadDeadline(time.Now().Add(6 * time.Second))
		actions <- func() {
			if generation != g {
				c.Close()
				return
			}
			connecting = nil
			saveHost := pin == "" || (host != "" && host != load("host"))
			if (saveHost && save("host", host) != nil) || (pin == "" && save("trusted", id) != nil) {
				c.Close()
				stop()
				paused = true
				label("无法保存配对信息")
				return
			}
			busy = false
			conn = c
			connectedHost = host
			incoming = make(chan string, 512)
			go readControl(c, raw, incoming)
			allowed = inputAllowed()
			send(conn, "input_v4")
			send(conn, "cursor_stream")
			notifyAccess()
			if pin == "" && load("autolid") == "" {
				prompt(lidAsk)
			}
		}
	}()
}

func scanLines(c *tls.Conn, s *bufio.Scanner, live *atomic.Bool) <-chan string {
	raw := make(chan string, 16)
	go func() {
		defer close(raw)
		for s.Scan() {
			if live.Load() {
				deadline := time.Now().Add(6 * time.Second)
				if d := currentCapture.Load(); d != nil && d.started.Load() && d.control == c {
					deadline = d.window.deadline(d.began, deadline)
				}
				c.SetReadDeadline(deadline)
			}
			select {
			case raw <- s.Text():
			default:
				if !live.Load() {
					return
				}
				raw <- s.Text()
			}
		}
	}()
	return raw
}

// A busy UI must never stall keepalives or crowd out capture lifecycle actions.
func readControl(c *tls.Conn, raw <-chan string, messages chan<- string) {
	defer close(messages)
	defer c.Close()
	for msg := range raw {
		if msg == "ping" {
			if send(c, "pong") != nil {
				return
			}
			continue
		}
		rate := strings.HasPrefix(msg, "rate ")
		if rate {
			if d := currentCapture.Load(); d != nil {
				d.recordEcho(msg)
			}
		}
		select {
		case messages <- msg:
		default:
			if !rate && !strings.HasPrefix(msg, "m ") {
				return // Never silently lose a button/key transition.
			}
		}
	}
}
func notifyAccess() {
	if conn == nil {
		return
	}
	if allowed {
		send(conn, "access")
		label("已连接 · " + connectedHost)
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
	case "focus", "focus_cursor":
		allowed = inputAllowed()
		if !allowed {
			notifyAccess()
			return
		}
		controlsNow.reset()
		controlsNow.streamCursor = msg == "focus_cursor"
		active = true
		acknowledged = false
		if controlsNow.streamCursor {
			showRemotePointer(true)
		}
		if c := currentCapture.Load(); c != nil && c.extended {
			controlsNow.first.arm(c.target)
		} else if !controlsNow.streamCursor {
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
		if inDialog || !active || !allowed {
			return
		}
		if d := currentCapture.Load(); d != nil && d.recovery.active {
			return // never replay keyboard or mouse input against a frozen picture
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
		case msg, ok := <-incoming:
			if !ok {
				endDirect("控制连接中断")
				stop()
				label("连接中断 · 正在重试")
				goto out
			}
			receive(msg)
		default:
			goto out
		}
	}
out:
	now := time.Now()
	if !inDialog && !busy && !paused && conn == nil && now.After(nextTry) {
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
		title := "打开辅助功能授权…"
		if ok {
			title = "辅助功能已授权"
		}
		if title != accessTitle {
			call(access, "setTitle:", ns(title))
			accessTitle = title
		}
	}
	if inDialog {
		return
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
			if objc.Send[bool](types, selector("containsObject:"), ns(t)) {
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
	if currentCapture.Load() != nil {
		notice("请先停止直连投屏", "结束投屏后可以更改 Windows 地址。")
		return
	}
	host, ok := dialog("连接 Windows", "输入 Windows 显示的局域网 IPv4 地址。首次连接请先在 Windows 上点击「配对 Mac」。", "连接", true)
	if !ok {
		return
	}
	if !local(host) || net.ParseIP(host).To4() == nil || net.ParseIP(host).IsLoopback() {
		notice("地址无效", "请输入 Windows 上显示的局域网 IPv4 地址。")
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
func loginEnabled() bool {
	p, err := os.Executable()
	data, e := os.ReadFile(launchFile())
	return err == nil && e == nil && strings.Contains(string(data), "<string>"+p+"</string>")
}
func login(_ ID, _ SEL, _ ID) {
	f := launchFile()
	if loginEnabled() {
		if os.Remove(f) == nil {
			call(autostart, "setState:", 0)
		}
		return
	}
	p, err := os.Executable()
	if err != nil || strings.Contains(p, "AppTranslocation") || strings.ContainsAny(p, "&<>") {
		notice("请先安装 MacCast", "将应用移到「应用程序」后再设置登录时启动。")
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
		{Cmd: selector("willSleep:"), Fn: willSleep},
		{Cmd: selector("lid:"), Fn: lidClick}, {Cmd: selector("mode:"), Fn: changeMode}, {Cmd: selector("compatible:"), Fn: compatibleClick}, {Cmd: selector("direct:"), Fn: directClick}, {Cmd: selector("sound:"), Fn: soundClick}, {Cmd: selector("tick:"), Fn: tick}, {Cmd: selector("pair:"), Fn: pair}, {Cmd: selector("permissions:"), Fn: permissions}, {Cmd: selector("forget:"), Fn: forget}, {Cmd: selector("login:"), Fn: login}, {Cmd: selector("exitApp:"), Fn: exitApp},
	})
	if err != nil {
		panic(err)
	}
	delegate = call(ID(cls), "new")
	if name := findSymbol(purego.RTLD_DEFAULT, "NSWorkspaceWillSleepNotification"); name != nil && *name != 0 {
		center := call(call(cl("NSWorkspace"), "sharedWorkspace"), "notificationCenter")
		call(center, "addObserver:selector:name:object:", delegate, selector("willSleep:"), *name, ID(0))
	}
	bar = call(call(cl("NSStatusBar"), "systemStatusBar"), "statusItemWithLength:", float64(-1))
	call(bar, "retain")
	menu := call(cl("NSMenu"), "new")
	call(menu, "setAutoenablesItems:", false)
	item := func(title, fn string) ID {
		var action SEL
		if fn != "" {
			action = selector(fn + ":")
		}
		i := call(menu, "addItemWithTitle:action:keyEquivalent:", ns(title), action, ns(""))
		if fn != "" {
			call(i, "setTarget:", delegate)
		} else {
			call(i, "setEnabled:", false)
		}
		return i
	}
	separator := func() { call(menu, "addItem:", call(cl("NSMenuItem"), "separatorItem")) }
	info = item("MacCast", "")
	label("等待配对")
	directItem = item("开始直连投屏", "direct")

	separator()
	virtualItem = item("2K 扩展屏 · 2560 × 1440", "mode")
	mirrorItem = item("主屏镜像 · 保持比例", "mode")
	markMode()
	smoothItem = item("扩展屏优先 120 FPS", "mode")
	if load("fixed60") != "1" {
		call(smoothItem, "setState:", 1)
	}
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
	syncOptionItems()

	separator()
	lidStatus = item("合盖", "")
	lidLast = item("", "")
	call(lidLast, "setHidden:", true)
	lidInstall = item("启用或修复自动合盖…", "lid")
	lidRemove = item("移除合盖助手…", "lid")
	lidIdle()

	separator()
	item("连接 Windows…", "pair")
	access = item("打开辅助功能授权…", "permissions")
	autostart = item("登录时启动", "login")
	if loginEnabled() {
		call(autostart, "setState:", 1)
	}
	item("忘记配对", "forget")

	separator()
	item("MacCast 0.5.6", "")
	item("退出 MacCast", "exitApp")
	call(bar, "setMenu:", menu)
	board = call(cl("NSPasteboard"), "generalPasteboard")
	timer := call(cl("NSTimer"), "timerWithTimeInterval:target:selector:userInfo:repeats:", float64(0.006), delegate, selector("tick:"), ID(0), true)
	common := ns("kCFRunLoopCommonModes")
	if p := findSymbol(purego.RTLD_DEFAULT, "NSRunLoopCommonModes"); p != nil && *p != 0 {
		common = *p
	}
	call(call(cl("NSRunLoop"), "mainRunLoop"), "addTimer:forMode:", timer, common)
	if load("trusted") == "" {
		prompt(func() { pair(0, 0, 0) })
	} else if load("autolid") == "" {
		prompt(lidAsk)
	}
	call(app, "run")
}
