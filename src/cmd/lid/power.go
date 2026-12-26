package main

import (
	"errors"
	"strings"
)

type powerOps struct {
	read  func() (bool, error)
	set   func(bool) error
	mark  func(bool) error
	hold  func(bool) bool
	pause func()
	note  func(string)
}
type lease struct {
	powerOps
	owned, active       bool
	checkEvery, beats   int
	reapplied, conflict bool
	lidClosed           bool
}

func readStatus(s string) (bool, error) {
	found := false
	for _, line := range strings.Split(s, "\n") {
		if strings.Contains(line, "System-wide power settings:") || strings.Contains(line, "Currently in use:") {
			found = true
		}
		f := strings.Fields(line)
		if len(f) > 0 && strings.EqualFold(f[0], "SleepDisabled") {
			if len(f) == 2 && (f[1] == "0" || f[1] == "1") {
				return f[1] == "1", nil
			}
			return false, errors.New("invalid sleep setting")
		}
	}
	// pmset omits this key when no override has ever been written.
	if found {
		return false, nil
	}
	return false, errors.New("unknown power settings")
}
func (l *lease) probe(ac bool) byte {
	disabled, err := l.read()
	switch {
	case err != nil:
		return 'E'
	case disabled:
		return 'p'
	case !ac:
		return 'b'
	default:
		return 'R'
	}
}

func (l *lease) release() error {
	if err := l.mark(false); err != nil {
		return err
	}
	l.owned = false
	return nil
}

func (l *lease) restore() error {
	l.lidClosed = false
	l.beats, l.reapplied, l.conflict = 0, false, false
	if l.active {
		l.hold(false)
		l.active = false
	}
	if !l.owned {
		return nil
	}
	for attempt := 0; attempt < 2; attempt++ {
		if attempt > 0 && l.pause != nil {
			l.pause()
		}
		if err := l.set(false); err != nil {
			return err
		}
		disabled, err := l.read()
		if err != nil {
			return err
		}
		if !disabled {
			return l.release()
		}
	}
	if l.note != nil {
		l.note("SleepDisabled still 1 after two successful restores; another utility may be enforcing it")
	}
	return l.release()
}

func (l *lease) heartbeat(ac, closed bool) byte {
	// Another lid utility can react at this exact edge. Verify the setting
	// now instead of waiting for the next periodic read.
	if closed && !l.lidClosed && l.active {
		l.beats = l.checkEvery
	}
	state := l.update(ac)
	l.lidClosed = closed && l.active
	if state == 'A' && closed {
		return 'L'
	}
	return state
}

func (l *lease) yieldConflict() byte {
	l.hold(false)
	l.active = false
	l.conflict = true
	if l.release() != nil {
		return 'E'
	}
	return 'C'
}

func (l *lease) update(ac bool) byte {
	if !ac {
		if l.restore() != nil {
			return 'E'
		}
		return 'B'
	}
	if l.conflict {
		return 'C'
	}
	if l.checkEvery <= 0 {
		l.checkEvery = 4
	}
	if l.active {
		l.beats++
	} else if l.owned && l.restore() != nil {
		return 'E'
	}
	if !l.active || l.beats >= l.checkEvery {
		l.beats = 0
		disabled, err := l.read()
		if err != nil {
			return 'E'
		}
		// Never change the global setting, or report ready, on a partial hold.
		if !l.active {
			if !l.hold(true) {
				l.hold(false)
				return 'I'
			}
			l.active = true
		}
		if !disabled {
			if l.owned {
				// Allow one repair per session, then stop competing with another writer.
				if l.reapplied {
					return l.yieldConflict()
				}
				l.reapplied = true
			} else {
				// Persist recovery ownership before the first power change.
				if l.mark(true) != nil {
					l.restore()
					return 'E'
				}
				l.owned = true
			}
			if l.set(true) != nil {
				l.restore()
				return 'E'
			}
			ok, err := l.read()
			if err == nil && !ok && l.reapplied {
				return l.yieldConflict()
			}
			if err != nil || !ok {
				l.restore()
				return 'E'
			}
		}
	}
	if !l.owned {
		return 'P'
	}
	return 'A'
}
