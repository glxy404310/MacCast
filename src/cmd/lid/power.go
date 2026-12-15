package main

import (
	"errors"
	"strings"
)

type powerOps struct {
	read    func() (bool, error)
	set     func(bool) error
	mark    func(bool) error
	display func(bool)
}
type lease struct {
	powerOps
	owned, active bool
}

func readStatus(s string) (bool, error) {
	found := false
	for _, line := range strings.Split(s, "\n") {
		if strings.Contains(line, "System-wide power settings:") {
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
func (l *lease) restore() error {
	if l.active {
		l.display(false)
		l.active = false
	}
	if !l.owned {
		return nil
	}
	if err := l.set(false); err != nil {
		return err
	}
	disabled, err := l.read()
	if err != nil || disabled {
		return errors.New("restore not confirmed")
	}
	if err = l.mark(false); err != nil {
		return err
	}
	l.owned = false
	return nil
}
func (l *lease) update(ac bool) byte {
	if !ac {
		if l.restore() != nil {
			return 'E'
		}
		return 'B'
	}
	if !l.active {
		if l.owned && l.restore() != nil {
			return 'E'
		}
		disabled, e := l.read()
		if e != nil {
			return 'E'
		}
		if !disabled {
			// Write the root-only recovery record before changing any power setting.
			if l.mark(true) != nil {
				return 'E'
			}
			l.owned = true
			if l.set(true) != nil {
				l.restore()
				return 'E'
			}
			if ok, e := l.read(); e != nil || !ok {
				l.restore()
				return 'E'
			}
		}
		l.display(true)
		l.active = true
	}
	if !l.owned {
		return 'P'
	}
	return 'A'
}
