package main

import (
	"testing"
	"time"
)

func TestLidTransitionBudget(t *testing.T) {
	var w lidWindow
	base := time.Now()
	w.observe('A', 1000, 950)
	if !w.observe('L', 2000, 1500) || !w.renewable(12000, 1500) {
		t.Fatal("did not bridge close with an active lease")
	}
	if got := w.deadline(base, base.Add(6*time.Second)); got != base.Add(13500*time.Millisecond) {
		t.Fatalf("wrong deadline: %s", got.Sub(base))
	}
	if w.observe('L', 7000, 6000) || w.renewable(13500, 1500) || !w.renewable(13500, 13400) {
		t.Fatal("continued closure extended the deadline or fresh echo was ignored")
	}
	for _, state := range []byte{'B', 'A', 'C', 'D', 'E', 'I', 'W'} {
		w.observe('A', 15000, 14900)
		w.observe('L', 16000, 15500)
		w.observe(state, 17000, 15500)
		if w.renewable(22000, 15500) {
			t.Fatalf("state %c did not cancel the extra interval", state)
		}
	}
	var idle lidWindow
	if idle.observe('L', 2000, 1500) || idle.renewable(8000, 1500) {
		t.Fatal("unprotected session gained grace")
	}
	idle.observe('A', 2000, 1500)
	if idle.observe('L', 8000, 1500) {
		t.Fatal("stale echo revived lease")
	}
}

func TestLidRequiresFreshMediaFeedback(t *testing.T) {
	for _, x := range []struct {
		now, sent int64
		ok        bool
	}{
		{250, 0, false}, {2000, 1900, true}, {4100, 1100, true}, {2000, 2100, false},
		{7000, 1001, true}, {7000, 1000, false}, {7000, 999, false},
	} {
		if liveEcho(x.now, x.sent) != x.ok {
			t.Fatal(x)
		}
	}
}

func TestRecoverOnlyProtectedStream(t *testing.T) {
	now := time.Now()
	var r streamRecovery
	for _, code := range []int64{0, -3801, -3803, -3817, -9999} {
		if r.retry(now, 'L', true, code) {
			t.Fatalf("restarted after cancellation or unrecognized error %d", code)
		}
	}
	for _, state := range []byte{0, 'B', 'C', 'W', 'I', 'M'} {
		if r.retry(now, state, true, -3821) {
			t.Fatalf("restarted without protection: %c", state)
		}
	}
	if r.retry(now, 'A', false, -3815) || r.active {
		t.Fatal("restarted after feedback loss")
	}
	if !r.retry(now, 'A', true, -3815) || !r.retry(now.Add(time.Second), 'L', true, -3805) ||
		r.retry(now.Add(2*time.Second), 'L', true, -3821) || r.retry(now.Add(9*time.Second), 'L', true, -3821) {
		t.Fatal("recovery attempts not bounded")
	}
	r.active = false // replacement delivered a new frame
	if !r.retry(now.Add(10*time.Second), 'L', true, -3821) {
		t.Fatal("a later lid close could not recover")
	}
}

func TestLidMessage(t *testing.T) {
	for state, want := range map[byte]string{
		'A': "已就绪 · 可以合盖",
		'L': "已合盖 · 正在保活",
		'I': "系统或显示保活失败 · 请保持开盖",
		'B': "电池供电 · 请接电并开盖",
		'P': "外部已禁睡眠 · 请确认未冲突",
		'C': "检测到其他合盖软件冲突 · 请先关闭 LidAwake 等工具",
		'W': "等待 Windows 画面回执",
		'R': "已就绪 · 等待扩展屏连接",
		'b': "助手正常 · 当前电池供电（接电可用）",
		'p': "助手正常 · 检测到其他工具已禁睡眠",
		'M': "助手版本不匹配 · 请点启用或修复",
		'D': "助手未运行 · 请点启用或修复",
		'E': "未生效 · 请开盖并检查助手授权",
		'?': "未生效 · 请开盖并检查助手授权",
	} {
		if got := lidMessage(state); got != want {
			t.Errorf("%c: got %q, want %q", state, got, want)
		}
	}
}
