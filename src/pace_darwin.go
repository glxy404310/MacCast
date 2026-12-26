package main

import (
	"encoding/binary"
	"strconv"
	"strings"
	"time"
)

func (d *capture) probe() []byte {
	var data [10]byte
	binary.LittleEndian.PutUint64(data[:], uint64(time.Since(d.began).Milliseconds()))
	data[8] = byte(d.rate.Load())
	if d.extended {
		data[9] = 1
	}
	return packet('T', data[:])
}
func feedback(msg string) {
	d := currentCapture.Load()
	if d == nil || !d.modern || !d.started.Load() || d.vtBroken.Load() {
		return
	}
	a := strings.Fields(msg)
	if len(a) != 3 || a[2] != "0" && a[2] != "1" {
		return
	}
	ms, err := strconv.ParseInt(a[1], 10, 48)
	if err != nil || ms < 1 {
		return
	}
	now := time.Since(d.began)
	if !d.pace.observe(now, time.Duration(ms)*time.Millisecond, a[2] == "1") {
		return
	}
	rate := d.pace.fps
	d.rate.Store(rate)
	d.encMu.Lock()
	if d.vt != 0 {
		for name, v := range map[string]int32{"ExpectedFrameRate": rate, "MaxKeyFrameInterval": rate, "AverageBitRate": d.bits(rate)} {
			if key := vtKey("CompressionPropertyKey_" + name); key != 0 {
				vtSet(d.vt, key, call(cl("NSNumber"), "numberWithInt:", v))
			}
		}
	}
	d.encMu.Unlock()
	if s := d.stream.Load(); s != nil && d.config != 0 {
		call(d.config, "setMinimumFrameInterval:", cmTime{1, rate, 1, 0})
		call(s.id, "updateConfiguration:completionHandler:", d.config, ID(0))
	}
}
