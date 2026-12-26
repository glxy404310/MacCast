package main

import (
	"errors"
	"testing"
)

type fakePower struct {
	disabled, marked, displaying, failRestore, failMark bool
	failHold                                            bool
	reads, writes, marks, displays                      int
}

func (f *fakePower) newLease() *lease {
	return &lease{owned: f.marked, powerOps: powerOps{
		read: func() (bool, error) {
			f.reads++
			return f.disabled, nil
		},
		set: func(v bool) error {
			if !v && f.failRestore {
				return errors.New("power service down")
			}
			f.disabled = v
			f.writes++
			return nil
		},
		mark: func(v bool) error {
			f.marks++
			if f.failMark {
				return errors.New("read only")
			}
			f.marked = v
			return nil
		},
		hold: func(v bool) bool {
			f.displays++
			f.displaying = v
			return !v || !f.failHold
		},
	}}
}

func TestLidAssertionFailure(t *testing.T) {
	for _, prior := range []bool{false, true} {
		f := &fakePower{disabled: prior, failHold: true}
		l := f.newLease()
		for range 3 {
			if state := l.update(true); state != 'I' || l.active || f.displaying || f.marked || f.disabled != prior || f.writes != 0 {
				t.Fatalf("partial power hold reported %c or left side effects: %+v", state, f)
			}
		}
		f.failHold = false
		if state := l.update(true); (state != 'A' && !prior) || (state != 'P' && prior) {
			t.Fatalf("failed to acquire after recovery: %c", state)
		}
		if l.restore() != nil || f.displaying || f.marked || f.disabled != prior {
			t.Fatalf("bad cleanup: %+v", f)
		}
	}
}
func TestRecheckPowerOnClose(t *testing.T) {
	f := new(fakePower)
	l := f.newLease()
	if l.heartbeat(true, false) != 'A' {
		t.Fatal("initial lease")
	}
	f.disabled = false
	if l.heartbeat(true, true) != 'L' || !f.disabled || f.writes != 2 {
		t.Fatal("lid-close override not repaired immediately")
	}
	reads := f.reads
	if l.heartbeat(true, true) != 'L' || f.reads != reads {
		t.Fatal("repeated work without another lid transition")
	}
	if l.heartbeat(false, true) != 'B' || f.disabled || f.displaying || f.marked {
		t.Fatal("closed lid overrode unplug protection")
	}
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
	for s, v := range map[string]bool{
		"System-wide power settings:":                    false,
		"Currently in use:":                              false,
		"System-wide power settings:\nCurrently in use:": false,
		" SleepDisabled\t\t1\n":                          true,
		"SleepDisabled    0":                             false,
	} {
		got, e := readStatus(s)
		if e != nil || got != v {
			t.Fatal(s)
		}
	}
	for _, s := range []string{"", "unknown", "SleepDisabled ?", "Currently in use:\nSleepDisabled 2"} {
		if _, e := readStatus(s); e == nil {
			t.Fatal(s)
		}
	}
}

func TestProbeReadOnly(t *testing.T) {
	f := &fakePower{marked: true}
	l := f.newLease()
	if l.probe(true) != 'R' || l.probe(false) != 'b' {
		t.Fatal("wrong power source")
	}
	f.disabled = true
	if l.probe(true) != 'p' || l.probe(false) != 'p' || f.reads != 4 {
		t.Fatal("external override must take priority")
	}
	l.read = func() (bool, error) { return true, errors.New("pmset failed") }
	if l.probe(false) != 'E' || l.probe(true) != 'E' {
		t.Fatal("read failure hidden")
	}
	if f.writes != 0 || f.marks != 0 || f.displays != 0 || !l.owned || l.active {
		t.Fatal("probe changed lease or power state")
	}
}

func TestRestoreExternalOverride(t *testing.T) {
	for _, held := range []bool{true, false} {
		f := &fakePower{marked: true, disabled: true}
		l := f.newLease()
		pauses, notes := 0, 0
		l.pause = func() { pauses++ }
		l.note = func(string) { notes++ }
		set := l.set
		l.set = func(v bool) error {
			if v {
				t.Fatal("restore tried to disable sleep")
			}
			err := set(v)
			f.disabled = held || f.writes == 1
			return err
		}
		if err := l.restore(); err != nil || l.owned || f.marked || f.disabled != held {
			t.Fatalf("held=%t: restore failed: %v, %+v", held, err, f)
		}
		if f.writes != 2 || f.reads != 2 || pauses != 1 || (notes == 1) != held {
			t.Fatalf("held=%t: pauses=%d notes=%d power=%+v", held, pauses, notes, f)
		}
		if l.restore() != nil || f.writes != 2 || f.marks != 1 {
			t.Fatal("restore retried after releasing marker")
		}
	}
}

func TestRestoreReadFailure(t *testing.T) {
	f := &fakePower{marked: true, disabled: true}
	l := f.newLease()
	read := l.read
	l.read = func() (bool, error) { return false, errors.New("pmset failed") }
	if l.restore() == nil || !f.marked || !l.owned || f.writes != 1 {
		t.Fatal("unconfirmed write lost recovery marker")
	}
	l.read = read
	if l.update(true) != 'A' || !f.disabled || !f.marked || f.writes != 3 {
		t.Fatal("next heartbeat failed to recover before acquiring lease")
	}
}

func TestPeriodicTakeover(t *testing.T) {
	f := &fakePower{disabled: true}
	l := f.newLease()
	if l.update(true) != 'P' || l.owned || f.marked || !f.displaying {
		t.Fatal("external setting not preserved")
	}
	f.disabled = false
	for i := 0; i < 3; i++ {
		if l.update(true) != 'P' || f.reads != 1 || f.writes != 0 {
			t.Fatal("rechecked too early")
		}
	}
	set := l.set
	l.set = func(v bool) error {
		if !f.marked || !l.owned {
			t.Fatal("missing recovery marker before write")
		}
		return set(v)
	}
	if l.update(true) != 'A' || !f.disabled || f.reads != 3 || f.writes != 1 || f.displays != 1 {
		t.Fatalf("failed takeover: %+v", f)
	}
	if l.restore() != nil || f.disabled || f.marked || f.displaying {
		t.Fatal("takeover leaked after disconnect")
	}
}

func TestPeriodicConflict(t *testing.T) {
	for _, unplug := range []bool{true, false} {
		f := new(fakePower)
		l := f.newLease()
		l.checkEvery = 1
		if l.update(true) != 'A' {
			t.Fatal("acquire")
		}
		f.disabled = false
		if l.update(true) != 'A' || f.writes != 2 || f.reads != 4 || !f.disabled || !f.marked {
			t.Fatal("first drift was not repaired and verified")
		}
		if l.update(true) != 'A' || f.writes != 2 {
			t.Fatal("stable recheck wrote power settings")
		}
		f.disabled = false
		for i := 0; i < 5; i++ {
			if l.update(true) != 'C' || f.marked || l.owned || f.displaying || f.writes != 2 || f.marks != 2 {
				t.Fatalf("continued fighting another tool: %+v", f)
			}
		}
		if unplug {
			if l.update(false) != 'B' {
				t.Fatal("unplug")
			}
		} else if err := l.restore(); err != nil {
			t.Fatal(err)
		}
		if f.writes != 2 || l.update(true) != 'A' || !f.disabled || !f.marked || !f.displaying {
			t.Fatal("conflict did not reset")
		}
		f.disabled = false
		if l.update(true) != 'A' || f.writes != 4 {
			t.Fatal("new session lost repair allowance")
		}
	}
}
