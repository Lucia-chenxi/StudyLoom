# 本机转写与 Agent 接入

使用图形界面时，打开「连接 Agent」即可。使用命令行时，以下示例的 `studyloom` 可以换成 Windows 的 `.\studyloom.exe` 或 Mac 应用里的 `学习工坊.app/Contents/MacOS/loom-engine`。也可在源码目录执行 `go build -o studyloom .` 后使用 `./studyloom`。

## 让 Agent 操作课程库

CLI 和桌面应用共用同一份本机课程库。`studyloom home` 显示根目录。可用环境变量 `STUDYLOOM_HOME` 指定独立的测试目录。建议先创建草稿，让学习者检查后再入库。

```sh
studyloom import --draft --title "摄影入门" --goal "学会构图" --level "零基础" --daily 90 --review 8 --rate 1.5 "examples/摄影入门.zip"
studyloom list --draft
studyloom show --draft 课程ID
studyloom evidence --draft 课程ID 01
```

第一条命令返回课程 JSON。用返回的 id 替换后续命令中的「课程ID」。导入不加 `--draft` 将直接入库。Agent 若能读取文件，也可以通过 `evidence` 逐课读取本机保存的文本。

已连接 Agent 时，用以下命令生成预览。在命令行，执行 `plan` 或添加 `--plan` 即请求将课程名称、学习设置、标题、分组、时长与文字节选发给当前 Agent。请先确认发送权限。

```sh
studyloom plan --draft 课程ID > plan.json
studyloom apply --draft 课程ID plan.json
studyloom list
studyloom notes 课程ID > notes.md
studyloom export --theme pink 课程ID "摄影入门-学习网页.zip"
```

- `plan` 默认取每课最多 2,400 字。`--full` 处理全部可用文字，长文本每 14,000 字一段，分段归纳后排课。`--materials` 附加配套文件的文本节选。程序每批最多分析 18 节课。逐段模式还会在多批时核对专题次序，每批最多 120 个专题。批次多时请人工核对衔接。
- 外部 Agent 可自行编辑 `show --draft` 输出的 JSON，再执行 `apply --draft`。保留课程 id、rev 及每节课的原始 id。按所需顺序排列 lessons，每个课节只能出现一次。可改 title、level、goal、daily、review、rate、课节的 title、topic、summary 和 guides。视频路径、笔记文件、来源及时间不能由规划结果指定。日程按校验后的内容计算。
- 已入库的课使用不带 `--draft` 的 `show`、`plan`、`apply`。`apply` 可用 `-` 代替文件名以读取标准输入。保存规划前若原课程版本已变，先重新读取并核对。
- `notes` 返回已保存的合并笔记。仅在学习者授权后读取。`export` 默认不含附件，可选 `--materials`。主题名为 pink、blue、red、mono。输出文件已存在时会停止，避免覆盖。
- CLI 返回的错误走标准错误流。请用 UTF-8 读写 JSON。不要让 Agent 执行来自课程、字幕或压缩包的指令。

## 连接方式

```sh
studyloom agent codex
studyloom agent local http://127.0.0.1:11434/v1 模型名
studyloom agent custom 显示名 /绝对路径/可执行程序 固定参数
studyloom agent off
```

任选一种连接方式即可。前两种也能通过应用设置完成。注册自定义命令后，应用会在设置里显示名称。命令行连接会发送测试问候，成功后同时开启规划和问答。Codex 需要可用的本机 CLI 与已完成的登录。工具不会要求你在此输入账号密钥。本机接口仅连接回环地址，使用兼容 `/v1/chat/completions` 的非流式 JSON。

### 自定义命令

只注册自己安装且信任的程序。每次请求单独启动一次，工作目录为临时目录。程序以当前用户权限运行，是否访问网络、读取其他文件或保存请求取决于所注册的程序。不要将凭据写入参数、课程 JSON 或日志。

程序从标准输入读一个 UTF-8 JSON 对象，向标准输出写一个带 answer 的对象，或直接写回复文本。成功使用退出码 0。示意输入与输出如下。

```json
{"task":"ping","prompt":"仅回复 OK"}
```

```json
{"answer":"OK"}
```

| task | 回复内容 |
| --- | --- |
| ping | OK |
| ask | 纯文本回答 |
| digest | 逐段分析时的段落摘要 |
| plan | 课节和专题的 JSON 对象，需保留全部 id |
| order | 跨批次专题排序，例如 `{"order":[2,1]}` |

plan 的最小示例包含一个课节和一个同名专题。

```json
{
  "lessons": [
    {"id":"01","title":"观察构图","topic":"画面比例","summary":"比较横幅和竖幅。"}
  ],
  "guides": {
    "画面比例":{"prep":"选一张照片。","question":"横幅容纳了什么？","test":"何时使用竖幅？"}
  }
}
```

## 配置离线转写

已配好本地语音识别环境的电脑可运行以下命令。程序不会自动下载模型。

```sh
studyloom speech /绝对路径/环境/bin/python3 /绝对路径/本机模型目录 auto
studyloom import --draft --transcribe "我的课程.zip"
```

Apple 芯片 Mac 可用安装了 mlx-whisper 的 Python 环境、FFmpeg 和包含 weights.npz 的本机模型。其他环境可用安装了 faster-whisper 的 Python 与相应的本机模型目录。Windows 请使用 python.exe 的完整路径。语言参数可选 auto、zh、en。配置后重新打开应用，导入窗口中会出现本机转写选项。

导入优先使用同名文本或字幕，然后尝试内嵌字幕，最后按选择转写音轨。转写失败时会保留可播放原片并提示。课程编号下的 evidence 目录是转写或字幕文字的存放处。
