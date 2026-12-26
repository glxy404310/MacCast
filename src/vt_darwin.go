package main

import (
	"encoding/binary"
	"github.com/ebitengine/purego"
	"time"
	"unsafe"
)

var (
	compatibleItem                   ID
	vtHandle, vtCallback, vtSequence uintptr
	vtCreate                         func(uintptr, int32, int32, uint32, ID, ID, ID, uintptr, uintptr, *uintptr) int32
	vtSet                            func(uintptr, ID, ID) int32
	vtPrepare                        func(uintptr) int32
	vtEncode                         func(uintptr, ID, cmTime, cmTime, ID, uintptr, *uint32) int32
	vtInvalidate                     func(uintptr)
	blockBuffer                      func(ID) ID
	blockSize                        func(ID) uintptr
	copyBlock                        func(ID, uintptr, uintptr, *byte) int32
	parameter, hevcParameter         func(ID, uintptr, **byte, *uintptr, *uintptr, *int32) int32
)

func compatibleClick(_ ID, _ SEL, _ ID) {
	if currentCapture.Load() != nil {
		notice("请先停止直连投屏", "下次开始时使用所选编码。")
		return
	}
	if call(compatibleItem, "state") == 0 {
		save("jpeg", "1")
		call(compatibleItem, "setState:", 1)
	} else {
		save("jpeg", "")
		call(compatibleItem, "setState:", 0)
	}
	syncOptionItems()
}

// Keep capture and the JPEG option usable even if an optional VT symbol is unavailable.
func setupVideo() {
	defer func() {
		if recover() != nil {
			vtCallback = 0
		}
	}()
	vtHandle = library("VideoToolbox")
	cm := library("CoreMedia")
	purego.RegisterLibFunc(&vtCreate, vtHandle, "VTCompressionSessionCreate")
	purego.RegisterLibFunc(&vtSet, vtHandle, "VTSessionSetProperty")
	purego.RegisterLibFunc(&vtPrepare, vtHandle, "VTCompressionSessionPrepareToEncodeFrames")
	purego.RegisterLibFunc(&vtEncode, vtHandle, "VTCompressionSessionEncodeFrame")
	purego.RegisterLibFunc(&vtInvalidate, vtHandle, "VTCompressionSessionInvalidate")
	purego.RegisterLibFunc(&hevcParameter, cm, "CMVideoFormatDescriptionGetHEVCParameterSetAtIndex")
	purego.RegisterLibFunc(&parameter, cm, "CMVideoFormatDescriptionGetH264ParameterSetAtIndex")
	purego.RegisterLibFunc(&blockBuffer, cm, "CMSampleBufferGetDataBuffer")
	purego.RegisterLibFunc(&blockSize, cm, "CMBlockBufferGetDataLength")
	purego.RegisterLibFunc(&copyBlock, cm, "CMBlockBufferCopyDataBytes")
	vtCallback = purego.NewCallback(compressed)
}
func vtKey(name string) ID {
	if p := findSymbol(vtHandle, "kVT"+name); p != nil {
		return *p
	}
	return 0
}
func (d *capture) openEncoder(w, h int) bool {
	if vtCallback == 0 {
		return false
	}
	if d.modern && call(hevcItem, "state") != 0 && d.tryCodec(w, h, true) {
		return true
	}
	return d.tryCodec(w, h, false)
}
func (d *capture) bits(rate int32) int32 {
	b := rateBits(rate)
	if d.hevc {
		return b * 3 / 4
	}
	return b
}
func (d *capture) tryCodec(w, h int, hevc bool) bool {
	d.hevc = hevc
	typ := uint32(0x61766331)
	if hevc {
		typ = 0x68766331
	}
	vtSequence++
	d.vtID = vtSequence
	yes := call(cl("NSNumber"), "numberWithBool:", true)
	no := call(cl("NSNumber"), "numberWithBool:", false)
	spec := call(cl("NSMutableDictionary"), "dictionary")
	for _, name := range []string{"EnableHardwareAcceleratedVideoEncoder", "EnableLowLatencyRateControl"} {
		if key := vtKey("VideoEncoderSpecification_" + name); key != 0 {
			call(spec, "setObject:forKey:", yes, key)
		}
	}
	for _, mode := range []ID{spec, 0} {
		var enc uintptr
		if vtCreate(0, int32(w), int32(h), typ, mode, 0, 0, vtCallback, d.vtID, &enc) != 0 || enc == 0 {
			continue
		}
		set := func(name string, value ID) bool {
			key := vtKey("CompressionPropertyKey_" + name)
			return key != 0 && vtSet(enc, key, value) == 0
		}
		num := func(n int32) ID { return call(cl("NSNumber"), "numberWithInt:", n) }
		set("RealTime", yes)
		set("AllowFrameReordering", no)
		set("ExpectedFrameRate", num(d.limit))
		set("MaxKeyFrameInterval", num(d.limit))
		set("MaxFrameDelayCount", num(1))
		if set("AverageBitRate", num(d.bits(d.limit))) && vtPrepare(enc) == 0 {
			d.vt = enc
			return true
		}
		vtInvalidate(enc)
		release(enc)
	}
	return false
}
func (d *capture) closeEncoder() {
	d.encMu.Lock()
	defer d.encMu.Unlock()
	d.releaseEncoderLocked()
}
func (d *capture) releaseEncoderLocked() {
	if d.vt != 0 {
		vtInvalidate(d.vt)
		release(d.vt)
		d.vt = 0
	}
}
func (d *capture) encode(pixel ID) bool {
	d.encMu.Lock()
	defer func() {
		if d.vtBroken.Load() {
			d.releaseEncoderLocked()
		}
		d.encMu.Unlock()
	}()
	if currentCapture.Load() != d {
		return true
	}
	if d.vt == 0 || d.vtBroken.Load() {
		return false
	}
	if d.vtStart.IsZero() {
		d.vtStart = time.Now()
	}
	elapsed := time.Since(d.vtStart)
	if !d.started.Load() && elapsed > 2*time.Second {
		d.vtBroken.Store(true)
		return false
	}
	pts := cmTime{elapsed.Nanoseconds(), 1000000000, 1, 0}
	var flags uint32
	if vtEncode(d.vt, pixel, pts, cmTime{1, d.rate.Load(), 1, 0}, 0, 0, &flags) != 0 {
		d.vtBroken.Store(true)
		return false
	}
	return !d.vtBroken.Load()
}

// VT owns the sample until this callback returns. Never discard a coded reference
// picture in a live session. Apply backpressure before submitting raw pixels.
func compressed(ref, source uintptr, status int32, flags uint32, sample ID) {
	d := currentCapture.Load()
	if d == nil || d.vtID != ref || d.vtBroken.Load() {
		return
	}
	if status != 0 {
		d.vtBroken.Store(true)
		return
	}
	if sample == 0 || flags&2 != 0 {
		return
	}
	p := annexPacket(sample, d.hevc)
	if p == nil {
		d.vtBroken.Store(true)
		return
	}
	d.sending.Store(true)
	select {
	case d.video <- p:
		d.started.Store(true)
	case <-d.stop:
	}
}
func annexPacket(sample ID, hevc bool) []byte {
	block, desc := blockBuffer(sample), formatDesc(sample)
	if block == 0 || desc == 0 {
		return nil
	}
	n := blockSize(block)
	if n < 5 || n > maxFrame {
		return nil
	}
	b := make([]byte, 5+int(n))
	if copyBlock(block, 0, n, &b[5]) != 0 {
		return nil
	}
	idr, ok := convertAnnex(b[5:], hevc)
	if !ok {
		return nil
	}
	if idr {
		prefix := make([]byte, 5, 256)
		count := uintptr(2)
		getParam := parameter
		if hevc {
			count = 3
			getParam = hevcParameter
		}
		minimum := count
		for i := uintptr(0); i < count; i++ {
			var data *byte
			var size uintptr
			var length int32
			if getParam(desc, i, &data, &size, &count, &length) != 0 || length != 4 || count < minimum || count > 16 || size == 0 || size > 65536 || data == nil {
				return nil
			}
			prefix = append(prefix, 0, 0, 0, 1)
			prefix = append(prefix, unsafe.Slice(data, int(size))...)
		}
		b = append(prefix, b[5:]...)
	}
	if len(b)-5 > maxFrame {
		return nil
	}
	b[0] = 'H'
	if hevc {
		b[0] = 'X'
	}
	binary.LittleEndian.PutUint32(b[1:], uint32(len(b)-5))
	return b
}
