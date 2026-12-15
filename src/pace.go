package main

import "time"

// Only a persistent media backlog or rendering loss requests a lower rate.
// Quiet desktops need no duplicate frames and do not count as congestion.
type pacing struct {
	limit, fps    int32
	bad, good     int
	last, changed time.Duration
}

func (p *pacing) observe(now, sent time.Duration, drops bool) bool {
	if sent <= p.last || sent > now || now-sent > 5*time.Second {
		return false
	}
	p.last = sent
	if sent < p.changed+time.Second {
		return false
	}
	lag := now - sent
	if lag >= 85*time.Millisecond || drops {
		p.bad++
		p.good = 0
	} else if lag < 42*time.Millisecond {
		p.good++
		p.bad = 0
	} else {
		p.bad = 0
		p.good = 0
	}
	if p.bad >= 3 && p.fps > 30 {
		p.fps /= 2
	} else if p.good >= 24 && p.fps < p.limit {
		p.fps *= 2
	} else {
		return false
	}
	p.bad = 0
	p.good = 0
	p.changed = now
	return true
}
func rateBits(rate int32) int32 {
	if rate >= 120 {
		return 68000000
	}
	if rate >= 60 {
		return 44000000
	}
	return 28000000
}

type frameGate struct {
	next time.Duration
	last int32
}

func (g *frameGate) admit(now time.Duration, rate int32) bool {
	if rate <= 0 {
		return false
	}
	period := time.Second / time.Duration(rate)
	if rate != g.last || now > g.next+period {
		g.next = now
		g.last = rate
	}
	if now+period/6 < g.next {
		return false
	}
	g.next += period
	return true
}
