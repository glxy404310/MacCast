package main

func liveEcho(now, stamp int64) bool { return stamp > 0 && stamp <= now && now-stamp < 6000 }
func lidMessage(state byte) string {
	switch state {
	case 'A':
		return "已就绪 · 可以合盖"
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
