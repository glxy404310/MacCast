package main

import (
	"errors"
	"testing"
)

type fakePower struct {
	disabled, marked, displaying, failRestore, failMark bool
	writes                                              int
}

func (f *fakePower) newLease() *lease {
	return &lease{owned: f.marked, powerOps: powerOps{
		read: func() (bool, error) { return f.disabled, nil },
		set: func(v bool) error {
			if !v && f.failRestore {
				return errors.New("power service down")
			}
			f.disabled = v
			f.writes++
			return nil
		},
		mark: func(v bool) error {
			if f.failMark {
				return errors.New("read only")
			}
			f.marked = v
			return nil
		},
		display: func(v bool) { f.displaying = v },
	}}
}
func TestLidPower(t *testing.T) {
	f := new(fakePower)
	l := f.newLease()
	if l.update(false) != 'B' || f.writes != 0 {
		t.Fatal("battery")
	}
	for i := 0; i < 100; i++ {
		if l.update(true) != 'A' || !f.disabled || !f.marked || !f.displaying {
			t.Fatal("missing protection")
		}
	}
	if f.writes != 1 {
		t.Fatal("repeated power writes")
	}
	if l.update(false) != 'B' || f.disabled || f.marked || f.displaying {
		t.Fatal("unplug")
	}
	if l.update(true) != 'A' {
		t.Fatal("replug")
	}
	if l.restore() != nil || f.disabled || f.marked || f.displaying {
		t.Fatal("lost socket")
	}
	if l.restore() != nil || f.writes != 4 {
		t.Fatal("idempotent close")
	}
}
func TestPreservePriorOverride(t *testing.T) {
	f := &fakePower{disabled: true}
	l := f.newLease()
	if l.update(true) != 'P' || l.restore() != nil || f.writes != 0 || !f.disabled || f.marked || f.displaying {
		t.Fatal("other override changed")
	}
}
func TestLidCrash(t *testing.T) {
	f := &fakePower{failMark: true}
	if f.newLease().update(true) != 'E' || f.disabled {
		t.Fatal("untracked override")
	}
	f.failMark = false
	l := f.newLease()
	l.update(true)
	f.failRestore = true
	if l.restore() == nil || !f.marked {
		t.Fatal("failed restore lost ownership")
	}
	f.failRestore = false
	if f.newLease().restore() != nil || f.disabled || f.marked {
		t.Fatal("restart recovery failed")
	}
}
func TestParse(t *testing.T) {
	for s, v := range map[string]bool{"System-wide power settings:\nCurrently in use:": false, " SleepDisabled\t\t1\n": true, "SleepDisabled    0": false} {
		got, e := readStatus(s)
		if e != nil || got != v {
			t.Fatal(s)
		}
	}
	for _, s := range []string{"", "unknown", "SleepDisabled ?"} {
		if _, e := readStatus(s); e == nil {
			t.Fatal(s)
		}
	}
}
