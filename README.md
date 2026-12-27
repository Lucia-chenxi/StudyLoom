# 学习工坊 · StudyLoom

把一组课程视频整理成每天能学完的清单。电脑端可以一边看课、一边提问和记笔记，手机端保留视频与笔记。只想试一下时，打开课程库里的「试学示例课」。

[下载 Mac 版（Apple 芯片）](https://github.com/Lucia-chenxi/StudyLoom/raw/abe21837266df21dbd0cafe9aa685e66dfe2d24a/v1.0.0/StudyLoom-v1.0.0-macOS-arm64.zip) · [下载 Windows x64 版](https://github.com/Lucia-chenxi/StudyLoom/raw/abe21837266df21dbd0cafe9aa685e66dfe2d24a/v1.0.0/StudyLoom-v1.0.0-windows-x64.zip) · [试学摄影示例](https://github.com/Lucia-chenxi/StudyLoom/raw/abe21837266df21dbd0cafe9aa685e66dfe2d24a/v1.0.0/StudyLoom-Photography.zip) · [版本说明与校验值](https://github.com/Lucia-chenxi/StudyLoom/releases/tag/v1.0.0)

免安装试学请完整解压摄影示例，打开 `index.html`。Mac 版已在 Apple 芯片电脑上实测。Windows 版已交叉编译，手机端已在浏览器中模拟测试，两者尚未在真机上验证。

![浅粉色桌面学习页](docs/desktop.png)

## 开始使用

| 设备 | 打开方式 |
| --- | --- |
| Mac，Apple 芯片 | 在 macOS 13 或更高版本解压，打开「学习工坊.app」。当前包使用本机临时签名，未做 Apple 公证。 |
| Windows x64 | 解压后双击 studyloom.exe，保留启动窗口。程序会打开本机默认浏览器，关闭启动窗口后服务停止。 |
| 手机 | 电脑打开某门课，点击「手机学习」，开启连接。同一私人 Wi-Fi 下，用手机相机扫码并输入电脑显示的连接码。 |
| 离线网页 | 在电脑的课程页点击「导出网页」。完整解压 ZIP，保留子目录，在浏览器打开 index.html。 |

1. 将 ZIP、文件夹或多段视频拖到课程库。也可以点「导入课程」。课程资料会复制到本机。长课导入时请保持应用运行，并预留解压和转码空间。
2. 在确认页检查标题、专题、顺序和文字来源。填写学习目标与基础，选择每日时长、预习自测时间和倍速。用上下箭头调整顺序，展开「查看每日日程」。可以保存草稿，确认入库后再开始学习。
3. 点课程卡片进入清单，按专题或日程观看。看过本遍至少 95% 的不同片段并播至结尾，自动计一遍。拖到结尾不会直接计次。暂停后可从上次位置接着看。
4. 在侧栏直接打字，点「存入课程笔记」或按 ⌘S / Ctrl+S 写入本节课的 Markdown 文件。课程页「笔记」可以查看、打开目录或合并导出。只写未存的内容是草稿。
5. 左上角四个圆点可切换浅粉、克莱因蓝与亮黄、安可拉红和黑白极简。电脑可拖动分隔线，双击恢复默认。空格播放或暂停，左右键前后跳 5 秒，F 切换全屏。

默认按每天 90 分钟、1.5 倍速排课，其中 8 分钟留给预习和自测。较短的课节保持完整，单节超过每日预算时显示原片起止时间。播放时临时调整倍速不会改写计划。想重排日程，点击「调整计划」。

## 连接你的 Agent

点击电脑右上角「连接 Agent」，选择已登录的 Codex、本机模型或已注册的命令。按需勾选「生成课程计划」「学习时提问」。测试成功后才显示相应功能。没有 Agent 时仍可导入、安排日程、观看和记笔记。

- 规划会先说明发送范围。快速规划从每课可用文字中分散选取最多 2,400 字，逐段分析将全部可用字幕或转写分段交给 Agent。勾选配套资料时再附最多 4,000 字的资料节选。在线服务可能产生费用。修改或确认后才应用结果。
- 问答使用你的问题和同一连接下最近 6 轮对话。不会自动发送视频、笔记或当前课节的文字。可复制需要解释的一小段到提问框。选中回答中的文字，点浮层「直接存入笔记」，会追加选中部分、提问时间和来源。
- 仅显示笔记、仅显示问答、同时显示、收起侧栏四种布局在电脑上切换。手机和独立网页不提供 Agent 问答。

![蓝黄主题的选文存笔记](docs/selection.png)

## 导入与分析的边界

标准 H.264 / AAC MP4 和同名 SRT、VTT 或 TXT 可直接使用。数字文件名优先采用文字开头作为暂定标题。工具按内容哈希过滤字节完全相同的视频。不同剪辑可能需要手动核对。

支持未加密 ZIP，单次最多 5,000 个受支持文件，解压数据上限 100 GiB。不会运行包内脚本。资料可以包括 PDF、PPTX、DOCX、图片与文本。内嵌文字字幕读取和部分格式转码需要本机 FFmpeg 与 ffprobe。提取 PDF 文本需要 pdftotext。扫描图片、无字幕静音画面不会自动转成课程文字。

需要语音识别时，按 [本机转写与 Agent 接入](docs/AGENT.md) 配置本机模型。媒体、模型及账号都由使用者提供。没有字幕或转写的课会标为「文件名」，请核对。即使选择逐段分析，识别和归纳也可能有误。

## 本地数据与分享

- 默认只监听本机。Mac 课程库在 `~/Library/Application Support/StudyLoom/courses`，Windows 在 `%AppData%\StudyLoom\courses`。每门课的目录包含 course.json、media、materials、evidence、notes、chat 和 state.json。备份时复制完整课程目录。笔记与对话为本地明文。
- 手机连接仅共享当前课的课程信息、视频、进度和笔记，支持一台设备，最长 2 小时。使用未加密的局域网 HTTP，请只在可信网络使用，保持电脑在线。点「手机已开启」可以提前关闭。两端同时编辑同一条笔记时，先核对冲突再保存。
- 独立网页包含当前课程信息、学习目标、规划、视频及可选资料。不会打包既有笔记、进度、问答、转写目录或 Agent 配置。新笔记和进度保存在打开网页的浏览器，清理浏览器数据或移动网页可能造成记录丢失，请定期导出 Markdown。
- 对外分享前确认分发权限并检查标题、学习目标和附件。分享工具本身时，仅分发程序或源码。切勿把真实课程库或个人配置放进公开仓库。

<img src="docs/phone.png" alt="手机端视频与笔记" width="300">

## 从源码运行

使用 Go 1.24 或更高版本。Mac 应用还需要 Xcode Command Line Tools。

```sh
go mod download
go test ./...
go run .
```

在 Apple 芯片 Mac 上构建桌面应用，请使用新的空输出目录。

```sh
bash mac/build.sh ./dist/mac
```

在 macOS 或 Linux 上构建 Windows x64 版。

```sh
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o dist/studyloom.exe .
```

在 Windows 上直接构建可运行 `go build -trimpath -o studyloom.exe .`。应用内置摄影示例，位于 [examples/摄影入门.zip](examples/摄影入门.zip)。第三方组件授权见 [THIRD_PARTY_NOTICES.txt](THIRD_PARTY_NOTICES.txt)。
