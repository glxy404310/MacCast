package main

import (
	"math"
	"strings"
	"time"
)

type point struct{ X, Y float64 }
type rectangle struct{ X, Y, W, H float64 }

// First remote press on an extended display. Keep its matching release and
// subsequent moves in order, without blocking the AppKit loop or retrying clicks.
type firstClick struct {
	target         uint32
	area           rectangle
	pos            point
	positioned     bool
	pending        []string
	since, matched time.Time
}

func (g *firstClick) arm(target uint32) { *g = firstClick{target: target} }
func (g *firstClick) waiting() bool     { return len(g.pending) > 0 }
func (g *firstClick) hold(msg string) bool {
	if len(msg) > 40 {
		return false
	}
	n := len(g.pending)
	if strings.HasPrefix(msg, "m ") && n > 0 && strings.HasPrefix(g.pending[n-1], "m ") {
		g.pending[n-1] = msg
		return true
	}
	if n >= 256 {
		return false
	}
	g.pending = append(g.pending, msg)
	return true
}
func (r rectangle) contains(p point) bool {
	return r.W > 1 && r.H > 1 && p.X >= r.X && p.Y >= r.Y && p.X < r.X+r.W && p.Y < r.Y+r.H
}
func (g *firstClick) begin(now time.Time, msg string, target uint32, r rectangle, pos point, move func(uint32, point) int32) bool {
	if g.target == 0 || g.target != target || !g.positioned || !r.contains(pos) || g.waiting() {
		return false
	}
	local := point{pos.X - r.X, pos.Y - r.Y}
	if move(target, local) != 0 {
		return false
	}
	g.area, g.pos, g.since = r, pos, now
	return g.hold(msg)
}

// A non-nil slice is returned exactly once. Failure cancels all deferred events.
func (g *firstClick) poll(now time.Time, target uint32, r rectangle, p point, valid bool) ([]string, bool) {
	if !g.waiting() {
		return nil, false
	}
	if target != g.target || r != g.area || now.Sub(g.since) > 240*time.Millisecond {
		g.arm(0)
		return nil, true
	}
	if !valid || !r.contains(p) || math.Hypot(p.X-g.pos.X, p.Y-g.pos.Y) > 2 {
		g.matched = time.Time{}
		return nil, false
	}
	if g.matched.IsZero() {
		g.matched = now
		return nil, false
	}
	if now.Sub(g.matched) < 12*time.Millisecond || now.Sub(g.since) < 24*time.Millisecond {
		return nil, false
	}
	events := g.pending
	g.arm(0)
	return events, false
}
