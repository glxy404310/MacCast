<p align="center">
  <img src="docs/images/maccast.png" width="84" height="84" alt="">
</p>
<h1 align="center">MacCast</h1>
<p align="center">
  <strong>把 Windows 显示器变成 Mac 的无线第二屏</strong><br>
  局域网镜像与扩展，支持 Windows 键鼠控制
</p>
<p align="center">
  <a href="https://github.com/glxy404310/MacCast/releases/download/v0.5.6/MacCast-Windows-0.5.6-x64.zip"><strong>下载 Windows 接收端</strong></a>
  &nbsp; · &nbsp;
  <a href="https://github.com/glxy404310/MacCast/releases/download/v0.5.6/MacCast-M4-0.5.6.zip"><strong>下载 Mac 发送端</strong></a>
</p>
<p align="center">
  <a href="https://github.com/glxy404310/MacCast/releases/tag/v0.5.6">v0.5.6 与校验值</a> ·
  <a href="guide.txt">使用说明</a> ·
  <a href="BUILD.md">构建指南</a>
</p>

![Windows 上的 MacCast 投屏窗口，底栏提供隐藏底栏、返回设置和全屏按钮](docs/images/stream.png)

<p align="center"><em>Windows 投屏窗口 · 本机 1080p 测试画面</em></p>

## 选择投屏方式

| 投屏模式 | 画面 |
| --- | --- |
| **2K 扩展屏** | 独立桌面，2560 × 1440，目标上限 120 FPS |
| **主屏镜像** | 同步显示内屏，保持原比例，最高 60 FPS |

扩展屏默认开启。**如果只看到壁纸**，把 Mac 上的窗口拖到「MacCast 2K」即可。想直接看到内屏上的窗口，切到「主屏镜像」。

## 第一次连接

### 1. 打开两端应用

- **Windows 11 x64** · 完整解压下载包，运行 `MacCast.exe`。请保留同目录下的 `Link.exe`、`engine` 和 `licenses`。
- **Apple 芯片 Mac，macOS 13 或更高版本** · 在 Mac 上解压，将 `MacCast.app` 拖进「应用程序」并打开。菜单栏会出现 **MC**。

Windows 版未做发行商签名，Mac 版带有完整本地临时签名（含 `_CodeSignature/CodeResources`），未经 Apple 公证。请核对[下载来源和 SHA-256 校验值](https://github.com/glxy404310/MacCast/releases/tag/v0.5.6)，保留系统安全保护。

### 2. 配对 Mac

让两台电脑连入同一可信局域网。在 Windows 接收端点击右侧的 **配对 Mac**。

<p align="center">
  <img src="docs/images/receiver.png" width="680" alt="MacCast 接收端首页，Fluent 2 浅色分组卡片布局">
</p>

在 Mac 上点 **MC → 连接 Windows…**，输入 Windows 窗口中的「本机局域网地址」（可直接点击右侧 **复制**）。下图为本机测试时的示例地址，请以自己窗口里的数字为准。

![等待配对状态，显示本机局域网地址和取消配对按钮](docs/images/pairing.png)

核对两端显示的六位数字，一致后分别确认。在 Mac「系统设置 → 隐私与安全性」中，允许 MacCast 录制屏幕。需要键鼠控制时，再授予「辅助功能」权限。按系统提示重新打开应用。Windows 卡片圆点变绿并显示「控制通道已连接」时，键鼠配对已完成。

![授权完成后的测试界面，绿色状态点显示控制通道已连接](docs/images/connected.png)

### 3. 开始投屏

在 Mac 菜单栏选择「2K 扩展屏」或「主屏镜像」，再点 **MC → 开始直连投屏**。点击 Windows 投屏画面即可接管键鼠，无需先用 Mac 鼠标点击扩展屏。

| 操作 | Windows 快捷键 |
| --- | --- |
| 在全屏和窗口之间切换 | <kbd>F11</kbd> |
| 隐藏或恢复底栏 | <kbd>Ctrl</kbd> + <kbd>Alt</kbd> + <kbd>B</kbd> |
| 进入全屏，再按一次最小化回到 Windows | <kbd>Ctrl</kbd> + <kbd>Alt</kbd> + <kbd>M</kbd> |

**结束投屏**时，可在首页点击「断开直连」、右键 Windows 托盘图标选择「断开直连投屏」，或在 Mac 点「停止直连投屏」。点击 Windows 窗口的 × 只会隐藏窗口，投屏仍会继续。

## 常见问题

<details>
<summary><strong>为什么没有一直显示 120 FPS？</strong></summary>

120 FPS 是 2K 扩展屏的目标上限。桌面静止时更新会减少，可以连续滚动页面观察帧率。实际流畅度还受网络、编解码性能和显示器刷新率影响。虚拟显示器使用 macOS 私有接口，系统更新可能影响兼容性。

默认使用 H.264。带宽有限时可尝试 HEVC。遇到解码黑屏时可切到 JPEG 兼容模式排查。Windows 首页的 1080p / 2K 按钮仅影响 AirPlay。

</details>

<details>
<summary><strong>Mac 合盖后还能继续投屏吗？</strong></summary>

合盖投屏适用于接通电源的「2K 扩展屏」直连。**升级到 0.5.6 后，请先停止投屏，在 Mac 上点一次 MC → 启用或修复自动合盖…**，让助手匹配新版应用。开始直连后，等菜单显示「合盖 · 已就绪 · 可以合盖」再合盖。

合盖时画面可能短暂停顿。检测到合盖且保活已生效时，Mac 最多等到最后一次有效回执后 12 秒。采集临时中断时，MacCast 只尝试恢复原来的虚拟扩展屏。如果 Windows 已退回首页，开盖后请先查看 **MC → 上次直连**，再手动开始投屏。

助手会临时禁止系统睡眠。若菜单提示其他合盖工具冲突，请先退出 LidAwake 等工具。请保持通风，投屏期间不要把电脑放进包里。结束时建议先开盖再断开。正常断开、拔电或心跳超时后，助手会尝试恢复原睡眠设置。

卸载应用前，请先在 MC 中选择「移除合盖助手…」。恢复异常时请参阅[使用说明](guide.txt)。

</details>

<details>
<summary><strong>需要开启 AirPlay 吗？会共享哪些内容？</strong></summary>

局域网直连可独立使用。AirPlay 是备用接收方式，开始直连前请先停止 AirPlay 镜像。

直连通过配对后的 TLS 通道传输投屏画面和控制消息。系统声音和纯文本剪贴板可选，不包含文件传输。请只在可信局域网内配对，避免将 TCP 47632 端口暴露到公网。

</details>

## 源码与许可

[构建指南](BUILD.md) · [两端源码](src/) · [第三方声明](NOTICE.txt) · [依赖版本与来源](packages.txt)

MacCast 和对 [UxPlay](https://github.com/FDH2/UxPlay) 的修改按 [GPL v3](LICENSE) 发布。[构建脚本](src/build_engine.py) 会在编译时将适配补丁应用到 [UxPlay 上游快照](UxPlay-master/)。`cache/ucrt64.db` 是构建所用的 MSYS2 软件包索引。第三方依赖保留各自的许可证，许可文件随下载包提供。
