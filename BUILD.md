# MacCast 0.5.6 复现说明

目录中包含 GPLv3 的 MacCast 工程、上游 UxPlay 1.74 实验版快照和构建时应用修改的 src/build_engine.py。键鼠由独立的 Link.exe 和 Mac 菜单栏应用处理。两端交换键鼠消息及可选纯文本。主动开启直连时另传画面和可选系统声音。没有文件传输模块。

Windows 11 x64 上从本目录运行 PowerShell。已使用 Python 3.13、Windows tar、.NET Framework 4.x 的 csc、Go 1.27.4。运行 packages.py 会在当前目录解压 MSYS2 工具与头文件，依据所附仓库索引验证 SHA-256。若镜像移除了旧版本，请取对应 MSYS2 历史包。packages.txt 为构建环境清单，含编译工具。图标成品已提供，重画才需要 Pillow。

Mac 打包另需 rcodesign 0.29.0。将它放到 PATH，或设置 RCODESIGN 环境变量指向可执行文件。正在运行旧接收端时，设 MC_OUTPUT 为另一个空目录以避免覆盖。先签名助手，再将其最终摘要嵌入主程序。

```powershell
$names = Get-Content packages.txt | Select-Object -Skip 1 | ForEach-Object { ($_ -split '  ')[0] }
python packages.py @names
python src/build_engine.py
python src/stage.py
.\build.ps1
Set-Location src
go build -trimpath -ldflags '-s -w' -o ../stage/Link.exe .
go build -trimpath -ldflags '-s -w -X main.port=47913' -o ../qa03/Link.exe .
$env:MC_TEST_LINK='../qa03/Link.exe'
$env:MC_TEST_PORT='47913'
go test -v -count=1 -timeout 30s . ./cmd/lid
go vet . ./cmd/lid
$env:GOOS='darwin'
$env:GOARCH='arm64'
$env:CGO_ENABLED='0'
go vet . ./cmd/lid
go build -trimpath -ldflags '-s -w' -o ../MacCast.app/Contents/Resources/MacCastLid ./cmd/lid
if (!$env:RCODESIGN) { $env:RCODESIGN='rcodesign' }
& $env:RCODESIGN sign --binary-identifier MacCastLid ../MacCast.app/Contents/Resources/MacCastLid
if ($LASTEXITCODE) { throw 'MacCastLid signing failed' }
$digest=(Get-FileHash ../MacCast.app/Contents/Resources/MacCastLid).Hash.ToLowerInvariant()
go build -trimpath -ldflags "-s -w -X main.lidDigest=$digest" -o ../MacCast.app/Contents/MacOS/MacCast .
Set-Location ..
python src/bundle.py
```

生成目录为上一级 outputs。Windows 端可使用 MacCast.exe --pattern 启动离屏彩条验证，渲染信息写入程序目录的 test-run/pattern.txt，数秒后自动结束。smoke.py 仅测试本机接收引擎，需预先建立 run 目录与其下空文件 empty。运行测试前先退出已启动的 MacCast，避免重复监听。Go 测试通过本机环回连接校验首次授权、拒绝陌生设备、重新连接、按键和中文纯文本消息及忘记设备。测试使用临时配置目录。

Mac 辅助程序用 Go 和 purego 调用 AppKit、CoreGraphics，需在 Apple Silicon Mac 上完成实机验收。打包时使用 rcodesign 生成本地 ad-hoc 签名，未使用开发者证书和 Apple 公证。Windows 程序也未商业签名。不要把本地密钥、配对文件或剪贴板内容放入发布包。

0.2 只更新 Windows 接收端。Mac 端仍为 0.1，沿用本机配对。默认请求 1920×1080、30 fps，使用 avdec_h264 解码，关闭按发送端时间戳调度。软件绘制在 src/software.h。首帧绘制成功之前不启用反向控制。需测试压缩视频时用 FFmpeg 生成素材并运行下列命令，退出测试后查看 stage/test-run 内的结果。

```powershell
New-Item -ItemType Directory -Force stage/test-run
ffmpeg -f lavfi -i testsrc2=size=1920x1080:rate=30 -t 6 -c:v libx264 -preset ultrafast -tune zerolatency -g 30 -pix_fmt yuv420p -an -f h264 stage/test-run/test1080.h264
$env:MC_TEST_H264='1'
Start-Process -FilePath "$pwd\stage\MacCast.exe" -ArgumentList '--pattern' -WindowStyle Hidden -Wait
```

0.5 的 macOS 客户端通过 ScreenCaptureKit 捕获所选屏幕和可选系统音频。media.go 对应独立的 TLS 1.3 媒体连接，使用相同端口、双方已配对公钥及控制连接的对端地址。启动由 Mac 菜单控制，退出、撤销信任或断开控制通道都会停止共享。直连优先协商 maccast/5，使用 VideoToolbox 低延迟 H.264 或可选 HEVC，扩展屏目标 120 FPS。Windows 通过 D3D11VA 和视频处理器提交到交换链。保留 maccast/4 H.264、maccast/3 JPEG 和 GDI 回退。T 包包含单调时间戳、帧率上限和模式，接收端以控制通道回传时间戳和绘制过载标记。build.ps1 同时用 MSYS2 GCC 构建 src/native/view.c，依赖同目录下的 FFmpeg 运行库。Windows 接收端通过 Link.exe 的独立二进制管道消费图像与音频，Media.cs 负责绘制和播放。MacCast-M4-0.5.6.zip 在 Mac 解压。

扩展屏使用非公开 CGVirtualDisplay 接口。仅在 Mac 主动选择扩展屏并开始直连后临时创建，断连释放。实现参考接口说明 https://github.com/go-macos/virtualdisplay 。请在真实 Mac 上确认屏幕枚举、授权、鼠标偏移和动态采集速率。

可选联调测试要求 PATH 中包含支持 libx264 和 libx265 的 ffmpeg.exe。使用新的 qa03 目录和临时配对、独立端口和合成测试图。执行本目录的构建后，从根目录运行以下 PowerShell 命令。测试时画面绘制到离屏位图，校验左右两块颜色，声音样本为静音。

~~~powershell
Copy-Item stage/engine -Destination qa03/engine -Recurse
ffmpeg.exe -hide_banner -loglevel error -f lavfi -i 'color=c=red:s=2560x1440:r=120,drawbox=x=1280:y=0:w=1280:h=1440:color=blue:t=fill[base];testsrc2=s=2560x640:r=120[top];[base][top]overlay=0:0' -frames:v 600 -c:v libx264 -preset ultrafast -tune zerolatency -x264-params 'aud=1:keyint=120:bframes=0' -b:v 68M -pix_fmt yuv420p -an -f h264 -y qa03/test.h264
ffmpeg.exe -hide_banner -loglevel error -f lavfi -i 'color=c=red:s=2560x1440:r=120,drawbox=x=1280:y=0:w=1280:h=1440:color=blue:t=fill[base];testsrc2=s=2560x640:r=120[top];[base][top]overlay=0:0' -frames:v 480 -c:v libx265 -preset ultrafast -tune zerolatency -x265-params 'aud=1:keyint=120:bframes=0:pools=6:log-level=error' -b:v 51M -pix_fmt yuv420p -an -f hevc -y qa03/test.hevc
Copy-Item stage/MacCast.exe qa03/MacCast.exe -Force
& C:\Windows\Microsoft.NET\Framework64\v4.0.30319\csc.exe /nologo /platform:x64 /out:qa03\Check.exe qa03\Check.cs
Set-Location src
go build -trimpath -ldflags '-s -w -X main.port=47863' -o ../qa03/Link.exe .
$env:MC_TEST_GUI='1'
$env:MC_TEST_LINK='../qa03/Link.exe'
$env:MC_TEST_PORT='47863'
go test -timeout 38s -count=1 -v .
~~~

## 0.5.6

自动合盖限定在接电、已收到回执的直连扩展屏。助手检查系统与显示断言，合盖时复核 SleepDisabled。检测到合盖边沿后，Mac 最多等到最后有效回执后 12 秒。Windows 在收到扩展屏标记后为两条连接保留 14 秒读超时。助手仍每秒检查供电，8 秒无本机心跳即恢复。拔电、停止和断连不等待过渡期。

ScreenCaptureKit 临时故障仅在原会话内重新枚举原虚拟屏，8 秒内最多重建两次。系统界面手动停止、权限丢失、断开连接都终止投屏。菜单保留最近一次中断原因，直到用户再次开始直连。

TestExtendedDisplayTransition 在真实 Windows Link 进程上模拟控制和媒体同时静默 10.5 秒，验证原连接恢复与主动断开。真机需在两端更新并重新授权助手后，接电投屏，合盖至少 30 秒，持续观察动态画面与鼠标响应。再开盖，检查停止投屏和拔电时是否恢复原睡眠设置。

## 0.5.5

Windows 接收端重构为 Microsoft Fluent 2 浅色设置页与深色投屏底栏，移除渐变设备插画，新增本机地址一键复制、自动刷新、首页断开直连、Fluent Toggle 开关及连续绘制失败时的 D3D11/解码器重建恢复。Mac 菜单栏按功能分为五组并补齐权限标题去重与采集错误日志。合盖助手（`MacCastLid`）新增无副作用 `'S'` 只读探针、会话期 `SleepDisabled` 周期复检、与 LidAwake 等第三方工具的写冲突识别（`'C'`）与恢复防崩溃循环，以及安装脚本 `launchctl enable` 与错误回显；`.app` 打包使用 `rcodesign` 生成完整本地 ad-hoc 包级签名（含 `_CodeSignature/CodeResources` 与回写后的 `MacCastLid` SHA-256）。

## 0.5.4

控制通道在首次确认后等待 Mac 回应再保存信任。配对测试使用独立端口与临时配置。打包时验证主程序和合盖助手的 arm64 Mach-O、临时签名页及嵌入的助手 SHA-256。实机还需检查跨屏 DPI、菜单展开期间的保活、首击与键盘、合盖授权及断连恢复。

## 0.5.3

Mac 在控制连接上声明 cursor_stream 能力。支持该能力时 Windows 直连发送 focus_cursor，Mac 保持采集原生光标，Windows 仅在控制画面内隐藏本地指针。旧版接收端仍发送 focus。qa03 联调覆盖新版 H.264、旧版 HEVC 和 JPEG。实机验收时请在扩展屏和主屏镜像分别测试首次点击、移动到文本框、拖出窗口、切回 Windows 和断开投屏。

## 0.5.2

first_click.go 在扩展屏接管时等待目标光标双采样，在 240 毫秒内无法确认就取消按键序列。使用 CGDisplayMoveCursorToPoint 的显示器局部坐标，仅执行用户主动提交的点击。https://developer.apple.com/documentation/coregraphics/cgdisplaymovecursortopoint(_:_:)

合盖功能为可选的 macOS 本地 LaunchDaemon，设计参考 https://github.com/thuongtin/lid-awake/blob/main/docs/power-model.md 。管理员仅在安装、修复或卸载时由系统确认。服务检查本机用户专用套接字、进程路径和安装时记录的应用 SHA-256。唯一客户端操作是发送心跳。它根据供电状态临时使用 pmset -a disablesleep，并用 IOKit 持有临时显示断言。恢复记录位于 /var/db/local.maccast.lid.active，仅在原本允许睡眠时创建。客户端需在近 3 秒内收到 Windows 绘制线程的媒体回执。助手 5 秒未收到心跳即清理，恢复失败保留记录并由 launchd 重新启动服务。macOS 实机需测试授权、合盖、拔电、网络中断及退出后恢复，模拟测试仅验证状态切换。
