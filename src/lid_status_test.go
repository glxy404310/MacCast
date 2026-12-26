package main

import "testing"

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

func TestLidMessage(t *testing.T) {
	for state, want := range map[byte]string{
		'A': "已就绪 · 可以合盖",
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
