package main

import (
	"testing"
	"time"
)

func TestPace(t *testing.T) {
	p := pacing{limit: 120, fps: 120}
	ms := int64(1100)
	observe := func(latency int64, drop bool, n int) {
		for i := 0; i < n; i++ {
			ms += 250
			p.observe(time.Duration(ms+latency)*time.Millisecond, time.Duration(ms)*time.Millisecond, drop)
		}
	}
	observe(100, false, 2)
	if p.fps != 120 {
		t.Fatal("too early")
	}
	observe(100, false, 1)
	if p.fps != 60 {
		t.Fatal("backlog")
	}
	observe(20, true, 9)
	if p.fps != 30 {
		t.Fatal("draw overload")
	}
	observe(18, false, 65)
	if p.fps != 120 {
		t.Fatal("recovery")
	}
	var g frameGate
	for _, rate := range []int32{120, 60, 30} {
		n := 0
		for i := 0; i < 120; i++ {
			if g.admit(time.Second*time.Duration(i)/120, rate) {
				n++
			}
		}
		if n != int(rate) {
			t.Fatalf("cadence %d != %d", n, rate)
		}
	}
}
