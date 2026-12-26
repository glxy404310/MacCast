package main

import (
	"fmt"
	"reflect"
	"testing"
	"time"
)

func TestFirstClickCoalescesMoves(t *testing.T) {
	start := time.Unix(1, 0)
	area, dest := rectangle{100, 0, 2560, 1440}, point{120, 40}
	g := firstClick{target: 43, positioned: true}
	if !g.begin(start, "b 0 1", 43, area, dest, func(uint32, point) int32 { return 0 }) {
		t.Fatal("could not arm click")
	}
	for _, event := range []string{"k 65 1", "b 0 0"} {
		for i := 0; i < 2000; i++ {
			if !g.hold(fmt.Sprintf("m %d 20", i)) {
				t.Fatal("continuous motion cancelled the click")
			}
		}
		if !g.hold(event) {
			t.Fatal("lost event", event)
		}
	}
	g.poll(start, 43, area, dest, true)
	got, failed := g.poll(start.Add(30*time.Millisecond), 43, area, dest, true)
	want := []string{"b 0 1", "m 1999 20", "k 65 1", "m 1999 20", "b 0 0"}
	if failed || !reflect.DeepEqual(got, want) {
		t.Fatalf("wrong input order: %v", got)
	}
}

func TestFirstRemoteClick(t *testing.T) {
	for _, area := range []rectangle{{1440, 0, 2560, 1440}, {-2560, -300, 2560, 1440}, {0, -1440, 2560, 1440}} {
		var g firstClick
		g.arm(43)
		origin := time.Unix(0, 0)
		dest := point{area.X + 1234, area.Y + 1438}
		move := func(display uint32, p point) int32 {
			if display != 43 || p != (point{1234, 1438}) {
				t.Fatal("wrong display-local positioning")
			}
			return 0
		}
		if g.begin(origin, "b 0 1", 43, area, dest, move) {
			t.Fatal("clicked before first user position")
		}
		g.positioned = true
		if !g.begin(origin, "b 0 1", 43, area, dest, move) {
			t.Fatal("cannot start")
		}
		for _, m := range []string{"m 112 330", "b 0 0", "b 0 1", "b 0 0", "k 65 1", "k 65 0"} {
			if !g.hold(m) {
				t.Fatal("unexpected queue failure")
			}
		}
		poll := func(ms int, p point) []string {
			msgs, failed := g.poll(origin.Add(time.Duration(ms)*time.Millisecond), 43, area, p, true)
			if failed {
				t.Fatal("unexpected timeout")
			}
			return msgs
		}
		if poll(1, point{12, 12}) != nil || poll(11, dest) != nil || poll(18, dest) != nil {
			t.Fatal("premature click")
		}
		got := poll(26, dest)
		want := []string{"b 0 1", "m 112 330", "b 0 0", "b 0 1", "b 0 0", "k 65 1", "k 65 0"}
		if !reflect.DeepEqual(got, want) || poll(42, dest) != nil {
			t.Fatalf("event order or duplicate click: %v", got)
		}
	}
}
func TestCancelFirstRemoteClick(t *testing.T) {
	area := rectangle{100, 0, 2560, 1440}
	p := point{100, 100}
	now := time.Unix(1, 0)
	for _, why := range []string{"timeout", "moved display", "disconnect", "lost focus", "other screen", "wrong position", "changed bounds", "move failure"} {
		g := firstClick{target: 10, positioned: true}
		ok := g.begin(now, "b 1 1", 10, area, p, func(uint32, point) int32 {
			if why == "move failure" {
				return -1
			}
			return 0
		})
		if why == "move failure" {
			if ok || g.waiting() {
				t.Fatal(why)
			}
			continue
		}
		if !ok {
			t.Fatal(why)
		}
		g.hold("b 1 0")
		dest, r, id := p, area, uint32(10)
		switch why {
		case "disconnect", "lost focus":
			g.arm(0)
		case "moved display":
			id = 11
		case "other screen":
			dest.X = 99
		case "wrong position":
			dest.Y = 140
		case "changed bounds":
			r.Y++
		}
		for _, ms := range []int{2, 36, 290, 300} {
			if m, _ := g.poll(now.Add(time.Duration(ms)*time.Millisecond), id, r, dest, why != "timeout"); len(m) > 0 {
				t.Fatalf("%s leaked %v", why, m)
			}
		}
		if g.waiting() {
			t.Fatal(why)
		}
	}
}
