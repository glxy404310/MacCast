package main

import (
	"github.com/ebitengine/purego/objc"
	"time"
)

var virtualItem, mirrorItem, smoothItem, hevcItem ID

func syncOptionItems() {
	jpeg := call(compatibleItem, "state") != 0
	call(hevcItem, "setEnabled:", !jpeg)
	call(smoothItem, "setEnabled:", !jpeg && call(mirrorItem, "state") == 0)
}
func changeMode(_ ID, _ SEL, item ID) {
	if currentCapture.Load() != nil {
		notice("请先停止直连投屏", "停止后选择模式，再开始直连。")
		return
	}
	defer syncOptionItems()
	if item == hevcItem {
		if call(item, "state") == 0 {
			save("hevc", "1")
			call(item, "setState:", 1)
		} else {
			save("hevc", "")
			call(item, "setState:", 0)
		}
		return
	}
	if item == smoothItem {
		if call(item, "state") == 0 {
			save("fixed60", "")
			call(item, "setState:", 1)
		} else {
			save("fixed60", "1")
			call(item, "setState:", 0)
		}
		return
	}
	if item == mirrorItem {
		save("screen", "mirror")
	} else {
		save("screen", "extend")
	}
	markMode()
}
func markMode() {
	if load("screen") == "mirror" {
		call(mirrorItem, "setState:", 1)
		call(virtualItem, "setState:", 0)
	} else {
		call(mirrorItem, "setState:", 0)
		call(virtualItem, "setState:", 1)
	}
}
func supports(class string, names ...string) bool {
	c := cl(class)
	if c == 0 {
		return false
	}
	for _, n := range names {
		if call(c, "instancesRespondToSelector:", selector(n))&255 == 0 {
			return false
		}
	}
	return true
}

// Create a temporary display without changing any existing screen mode, position or main display.
func (d *capture) createScreen(hz int32) bool {
	if !supports("CGVirtualDisplayDescriptor", "setQueue:", "setName:", "setVendorID:", "setProductID:", "setSerialNum:", "setMaxPixelsWide:", "setMaxPixelsHigh:", "setSizeInMillimeters:") ||
		!supports("CGVirtualDisplay", "initWithDescriptor:", "displayID", "applySettings:") ||
		!supports("CGVirtualDisplaySettings", "setModes:", "setHiDPI:") ||
		!supports("CGVirtualDisplayMode", "initWithWidth:height:refreshRate:") {
		return false
	}
	desc := call(cl("CGVirtualDisplayDescriptor"), "new")
	if desc == 0 {
		return false
	}
	defer call(desc, "release")
	call(desc, "setQueue:", queue)
	call(desc, "setName:", ns("MacCast 2K"))
	call(desc, "setVendorID:", uint32(0x4d43))
	call(desc, "setProductID:", uint32(0x0500))
	call(desc, "setSerialNum:", uint32(25601440+hz))
	call(desc, "setMaxPixelsWide:", uint32(2560))
	call(desc, "setMaxPixelsHigh:", uint32(1440))
	call(desc, "setSizeInMillimeters:", point{598, 336})
	v := call(call(cl("CGVirtualDisplay"), "alloc"), "initWithDescriptor:", desc)
	if v == 0 {
		return false
	}
	ok := false
	defer func() {
		if !ok {
			call(v, "release")
		}
	}()
	mode := call(call(cl("CGVirtualDisplayMode"), "alloc"), "initWithWidth:height:refreshRate:", uint32(2560), uint32(1440), float64(hz))
	if mode == 0 {
		return false
	}
	defer call(mode, "release")
	cfg := call(cl("CGVirtualDisplaySettings"), "new")
	if cfg == 0 {
		return false
	}
	defer call(cfg, "release")
	call(cfg, "setHiDPI:", uint32(0))
	call(cfg, "setModes:", call(cl("NSArray"), "arrayWithObject:", mode))
	if !objc.Send[bool](v, selector("applySettings:"), cfg) {
		return false
	}
	id := uint32(call(v, "displayID"))
	if id == 0 || id == d.original {
		return false
	}
	d.virtual = v
	d.target = id
	d.limit = hz
	ok = true
	return true
}
func (d *capture) prepareScreen() {
	d.original = screen()
	d.target = d.original
	d.limit = 60
	d.modern = d.socket.ConnectionState().NegotiatedProtocol == mediaPro
	if call(virtualItem, "state") == 0 {
		d.chooseDisplay()
		return
	}
	label("正在创建 MacCast 2K 扩展屏…")
	if !(d.modern && call(smoothItem, "state") != 0 && call(compatibleItem, "state") == 0 && d.createScreen(120)) && !d.createScreen(60) {
		endDirect("扩展屏不可用，请选择主屏镜像")
		return
	}
	d.waitForScreen()
}
func (d *capture) waitForScreen() {
	if d.retries >= 18 {
		endDirect("未找到扩展屏，请关闭高刷重试或选择主屏镜像")
		return
	}
	d.retries++
	time.AfterFunc(180*time.Millisecond, func() {
		actions <- func() {
			if currentCapture.Load() == d {
				d.chooseDisplay()
			}
		}
	})
}
func (d *capture) releaseScreen() {
	if d.config != 0 {
		call(d.config, "release")
		d.config = 0
	}
	if d.virtual != 0 {
		call(d.virtual, "release")
		d.virtual = 0
	}
}
func showRemotePointer(show bool) {
	d := currentCapture.Load()
	if d == nil || !d.modern || d.config == 0 || d.cursorShown == show {
		return
	}
	d.cursorShown = show
	call(d.config, "setShowsCursor:", show)
	if s := d.stream.Load(); s != nil {
		call(s.id, "updateConfiguration:completionHandler:", d.config, ID(0))
	}
}
func controlDisplay() uint32 {
	if d := currentCapture.Load(); d != nil {
		return d.target
	}
	return screen()
}
