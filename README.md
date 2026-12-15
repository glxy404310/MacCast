# MacCast

让连在 Windows 电脑上的显示器成为 Mac 的无线扩展屏，也可以直接镜像 Mac 主屏。两台电脑接入同一局域网后，在 Windows 投屏窗口里就能用鼠标和键盘操作 Mac。

## 下载 0.5.2

| 设备 | 下载 | 启动方式 |
| --- | --- | --- |
| Windows 11 x64 | [Windows 接收端](https://github.com/glxy404310/MacCast/releases/download/v0.5.2/MacCast-Windows-0.5.2-x64.zip) | 完整解压，打开文件夹中的 `MacCast.exe` |
| Apple 芯片 Mac，macOS 13 或更高版本 | [Mac 发送端](https://github.com/glxy404310/MacCast/releases/download/v0.5.2/MacCast-M4-0.5.2.zip) | 在 Mac 上解压，将 `MacCast.app` 拖入「应用程序」并打开 |

[全部版本与校验文件](https://github.com/glxy404310/MacCast/releases) · [详细使用说明](guide.txt) · [从源码构建](BUILD.md)

Windows 版未做发行商签名，Mac 版使用临时签名，未经 Apple 公证。请核对下载来源和发布页的 SHA-256 校验值，保留系统安全保护。

## 第一次投屏

1. 两端连入同一可信局域网。在 Windows 打开 MacCast，点击「配对 Mac」，记下窗口显示的 Windows 地址。
2. 在 Mac 菜单栏点 **MC → 连接 Windows…**，输入该地址。核对两边显示的六位数字，一致后分别确认。
3. 在 Mac 的「系统设置 → 隐私与安全性」中允许 MacCast 录制屏幕。需要键鼠控制时再授予「辅助功能」权限。按系统提示重新打开应用。
4. 在 **MC** 中选「2K 扩展屏」或「主屏镜像」，点击「开始直连投屏」。点击 Windows 中的投屏画面即可控制 Mac。

扩展屏是独立桌面。若只看到壁纸，把 Mac 上的窗口拖到扩展屏，或切换为「主屏镜像」。

| 操作 | 快捷键 |
| --- | --- |
| 切换全屏和窗口 | F11 |
| 显示或隐藏底栏 | Ctrl + Alt + B |
| 进入全屏，再按一次最小化回到 Windows | Ctrl + Alt + M |

## 画面与连接

- **2K 扩展屏**使用 2560 × 1440 虚拟显示器，最高目标为 120 FPS。实际帧率取决于网络、编解码和显示器刷新率。静止画面会减少更新。虚拟显示器使用 macOS 私有接口，系统更新可能影响兼容性。
- **主屏镜像**按比例显示 Mac 主屏。默认使用 H.264，也可尝试 HEVC 节省带宽，或用 JPEG 兼容模式排查解码问题。
- **局域网直连**通过配对后的 TLS 通道传输画面和控制消息，可选系统声音和纯文本剪贴板。仅在可信网络上配对，请勿将直连端口 TCP 47632 暴露到公网。
- **AirPlay** 可作为备用接收方式。开始直连前请先停止 AirPlay 镜像。

## 可选的合盖投屏

接通 Mac 电源并使用「2K 扩展屏」。首次在 **MC → 启用或修复自动合盖…** 中授权安装本机助手。等待出现「合盖 · 已就绪 · 可以合盖」后再合盖。此时助手会临时禁止系统睡眠。请保持通风，投屏时不要把电脑放入包中。

**Windows 窗口的关闭按钮只会隐藏窗口。** 结束时建议先开盖，再右键 Windows 托盘图标选择「断开直连投屏」，或在 Mac 上选择「停止直连投屏」。正常断开、拔电或心跳超时后，助手会尝试恢复原睡眠设置。卸载前请先在 MC 中选择「移除合盖助手…」。异常恢复步骤见[使用说明](guide.txt)。

## 源码与许可

MacCast 和对 [UxPlay](https://github.com/FDH2/UxPlay) 的修改按照 [GPL v3](LICENSE) 发布。`src/` 包含两端程序、合盖助手和构建脚本。`UxPlay-master/` 是上游快照，构建时由 `src/build_engine.py` 应用适配修改。`cache/ucrt64.db` 是构建所用的 MSYS2 软件包索引。

第三方依赖保留各自的许可证。详见 [NOTICE.txt](NOTICE.txt)、[依赖版本与来源](packages.txt) 和下载包中的许可文件。
