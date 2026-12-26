package main

import (
	"sync/atomic"
	"time"
)

func liveEcho(now, stamp int64) bool { return stamp > 0 && stamp <= now && now-stamp < 6000 }

// All stamps use the same monotonic origin as the T packets. Only a real
// open -> closed edge of an already protected session may bridge a short gap.
const lidTransition = 12 * time.Second

type lidWindow struct {
	previous byte // written only by lidWatch
	until    atomic.Int64
}

func (w *lidWindow) observe(state byte, now, echo int64) bool {
	prev := w.previous
	w.previous = state
	if state != 'L' {
		w.until.Store(0)
	} else if prev == 'A' && liveEcho(now, echo) {
		w.until.Store(echo + lidTransition.Milliseconds())
		return true
	}
	return false
}

func (w *lidWindow) renewable(now, echo int64) bool {
	return liveEcho(now, echo) || now < w.until.Load()
}

func (w *lidWindow) deadline(began, normal time.Time) time.Time {
	if end := w.until.Load(); end != 0 {
		if t := began.Add(time.Duration(end) * time.Millisecond); t.After(normal) {
			return t
		}
	}
	return normal
}

// Retry a stopped ScreenCaptureKit stream inside the existing user-approved
// session. Unknown errors, permission failures and SCStreamErrorUserStopped
// (-3817) must never start a new stream.
type streamRecovery struct {
	until    time.Time
	attempts int
	active   bool
}

func protectedLid(state byte) bool { return state == 'A' || state == 'L' || state == 'P' }

func (r *streamRecovery) retry(now time.Time, state byte, live bool, code int64) bool {
	if !live || !protectedLid(state) {
		return false
	}
	switch code {
	case -3802: // a replacement can fail to start until displays have settled
		if !r.active {
			return false
		}
	case -3804, -3805, -3811, -3814, -3815, -3821: // connection, internal, display/source, system stop
	default:
		return false
	}
	if !now.Before(r.until) {
		if r.active {
			return false
		}
		r.attempts = 0
		r.until = now.Add(8 * time.Second)
	}
	if r.attempts >= 2 {
		return false
	}
	r.attempts++
	r.active = true
	return true
}

func lidMessage(state byte) string {
	switch state {
	case 'A':
		return "已就绪 · 可以合盖"
	case 'L':
		return "已合盖 · 正在保活"
	case 'I':
		return "系统或显示保活失败 · 请保持开盖"
	case 'B':
		return "电池供电 · 请接电并开盖"
	case 'P':
		return "外部已禁睡眠 · 请确认未冲突"
	case 'C':
		return "检测到其他合盖软件冲突 · 请先关闭 LidAwake 等工具"
	case 'W':
		return "等待 Windows 画面回执"
	case 'R':
		return "已就绪 · 等待扩展屏连接"
	case 'b':
		return "助手正常 · 当前电池供电（接电可用）"
	case 'p':
		return "助手正常 · 检测到其他工具已禁睡眠"
	case 'M':
		return "助手版本不匹配 · 请点启用或修复"
	case 'D':
		return "助手未运行 · 请点启用或修复"
	}
	return "未生效 · 请开盖并检查助手授权"
}
