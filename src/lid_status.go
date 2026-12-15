package main

func liveEcho(now, stamp int64) bool { return stamp > 0 && stamp <= now && now-stamp < 3000 }
func lidMessage(state byte) string {
	switch state {
	case 'A':
		return "已就绪 · 可以合盖"
	case 'B':
		return "电池供电 · 请接电并开盖"
	case 'P':
		return "原设置已禁止睡眠 · 将保留"
	case 'W':
		return "等待 Windows 画面回执"
	}
	return "未生效 · 请开盖并检查助手授权"
}
