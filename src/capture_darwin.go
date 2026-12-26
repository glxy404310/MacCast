package main

import (
	"crypto/tls"
	"encoding/binary"
	"fmt"
	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"math"
	"net"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
	"unsafe"
)

type screenStream struct {
	id      ID
	waiting atomic.Bool
}

type capture struct {
	lastEcho                      atomic.Int64
	window                        lidWindow
	lidState                      byte
	sleepAt                       int64
	control                       *tls.Conn
	activity                      ID
	hevc                          bool
	virtual, config               ID
	target, original              uint32
	modern, extended, cursorShown bool
	retries                       int
	limit                         int32
	rate                          atomic.Int32
	gate                          frameGate
	pace                          pacing
	began                         time.Time
	encMu                         sync.Mutex
	vt                            uintptr
	vtID                          uintptr
	vtStart                       time.Time
	vtBroken                      atomic.Bool
	socket                        *tls.Conn
	stream                        atomic.Pointer[screenStream]
	recovery                      streamRecovery
	audio                         bool
	video                         chan []byte
	sound                         chan []byte
	stop                          chan struct{}
	sending                       atomic.Bool
	started                       atomic.Bool
}
type cmTime struct {
	Value int64
	Scale int32
	Flags uint32
	Epoch int64
}
type audioBuffer struct {
	Channels, Size uint32
	Data           unsafe.Pointer
}
type audioList struct {
	Count, Pad uint32
	Buffers    [2]audioBuffer
}
type asbd struct {
	Rate                                                                                    float64
	Format, Flags, BytesPerPacket, FramesPerPacket, BytesPerFrame, Channels, Bits, Reserved uint32
}

var (
	currentCapture                                              atomic.Pointer[capture]
	streamErrorDomain                                           ID
	mirrorSource                                                func(uint32) uint32
	directItem, soundItem, output, queue, context, rgb, options ID
	preflight, request                                          func() bool
	frameBuffer                                                 func(ID) ID
	isValid                                                     func(ID) bool
	samples                                                     func(ID) int64
	formatDesc                                                  func(ID) ID
	audioDesc                                                   func(ID) *asbd
	audioData                                                   func(ID, *uintptr, *audioList, uintptr, uintptr, uintptr, uint32, *uintptr) int32
	queueCreate                                                 func(string, uintptr) ID
	createRGB                                                   func() ID
)

func setupCapture() {
	sck := library("ScreenCaptureKit")
	if p := findSymbol(sck, "SCStreamErrorDomain"); p != nil {
		streamErrorDomain = *p
	}
	setupVideo()
	cm := library("CoreMedia")
	cg := library("CoreGraphics")
	purego.RegisterLibFunc(&mirrorSource, cg, "CGDisplayMirrorsDisplay")
	library("CoreImage")
	purego.RegisterLibFunc(&preflight, cg, "CGPreflightScreenCaptureAccess")
	purego.RegisterLibFunc(&request, cg, "CGRequestScreenCaptureAccess")
	purego.RegisterLibFunc(&createRGB, cg, "CGColorSpaceCreateDeviceRGB")
	purego.RegisterLibFunc(&frameBuffer, cm, "CMSampleBufferGetImageBuffer")
	purego.RegisterLibFunc(&isValid, cm, "CMSampleBufferDataIsReady")
	purego.RegisterLibFunc(&samples, cm, "CMSampleBufferGetNumSamples")
	purego.RegisterLibFunc(&formatDesc, cm, "CMSampleBufferGetFormatDescription")
	purego.RegisterLibFunc(&audioDesc, cm, "CMAudioFormatDescriptionGetStreamBasicDescription")
	purego.RegisterLibFunc(&audioData, cm, "CMSampleBufferGetAudioBufferListWithRetainedBlockBuffer")
	purego.RegisterLibFunc(&queueCreate, purego.RTLD_DEFAULT, "dispatch_queue_create")
}
func prepareOutput() bool {
	if output != 0 {
		return context != 0 && rgb != 0 && queue != 0
	}
	var protocols []*objc.Protocol
	for _, n := range []string{"SCStreamOutput", "SCStreamDelegate"} {
		if proto := objc.GetProtocol(n); proto != nil {
			protocols = append(protocols, proto)
		}
	}
	klass, e := objc.RegisterClass("MacCastOutput", objc.GetClass("NSObject"), protocols, nil, []objc.MethodDef{
		{Cmd: selector("stream:didOutputSampleBuffer:ofType:"), Fn: onSample},
		{Cmd: selector("stream:didStopWithError:"), Fn: onStopped},
	})
	if e != nil {
		return false
	}
	output = call(ID(klass), "new")
	queue = queueCreate("local.maccast.stream", 0)
	context = call(cl("CIContext"), "contextWithOptions:", ID(0))
	call(context, "retain")
	rgb = createRGB()
	quality := call(cl("NSNumber"), "numberWithDouble:", float64(0.79))
	options = call(cl("NSDictionary"), "dictionaryWithObject:forKey:", quality, ns("LossyCompressionQuality"))
	call(options, "retain")
	return context != 0 && rgb != 0 && queue != 0
}
func menuTitle() string {
	if currentCapture.Load() != nil {
		return "MC 投屏中"
	}
	if active {
		return "MC ●"
	}
	return "MC"
}
func soundClick(_ ID, _ SEL, _ ID) {
	if currentCapture.Load() != nil {
		notice("请先停止直连投屏", "停止后再切换声音，下一次直连时生效。")
		return
	}
	if call(soundItem, "state") == 0 {
		save("mute", "")
		call(soundItem, "setState:", 1)
	} else {
		save("mute", "1")
		call(soundItem, "setState:", 0)
	}
}
func endDirect(message string) {
	d := currentCapture.Swap(nil)
	if d == nil {
		return
	}
	close(d.stop)
	if message != "" && d.lidState != 0 {
		if d.sleepAt > 0 && d.lastEcho.Load() <= d.sleepAt {
			message = "收到系统睡眠通知 · " + message
		} else if d.lidState == 'B' || d.lidState == 'C' || d.lidState == 'I' || d.lidState == 'W' {
			message += " · " + lidMessage(d.lidState)
		}
		lidLastStop(message)
	}
	if d.activity != 0 {
		call(call(cl("NSProcessInfo"), "processInfo"), "endActivity:", d.activity)
		call(d.activity, "release")
	}
	if d.socket != nil {
		d.socket.Close()
	}
	d.closeEncoder()
	if stream := d.stream.Swap(nil); stream != nil {
		call(stream.id, "stopCaptureWithCompletionHandler:", ID(0))
		call(stream.id, "release")
	}
	call(directItem, "setTitle:", ns("开始直连投屏"))
	controlsNow.reset()
	d.releaseScreen()
	lidIdle()
	active = false
	clipboard = false
	if message != "" {
		label(message)
	} else if conn != nil {
		notifyAccess()
	} else {
		label("已停止直连投屏")
	}
}
func (d *capture) fail(s string) {
	actions <- func() {
		if currentCapture.Load() == d {
			endDirect(s)
		}
	}
}
func directClick(_ ID, _ SEL, _ ID) {
	if lidBusy {
		return
	}
	if currentCapture.Load() != nil {
		endDirect("")
		return
	}
	if conn == nil || load("trusted") == "" {
		notice("尚未连上 Windows", "先打开 Windows 的 MacCast 0.5.6。若已配对，请等自动连接后再点一次。")
		return
	}
	if !preflight() && !request() {
		if _, ok := dialog("请允许录制屏幕", "打开「隐私与安全性 → 屏幕与系统音频录制」，允许 MacCast。按系统提示退出并重新打开，再点击「开始直连投屏」。", "打开系统设置", false); ok {
			exec.Command("/usr/bin/open", "x-apple.systempreferences:com.apple.preference.security?Privacy_ScreenCapture").Run()
		}
		return
	}
	if !prepareOutput() {
		label("无法初始化屏幕采集")
		return
	}
	d := &capture{audio: call(soundItem, "state") != 0, video: make(chan []byte, 1), sound: make(chan []byte, 12), stop: make(chan struct{})}
	call(lidLast, "setHidden:", true)
	currentCapture.Store(d)
	call(directItem, "setTitle:", ns("停止直连投屏"))
	label("正在连接已配对的电脑…")
	host, pin := connectedHost, load("trusted")
	go func() {
		c, e := mirrorClient(cert, host, pin)
		actions <- func() {
			if currentCapture.Load() != d {
				if c != nil {
					c.Close()
				}
				return
			}
			if e != nil {
				endDirect("连接失败，请确认两端均已更新")
				return
			}
			d.socket = c
			d.control = conn
			d.began = time.Now()
			d.prepareScreen()
			if currentCapture.Load() == d {
				go d.writeLoop()
				go func() {
					var unused [1]byte
					c.Read(unused[:])
					if currentCapture.Load() == d {
						d.fail("接收端已断开，已停止直连")
					}
				}()
			}
		}
	}()
}
func (d *capture) chooseDisplay() {
	block := objc.NewBlock(func(_ objc.Block, content, err ID) {
		if err != 0 || content == 0 {
			code := streamErrorCode(err)
			actions <- func() {
				if currentCapture.Load() != d {
					return
				}
				if d.recovery.active && (code == -3814 || code == -3815) {
					d.waitForScreen()
					return
				}
				endDirect("无法读取显示器，请核对屏幕录制权限")
			}
			return
		}
		call(content, "retain")
		actions <- func() {
			defer call(content, "release")
			if currentCapture.Load() == d {
				d.begin(content)
			}
		}
	})
	defer block.Release()
	call(cl("SCShareableContent"), "getShareableContentExcludingDesktopWindows:onScreenWindowsOnly:completionHandler:", false, true, block)
}
func (d *capture) begin(content ID) {
	if d.recovery.active && !d.canResume() {
		endDirect("扩展屏恢复已取消，请开盖检查连接")
		return
	}
	all := call(content, "displays")
	var display ID
	for i := 0; i < int(call(all, "count")); i++ {
		candidate := call(all, "objectAtIndex:", i)
		if uint32(call(candidate, "displayID")) == d.target {
			display = candidate
			break
		}
	}
	if display == 0 {
		if d.virtual != 0 {
			d.waitForScreen()
			return
		}
		endDirect("找不到主屏幕，请关闭隔空播放再试")
		return
	}
	r := bounds(d.target)
	if r.W < 1 || r.H < 1 {
		if d.virtual != 0 {
			d.waitForScreen()
			return
		}
		endDirect("无法读取主屏幕尺寸")
		return
	}
	// During a reconfiguration only the SCStream is replaced. Do not create
	// another display, encoder, heartbeat, or fall back to sharing the desktop.
	if d.recovery.active {
		d.startStream(display)
		return
	}
	scale := math.Min(1920/r.W, 1200/r.H)
	w, h := int(r.W*scale/2)*2, int(r.H*scale/2)*2
	if d.modern {
		scale = math.Min(2560/r.W, 1440/r.H)
		w, h = int(r.W*scale/2)*2, int(r.H*scale/2)*2
	}
	if d.virtual != 0 {
		w, h = 2560, 1440
		d.extended = true
	}
	if w < 2 {
		w = 2
	}
	if h < 2 {
		h = 2
	}
	fps := d.limit
	if !((d.modern || d.socket.ConnectionState().NegotiatedProtocol == mediaFast) && call(compatibleItem, "state") == 0 && d.openEncoder(w, h)) {
		fps = 30
	}
	d.pace = pacing{limit: fps, fps: fps}
	d.rate.Store(fps)
	cfg := call(cl("SCStreamConfiguration"), "new")
	d.config = cfg
	d.cursorShown = true
	if d.extended && d.modern && load("autolid") == "1" {
		// Keep callbacks and heartbeats scheduled even with no visible app
		// windows. The helper alone owns the power policy, including unplug.
		const userInitiatedAllowingIdleSystemSleep = 0x00ffffff &^ (1 << 20)
		d.activity = call(call(cl("NSProcessInfo"), "processInfo"), "beginActivityWithOptions:reason:",
			uint64(userInitiatedAllowingIdleSystemSleep), ns("MacCast 2K 直连投屏"))
		call(d.activity, "retain")
		lidLabel(lidMessage('W'))
		go d.lidWatch()
	} else if load("autolid") == "1" {
		lidLabel("仅在新版直连扩展屏启用")
	}
	call(cfg, "setWidth:", w)
	call(cfg, "setHeight:", h)
	call(cfg, "setQueueDepth:", 4)
	call(cfg, "setShowsCursor:", true)
	call(cfg, "setMinimumFrameInterval:", cmTime{1, fps, 1, 0})
	call(cfg, "setPixelFormat:", uint32(0x42475241))
	if d.audio {
		call(cfg, "setCapturesAudio:", true)
		call(cfg, "setSampleRate:", 48000)
		call(cfg, "setChannelCount:", 2)
		call(cfg, "setExcludesCurrentProcessAudio:", true)
	}
	d.startStream(display)
}

func (d *capture) startStream(display ID) {
	filter := call(call(cl("SCContentFilter"), "alloc"), "initWithDisplay:excludingWindows:", display, call(cl("NSArray"), "array"))
	defer call(filter, "release")
	id := call(call(cl("SCStream"), "alloc"), "initWithFilter:configuration:delegate:", filter, d.config, output)
	if id == 0 {
		endDirect("视频采集初始化失败")
		return
	}
	stream := &screenStream{id: id}
	stream.waiting.Store(d.recovery.active)
	d.stream.Store(stream)
	if call(id, "addStreamOutput:type:sampleHandlerQueue:error:", output, 0, queue, ID(0))&255 == 0 {
		endDirect("视频采集初始化失败")
		return
	}
	if d.audio && call(id, "addStreamOutput:type:sampleHandlerQueue:error:", output, 1, queue, ID(0))&255 == 0 {
		endDirect("系统音频不可用，请先关闭声音再试")
		return
	}
	ready := objc.NewBlock(func(_ objc.Block, err ID) {
		if err != 0 {
			d.streamStopped(stream, err, "采集启动失败，请检查录屏权限或关闭声音重试")
			return
		}
		actions <- func() {
			if currentCapture.Load() == d && d.stream.Load() == stream && !d.recovery.active {
				if d.extended {
					label("正在共享 MacCast 2K 扩展屏")
				} else {
					label("正在镜像主屏幕")
				}
			}
		}
	})
	defer ready.Release()
	call(id, "startCaptureWithCompletionHandler:", ready)
	if d.recovery.active {
		return // the recovery deadline covers both enumeration and first frame
	}
	time.AfterFunc(12*time.Second, func() {
		if currentCapture.Load() == d && !d.started.Load() {
			d.fail("未取得画面，请检查录屏权限并重新打开")
		}
	})
}
func (d *capture) writeLoop() {
	t := time.NewTicker(250 * time.Millisecond)
	defer t.Stop()
	c := d.socket
	probe := func() []byte {
		if d.modern && d.started.Load() {
			return d.probe()
		}
		return packet('P', nil)
	}
	for {
		var b []byte
		// Give a due echo probe priority even when both media queues stay full.
		select {
		case <-d.stop:
			return
		case <-t.C:
			b = probe()
		default:
			select {
			case <-d.stop:
				return
			case <-t.C:
				b = probe()
			case b = <-d.sound:
			case b = <-d.video:
				d.sending.Store(false)
			}
		}
		if currentCapture.Load() != d {
			return
		}
		c.SetWriteDeadline(d.window.deadline(d.began, time.Now().Add(4*time.Second)))
		if _, e := c.Write(b); e != nil {
			if err, ok := e.(net.Error); ok && err.Timeout() {
				d.fail("画面发送超时")
			} else {
				d.fail("画面连接中断")
			}
			return
		}
	}
}
func errDetail(err ID) string {
	if err == 0 {
		return ""
	}
	fields := strings.FieldsFunc(str(call(err, "localizedDescription")), func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r)
	})
	detail := []rune(strings.Join(fields, " "))
	return string(detail[:min(len(detail), 80)])
}
func streamErrorCode(err ID) int64 {
	if err == 0 || streamErrorDomain == 0 || call(call(err, "domain"), "isEqualToString:", streamErrorDomain)&255 == 0 {
		return 0
	}
	return objc.Send[int64](err, selector("code"))
}

func (d *capture) canResume() bool {
	return d.virtual != 0 && d.modern && d.extended && d.started.Load() &&
		conn == d.control && protectedLid(d.lidState) &&
		d.window.renewable(time.Since(d.began).Milliseconds(), d.lastEcho.Load()) &&
		uint32(call(d.virtual, "displayID")) == d.target && mirrorSource(d.target) == 0 && preflight()
}

func (d *capture) streamStopped(stream *screenStream, err ID, message string) {
	code := streamErrorCode(err)
	if err != 0 {
		fmt.Fprintf(os.Stderr, "ScreenCaptureKit stopped (%d): %q\n", code, errDetail(err))
	}
	actions <- func() {
		if currentCapture.Load() != d || d.stream.Load() != stream {
			return
		}
		if !d.recovery.retry(time.Now(), d.lidState, d.canResume(), code) {
			if code == -3817 {
				endDirect("已在系统中停止共享")
			} else if code != 0 {
				endDirect(fmt.Sprintf("%s (%d)", message, code))
			} else {
				endDirect(message)
			}
			return
		}
		// Keep T packets, TLS and power ownership live. A delayed callback
		// belonging to this stream can no longer tear down its replacement.
		d.stream.Store(nil)
		call(stream.id, "release")
		controlsNow.reset()
		if active {
			controlsNow.first.arm(d.target)
		}
		label("扩展屏重新配置中，正在恢复画面…")
		if d.recovery.attempts == 1 {
			d.retries = 0
			until := d.recovery.until
			time.AfterFunc(time.Until(until), func() {
				actions <- func() {
					if currentCapture.Load() == d && d.recovery.active && d.recovery.until == until {
						endDirect("扩展屏采集恢复超时")
					}
				}
			})
		}
		d.waitForScreen()
	}
}

func onStopped(_ ID, _ SEL, stream, err ID) {
	if d := currentCapture.Load(); d != nil {
		if s := d.stream.Load(); s != nil && s.id == stream {
			d.streamStopped(s, err, "屏幕共享已中断")
		}
	}
}
func onSample(_ ID, _ SEL, stream, buffer ID, kind int64) {
	d := currentCapture.Load()
	if d == nil || buffer == 0 || !isValid(buffer) {
		return
	}
	s := d.stream.Load()
	if s == nil || s.id != stream {
		return
	}
	if kind == 1 {
		if b := pcm(buffer); len(b) > 0 {
			select {
			case d.sound <- packet('A', b):
			default:
			}
		}
		return
	}
	if kind != 0 || d.sending.Load() {
		return
	}
	pixel := frameBuffer(buffer)
	if pixel == 0 {
		return
	}
	if s.waiting.Load() && s.waiting.CompareAndSwap(true, false) {
		actions <- func() {
			if currentCapture.Load() == d && d.stream.Load() == s {
				d.recovery.active = false
				label("正在共享 MacCast 2K 扩展屏")
			}
		}
	}
	rate := d.rate.Load()
	if d.vtBroken.Load() {
		rate = 30
		d.rate.Store(rate)
	}
	if rate < d.limit && !d.gate.admit(time.Since(d.began), rate) {
		return
	}
	pool := call(cl("NSAutoreleasePool"), "new")
	defer call(pool, "drain")
	if d.encode(pixel) {
		return
	}
	ci := call(cl("CIImage"), "imageWithCVPixelBuffer:", pixel)
	doc := call(context, "JPEGRepresentationOfImage:colorSpace:options:", ci, rgb, options)
	if doc == 0 {
		return
	}
	size := int(call(doc, "length"))
	if size <= 0 || size > maxFrame {
		return
	}
	b := make([]byte, 5+size)
	b[0] = 'V'
	binary.LittleEndian.PutUint32(b[1:], uint32(size))
	call(doc, "getBytes:length:", &b[5], size)
	d.sending.Store(true)
	select {
	case d.video <- b:
		d.started.Store(true)
	default:
		d.sending.Store(false)
	}
}
func pcm(buffer ID) []byte {
	n := int(samples(buffer))
	if n < 1 || n > maxAudio/4 {
		return nil
	}
	desc := formatDesc(buffer)
	if desc == 0 {
		return nil
	}
	a := audioDesc(desc)
	if a == nil || a.Rate != 48000 || a.Format != 0x6c70636d || a.Bits != 32 || a.Flags&1 == 0 || a.Channels != 2 {
		return nil
	}
	list := audioList{}
	var retain uintptr
	if audioData(buffer, nil, &list, unsafe.Sizeof(list), 0, 0, 0, &retain) != 0 {
		return nil
	}
	if retain != 0 {
		defer release(retain)
	}
	if list.Count != 1 && list.Count != 2 {
		return nil
	}
	out := make([]byte, n*4)
	for ch := 0; ch < 2; ch++ {
		idx, step, offset := 0, 2, ch
		if list.Count == 2 {
			idx, step, offset = ch, 1, 0
		}
		b := list.Buffers[idx]
		if int(b.Size) < 4*n*step || b.Data == nil {
			return nil
		}
		f := unsafe.Slice((*float32)(b.Data), n*step)
		for i := 0; i < n; i++ {
			v := f[i*step+offset]
			if v > 1 {
				v = 1
			} else if v < -1 {
				v = -1
			}
			binary.LittleEndian.PutUint16(out[4*i+2*ch:], uint16(int16(v*32767)))
		}
	}
	return out
}
