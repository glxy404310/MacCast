package main

import (
	"github.com/ebitengine/purego"
	"math"
	"strconv"
	"strings"
	"time"
)

var (
	findSymbol                  func(uintptr, string) *ID
	sourceFlags                 func(int32) uint64
	moveOnDisplay               func(uint32, point) int32
	trust, canPost, requestPost func() bool
	getEvent                    func(uintptr) uintptr
	location                    func(uintptr) point
	warp                        func(point) int32
	screen                      func() uint32
	bounds                      func(uint32) rectangle
	mouse                       func(uintptr, uint32, point, uint32) uintptr
	keyboard                    func(uintptr, uint16, bool) uintptr
	wheel                       func(uintptr, uint32, uint32, int32) uintptr
	post                        func(uint32, uintptr)
	release                     func(uintptr)
	flags                       func(uintptr, uint64)
	field                       func(uintptr, uint32, int64)
)

func library(n string) uintptr {
	v, e := purego.Dlopen("/System/Library/Frameworks/"+n+".framework/"+n, purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if e != nil {
		panic(e)
	}
	return v
}
func native() {
	library("AppKit")
	a := library("ApplicationServices")
	cg := library("CoreGraphics")
	purego.RegisterLibFunc(&findSymbol, purego.RTLD_DEFAULT, "dlsym")
	purego.RegisterLibFunc(&sourceFlags, cg, "CGEventSourceFlagsState")
	purego.RegisterLibFunc(&trust, a, "AXIsProcessTrusted")
	purego.RegisterLibFunc(&canPost, cg, "CGPreflightPostEventAccess")
	purego.RegisterLibFunc(&requestPost, cg, "CGRequestPostEventAccess")
	purego.RegisterLibFunc(&getEvent, cg, "CGEventCreate")
	purego.RegisterLibFunc(&location, cg, "CGEventGetLocation")
	purego.RegisterLibFunc(&moveOnDisplay, cg, "CGDisplayMoveCursorToPoint")
	purego.RegisterLibFunc(&warp, cg, "CGWarpMouseCursorPosition")
	purego.RegisterLibFunc(&screen, cg, "CGMainDisplayID")
	purego.RegisterLibFunc(&bounds, cg, "CGDisplayBounds")
	purego.RegisterLibFunc(&mouse, cg, "CGEventCreateMouseEvent")
	purego.RegisterLibFunc(&keyboard, cg, "CGEventCreateKeyboardEvent")
	purego.RegisterLibFunc(&wheel, cg, "CGEventCreateScrollWheelEvent")
	purego.RegisterLibFunc(&flags, cg, "CGEventSetFlags")
	purego.RegisterLibFunc(&post, cg, "CGEventPost")
	purego.RegisterLibFunc(&field, cg, "CGEventSetIntegerValueField")
	purego.RegisterLibFunc(&release, library("CoreFoundation"), "CFRelease")
}

var keys = map[int]uint16{
	65: 0, 66: 11, 67: 8, 68: 2, 69: 14, 70: 3, 71: 5, 72: 4, 73: 34, 74: 38, 75: 40, 76: 37, 77: 46, 78: 45, 79: 31, 80: 35, 81: 12, 82: 15, 83: 1, 84: 17, 85: 32, 86: 9, 87: 13, 88: 7, 89: 16, 90: 6,
	48: 29, 49: 18, 50: 19, 51: 20, 52: 21, 53: 23, 54: 22, 55: 26, 56: 28, 57: 25,
	8: 51, 9: 48, 13: 36, 16: 56, 17: 55, 18: 58, 20: 57, 27: 53, 32: 49, 33: 116, 34: 121, 35: 119, 36: 115, 37: 123, 38: 126, 39: 124, 40: 125, 45: 114, 46: 117,
	96: 82, 97: 83, 98: 84, 99: 85, 100: 86, 101: 87, 102: 88, 103: 89, 104: 91, 105: 92, 106: 67, 107: 69, 109: 78, 110: 65, 111: 75,
	112: 122, 113: 120, 114: 99, 115: 118, 116: 96, 117: 97, 118: 98, 119: 100, 120: 101, 121: 109, 122: 103, 123: 111,
	186: 41, 187: 24, 188: 43, 189: 27, 190: 47, 191: 44, 192: 50, 219: 33, 220: 42, 221: 30, 222: 39, 226: 10,
	160: 56, 161: 60, 162: 55, 163: 62, 164: 58, 165: 61,
}

type controls struct {
	first        firstClick
	streamCursor bool
	hideAfter    time.Time
	posted       bool
	check        time.Time
	cursorState  int
	retry        bool
	down         map[uint16]bool
	buttons      [3]bool
	pos          point
	last         point
	clickTime    time.Time
	lastButton   int
	btnCount     [3]int64
	count        int64
}

func (d *controls) emit(ev uintptr, mods uint64) {
	if ev == 0 {
		return
	}
	mods |= sourceFlags(1) & (1 << 16) // HID Caps Lock
	for k, v := range d.down {
		if v {
			switch k {
			case 56, 60:
				mods |= 1 << 17
			case 59, 62:
				mods |= 1 << 18
			case 58, 61:
				mods |= 1 << 19
			case 55, 54:
				mods |= 1 << 20
			}
		}
	}
	flags(ev, mods)
	post(0, ev)
	d.posted = true
	release(ev)
}
func (d *controls) key(code uint16, press bool) {
	if d.down == nil {
		d.down = make(map[uint16]bool)
	}
	if !press && !d.down[code] {
		return
	}
	ev := keyboard(0, code, press)
	if ev != 0 && press && d.down[code] {
		field(ev, 8, 1)
	}
	d.down[code] = press
	var mods uint64
	switch code {
	case 123, 124, 125, 126, 114, 115, 116, 117, 119, 121, 96, 97, 98, 99, 100, 101, 103, 109, 111, 118, 120, 122:
		mods |= 1 << 23 // SecondaryFn
	}
	d.emit(ev, mods)
}
func (d *controls) button(b int, on bool) {
	if b < 0 || b > 2 {
		return
	}
	if !on && !d.buttons[b] {
		return
	}
	d.buttons[b] = on
	typ := []uint32{1, 3, 25}[b]
	if !on {
		typ++
	}
	e := mouse(0, typ, d.pos, uint32(b))
	if e == 0 {
		return
	}
	if on {
		if d.lastButton == b && time.Since(d.clickTime) < 450*time.Millisecond && math.Hypot(d.pos.X-d.last.X, d.pos.Y-d.last.Y) < 5 {
			d.count++
		} else {
			d.count = 1
		}
		d.last = d.pos
		d.lastButton = b
		d.btnCount[b] = d.count
		d.clickTime = time.Now()
	}
	field(e, 1, d.btnCount[b])
	d.emit(e, 0)
}
func inputAllowed() bool { return trust() && canPost() }

// Only check after a user move has settled. No coordinates are returned to the peer.
func (d *controls) verify(now time.Time) {
	if !active || !allowed || conn == nil || d.check.IsZero() || now.Before(d.check) {
		return
	}
	d.check = time.Time{}
	if d.first.waiting() || d.buttons != [3]bool{} {
		return
	}
	ev := getEvent(0)
	if ev == 0 {
		return
	}
	p := location(ev)
	release(ev)
	state := 1
	target := d.first.target
	var area rectangle
	if target != 0 {
		area = bounds(target)
	}
	if (target != 0 && !area.contains(p)) || math.Hypot(p.X-d.pos.X, p.Y-d.pos.Y) > 8 {
		if !d.retry && inputAllowed() {
			if target == 0 {
				d.retry = warp(d.pos) == 0
			} else if target == controlDisplay() && area.contains(d.pos) {
				d.retry = moveOnDisplay(target, point{d.pos.X - area.X, d.pos.Y - area.Y}) == 0
			}
			if d.retry {
				d.check = now.Add(80 * time.Millisecond)
				return
			}
		}
		state = -1
	}
	if state != d.cursorState {
		d.cursorState = state
		if state > 0 {
			send(conn, "cursor_ok")
		} else {
			send(conn, "cursor_failed")
		}
	}
}
func (d *controls) reset() {
	d.first.arm(0)
	d.hideAfter = time.Time{}
	d.clickTime = time.Time{}
	d.lastButton = -1
	d.cursorState = 0
	d.check = time.Time{}
	for k, v := range d.down {
		if v {
			d.key(k, false)
		}
	}
	for b, v := range d.buttons {
		if v {
			d.button(b, false)
		}
	}
}
func (d *controls) cancelClick() {
	d.reset()
	d.cursorState = -1
	if conn != nil {
		send(conn, "cursor_failed")
	}
	if c := currentCapture.Load(); c != nil && c.extended && active {
		d.first.arm(c.target)
	}
}
func (d *controls) advance(now time.Time) {
	if !active || !allowed || conn == nil {
		return
	}
	c := currentCapture.Load()
	if d.first.waiting() {
		if c == nil || !c.extended || !c.started.Load() {
			d.cancelClick()
			return
		}
		ev := getEvent(0)
		var p point
		if ev != 0 {
			p = location(ev)
			release(ev)
		}
		events, failed := d.first.poll(now, c.target, bounds(c.target), p, ev != 0)
		if failed {
			d.cancelClick()
			return
		}
		if len(events) == 0 {
			return
		}
		if !inputAllowed() {
			allowed = false
			notifyAccess()
			return
		}
		d.cursorState = 1
		for _, msg := range events {
			d.input(msg)
		}
		send(conn, "cursor_ok")
		// Only legacy receivers draw a local cursor after the first gesture.
		if !d.streamCursor {
			d.hideAfter = now.Add(160 * time.Millisecond)
		}
	}
	if !d.hideAfter.IsZero() && !now.Before(d.hideAfter) && d.buttons == [3]bool{} {
		d.hideAfter = time.Time{}
		showRemotePointer(false)
	}
}
func (d *controls) input(s string) {
	if d.first.waiting() {
		if !d.first.hold(s) {
			d.cancelClick()
		}
		return
	}
	a := strings.Fields(s)
	if len(a) < 3 {
		return
	}
	x, e := strconv.Atoi(a[1])
	y, f := strconv.Atoi(a[2])
	if e != nil || f != nil {
		return
	}
	switch a[0] {
	case "k":
		if code, ok := keys[x]; ok {
			d.key(code, y == 1)
		}
	case "m":
		if x < 0 || y < 0 || x > 65535 || y > 65535 {
			return
		}
		r := bounds(controlDisplay())
		if r.W <= 1 || r.H <= 1 {
			return
		}
		d.first.positioned = true
		d.pos = point{r.X + (r.W-1)*float64(x)/65535, r.Y + (r.H-1)*float64(y)/65535}
		typ, b := uint32(5), uint32(0)
		for i, v := range d.buttons {
			if v {
				typ = []uint32{6, 7, 27}[i]
				b = uint32(i)
				break
			}
		}
		d.emit(mouse(0, typ, d.pos, b), 0)
		if !d.first.waiting() && d.cursorState <= 0 && typ == 5 {
			d.retry = false
			if d.check.IsZero() {
				d.check = time.Now().Add(90 * time.Millisecond)
			}
		}
	case "b":
		if d.first.target != 0 {
			if y != 1 || x < 0 || x > 2 {
				return
			}
			c := currentCapture.Load()
			if c == nil || !c.extended || !c.started.Load() || !inputAllowed() ||
				!d.first.begin(time.Now(), s, c.target, bounds(c.target), d.pos, moveOnDisplay) {
				d.cancelClick()
				return
			}
			d.check = time.Time{}
			d.emit(mouse(0, 5, d.pos, 0), 0)
			return
		}
		d.button(x, y == 1)
	case "w":
		if x >= -12000 && x <= 12000 {
			d.emit(wheel(0, 0, 1, int32(x/2)), 0)
		}
	}
}
