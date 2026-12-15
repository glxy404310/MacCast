package main

import "testing"

func TestLidRequiresFreshMediaFeedback(t *testing.T) {
	for _, x := range []struct {
		now, sent int64
		ok        bool
	}{{250, 0, false}, {2000, 1900, true}, {4100, 1100, false}, {2000, 2100, false}, {4000, 1001, true}} {
		if liveEcho(x.now, x.sent) != x.ok {
			t.Fatal(x)
		}
	}
}
