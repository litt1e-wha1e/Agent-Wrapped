# Agent Wrapped

**今天给 AI 写了多少字，它又回了多少？**

Agent Wrapped 自动读取 Codex、Google Antigravity、Claude Code 桌面端和交互式 CLI 的本机历史。聊完一轮，看看输入与回复的字数、最常用的模型和今天点亮的格子。到了年底，把这一年的对话做成一张回顾卡片。

**实时更新 · 本地统计 · 无需账号或 API Key**

Linux x64 · macOS 通用版 · Windows x64 · 简体中文 · 深浅主题 · [MIT](LICENSE) · [更新记录](CHANGELOG.md)

## 下载 · v1.3.0

| 版本 | 直接下载 | 使用方法 |
| --- | --- | --- |
| Linux 安装版 · x64 | [下载 DEB](https://github.com/litt1e-wha1e/Agent-Wrapped/releases/download/v1.3.0/Agent-Wrapped-1.3.0-Linux-x64.deb) | Ubuntu 24.04，使用 apt 安装。 |
| Linux 免安装版 · x64 | [下载 tar.gz](https://github.com/litt1e-wha1e/Agent-Wrapped/releases/download/v1.3.0/Agent-Wrapped-1.3.0-Linux-x64.tar.gz) | 解压后运行 `agent-wrapped`，需要系统 GTK 与 WebKitGTK。 |
| macOS · Apple 芯片和 Intel | [下载通用版（DMG）](https://github.com/litt1e-wha1e/Agent-Wrapped/releases/download/v1.3.0/Agent-Wrapped-1.3.0-macOS-Universal.dmg) | 打开磁盘映像，将应用拖入 Applications。 |
| Windows 安装版 · x64 | [下载安装程序（EXE）](https://github.com/litt1e-wha1e/Agent-Wrapped/releases/download/v1.3.0/Agent-Wrapped-Setup-1.3.0-x64.exe) | 双击安装，之后从开始菜单打开。 |
| Windows 免安装版 · x64 | [下载免安装包（ZIP）](https://github.com/litt1e-wha1e/Agent-Wrapped/releases/download/v1.3.0/Agent-Wrapped-Portable-1.3.0-x64.zip) | 解压到本地文件夹，双击 `AgentWrapped.exe`。 |

[发布说明](https://github.com/litt1e-wha1e/Agent-Wrapped/releases/tag/v1.3.0) · [SHA-256 校验文件](https://github.com/litt1e-wha1e/Agent-Wrapped/releases/download/v1.3.0/SHA256SUMS.txt) · [查看最新版本](https://github.com/litt1e-wha1e/Agent-Wrapped/releases/latest)

![Agent Wrapped 概览，图中为演示数据](docs/overview.png)

## 开始使用

### Linux

在 Ubuntu 24.04 x86-64 上，打开下载文件所在目录的终端，选择一种方式。安装版由 apt 处理依赖，安装后从应用菜单打开。

```bash
sudo apt install ./Agent-Wrapped-1.3.0-Linux-x64.deb
```

免安装版无需向系统目录写入程序。若系统已有 GTK 3、WebKitGTK 4.1 和中文字体，可直接解压运行。

```bash
tar -xzf Agent-Wrapped-1.3.0-Linux-x64.tar.gz
./Agent-Wrapped-1.3.0-Linux-x64/agent-wrapped
```

免安装包与 DEB 使用同一可执行文件，并未打包系统库。其他发行版需要兼容 Ubuntu 24.04 的 glibc 和图形库。Linux 托盘要求桌面环境提供 StatusNotifier 或 AppIndicator 支持。没有可用托盘时，关闭窗口会退出应用。

### macOS

1. 下载上方通用版 DMG，最低部署目标为 macOS 13。无需判断 Mac 的芯片类型。
2. 将 **Agent Wrapped** 拖到 **Applications**，推出磁盘映像，在“应用程序”中打开。升级前按 `⌘Q` 退出旧版。
3. 在设置中检查来源。使用自定义目录时，点选目录并按 `⌘⇧G` 输入实际路径。Finder 启动的应用可能没有终端设置的 `CODEX_HOME` 环境变量。

应用使用系统 WebKit，只有临时签名，未经 Apple Developer ID 签名或公证，系统可能阻止首次打开。请参考 [Apple 安全说明](https://support.apple.com/zh-cn/102445)。可用 `shasum -a 256 ~/Downloads/Agent-Wrapped-1.3.0-macOS-Universal.dmg` 对照校验文件。

### Windows

安装版与免安装版使用相同的本机偏好与缓存，选一个即可。升级前请先从系统托盘退出旧版。安装版默认安装到当前用户，可选择创建桌面快捷方式。

- 需要 64 位 Windows 和 [Microsoft Edge WebView2 运行时](https://developer.microsoft.com/microsoft-edge/webview2/)。
- 程序尚未签名。可在下载目录中用 PowerShell 运行 `Get-FileHash .\Agent-Wrapped-*1.3.0-x64.* -Algorithm SHA256`，对照上方校验文件检查下载内容。
- GitHub 自动生成的 Source code 压缩包仅含源码。需要自行编译时，请参考[构建步骤](#从源码构建)。仓库截图均使用合成数据。

### 首次使用

首次打开会扫描已启用的本地目录。右上角的客户端菜单可以单选任一入口，或比较 **全部桌面端** 和 **全部 CLI**。来源不明的记录只进入全部客户端和对应的未知端。默认看近 7 天，右上角可以选今天、昨天、近 30 天、本月、今年、全部时间或任意起止日。没有历史时会显示数据源设置入口。演示数据只用于开发预览，正式应用不会填充示例。

## 实时更新怎么用

1. 打开 **设置 → 自动刷新**，确认已选择 **实时监听**。这是默认值。1.0 版的 5 分钟设置会自动迁移，其他间隔和手动模式保留。
2. 回到概览，选“今天”。在任一客户端发送一条消息，等客户端把消息写到磁盘。输入和回复可能分两次更新。
3. 想在关闭窗口后继续统计，在 Mac 上打开 **关闭到菜单栏**，在 Windows 或支持托盘的 Linux 桌面上打开 **关闭到托盘**。点击图标查看今天的数字。彻底退出后停止监听，下次启动时补上这段历史。

Linux 使用 inotify，macOS 使用 FSEvents，Windows 使用目录变更通知。连续写入合并处理，通常等最后一次变化约 550 毫秒再处理，持续写入约 2.5 秒就开始处理一批。**这段时间只算合并等待**，客户端延迟落盘、日志大小和解析耗时也会影响显示时间。正常空闲时只检查目录是否仍然有效，不反复扫描历史。窗口隐藏时暂停拉取图表数据。

| 界面状态 | 处理方法 |
| --- | --- |
| 等待目录 | 先在客户端开始一次对话，或在设置中指定数据目录。 |
| 监听受限 / 更新异常 | 应用会重试，其他可读会话仍能更新。按 `⌘R`（Mac）或 `F5`（Windows / Linux）立即检查。 |
| 已暂停 | 清空缓存后会暂停本次运行的自动更新。手动刷新或重启应用恢复。 |
| 看不到某一轮 | 检查日期、客户端筛选和来源覆盖情况。原文件被其他工具改写时，可在设置中选择“重新索引”。 |

也可以选择手动刷新或每 1、5、15、60 分钟检查一次。[了解监听范围和缓存策略](docs/ARCHITECTURE.md)

## 看看你和 AI 怎么一起工作

| 页面 | 可以做什么 |
| --- | --- |
| 概览 | 看会话、轮次、Prompt 数、双方字符、平均长度、输入输出比、用量覆盖、代码占比与时长。点击图例单独查看一条曲线。 |
| 模型分析 | 在模型和客户端间切换，按指标排序。展开行查看会话、Prompt、代码和用量覆盖，支持任一模型的趋势。 |
| 活动日历 | 过去 365 天或指定自然年。切换轮次、输入、回复、Token 或估算活跃，点一天继续看小时和星期分布。 |
| 使用洞察 | 口头禅、高频词、深夜提问、字数纪录、回复相当于几本小说，哪些模型平均等得最久。 |
| 成就徽章 | 9 个里程碑，按启用来源的全部可读历史重新计算。 |
| 我的回顾 | 日报、周报、月报、年报或所选时段。预览 3 种主题，支持隐藏模型名与导出 1080 × 1440 PNG。 |
| 设置 | 更换数据目录、检查覆盖、切换主题、关闭数字动画、选择刷新方式和后台运行方式、清空统计缓存。 |

Mac 用 `⌘1` 到 `⌘7` 切换页面，`⌘R` 刷新，`⌘,` 打开设置。Windows 和 Linux 用 `Ctrl+1` 到 `Ctrl+7` 切换页面，`F5` 刷新。趋势图与热力图支持方向键。

![回顾编辑页，图中为演示数据](docs/preview.png)

[更多界面与交互说明](DESIGN.md) · [产品需求](PRODUCT.md) · [产品简介](docs/BRIEF.md)

## 支持哪些会话

| 客户端 | 自动发现 | 读取范围 |
| --- | --- | --- |
| Codex 桌面端和 CLI | `CODEX_HOME` 或 `~/.codex` 下的 `sessions`、`archived_sessions` | JSONL、Zstandard 压缩记录。优先桌面端已完成的消息事件，缺失时才用旧事件或角色消息。 |
| [Antigravity 桌面端和 agy CLI](docs/ANTIGRAVITY.md) | `~/.gemini/` 下的 `antigravity`、`antigravity-ide`、`antigravity-cli` | `brain` 下的完整交互日志、`conversations` 中的 SQLite 步骤和生成元数据、可识别的简版日志。 |
| [Claude Code 桌面端和 CLI](docs/CLAUDE.md) | `CLAUDE_CONFIG_DIR` 或 `~/.claude`、`~/.config/claude` 下的 `projects` | Claude 桌面应用 Code 标签页的本地会话与交互式 CLI 的主会话 JSONL。排除普通 Chat、Cowork、后台任务、SDK 和子代理。 |

三组来源独立开关。自定义目录可选客户端数据根目录，或直接选 `sessions`、`archived_sessions`、`brain`、`conversations`、`projects`。为 Antigravity 指定目录后，只扫描已选择的位置。清除桌面端和 CLI 两条路径后恢复自动发现。桌面启动器可能看不到终端里的环境变量，此时可在设置里手动指定。不会改动原客户端，不需要手动导出历史。

Codex 按会话头识别来源，跨端继续同一会话时可能沿用最初的入口。Claude Code 按轮次读取入口标记。Antigravity 优先读取数据库来源，再按目录判断。应用按消息标识和可核验的重放特征去重。同一会话跨端使用时，按客户端查看的会话数之和可能高于总览。

无法可靠区分桌面端和 IDE 的 Codex 记录会标为未知端。已识别的非交互任务、子任务、后台任务、工具与内部思考不会进入聊天字数。只在云端保存的会话无法读取。部分早期记录缺少身份标志，仍可能误归类。若 Antigravity 只把新消息写进 SQLite 预写日志（WAL），而可读的对话日志尚未更新，统计可能要等客户端将记录写回主库。Antigravity 只有加密或无法识别的历史时会提示覆盖不足，程序不会读取凭据或尝试解密。缺少可用时间的记录无法可靠归日，会被跳过并计入异常数。

## 统计口径和隐私

- 每轮可以包含多条追加 Prompt。每条消息按 Unicode 字素簇计数，包括空格、标点和换行。粘贴的内容也会计入，无法推算实际按键数。
- 同轮可见进度和最终回复合并计算每轮均值。Markdown 内联和围栏代码单列，未标记代码可能归入普通文字。工具写入磁盘但没有显示在对话中的代码不算可见回复。
- Token 按客户端可归属的记录汇总，可能包含缓存、上下文、工具和推理。缺失保留未知。它与字数没有固定换算关系，也不代表实际账单。
- 时长基于对话时间戳。估算活跃只合并间隔不超过 10 分钟的同日片段，重叠区间取并集。报告称号、成就与趣味换算有确定规则。
- Linux 缓存为 `$XDG_CONFIG_HOME/AgentWrapped/Data/wrapped.sqlite`，默认使用 `~/.config`。macOS 缓存为 `~/Library/Application Support/AgentWrapped/Data/wrapped.sqlite`。Windows 缓存为 `%LOCALAPPDATA%\AgentWrapped\Data\wrapped.sqlite`。其中有时间、哈希 ID、计数、模型名、受控词表命中数与来源偏好。界面偏好保存在相应系统的 WebView 本地存储中。没有聊天正文、工具参数或专用账户。缓存没有额外加密，请保护本机账户。
- CSV 和 JSON 按本地日期、客户端、模型聚合，模型名称会随表格导出。PNG 不含原文、ID 或词云，模型名可隐藏。分享前请核对预览。
- 卸载保留偏好与统计。若想清除缓存，先进入设置清空统计，再退出。重新扫描可从原始记录重建。

[统计口径与导出字段](docs/METRICS.md) · [技术调研与来源](docs/RESEARCH.md) · [系统设计](docs/ARCHITECTURE.md) · [验证方法](docs/VALIDATION.md)

## 从源码构建

使用 Go 1.26 或更新版本、Node.js 22.17+ 和 npm。项目采用 Go + Wails 2、React、TypeScript 和 SQLite，构建无需独立安装 Wails CLI。首次构建需要下载公开依赖。详见[验证说明](docs/VALIDATION.md)。

**在 Ubuntu 24.04 x64 上**安装桌面开发库与自测依赖，再运行打包脚本。

```bash
sudo apt install build-essential pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev desktop-file-utils xvfb xauth dbus-x11 fonts-noto-cjk
bash build/linux.sh --self-test
```

脚本会在 `dist` 中生成 DEB 和 tar.gz 包，比较解压出的程序并在隔离的显示会话中启动自测。

**在 macOS 上**安装 Xcode Command Line Tools 和 Python 3，在项目根目录执行以下命令。

```bash
bash build/macos.sh --self-test
```

输出为 `dist/Agent-Wrapped-1.3.0-macOS-Universal.dmg`。脚本使用 cgo 和系统 SDK 分别构建两种架构，合并应用并生成磁盘映像。自检会临时挂载映像并打开一个只含合成数据的测试窗口。

**在 Windows 上**安装 NSIS 3，在项目根目录打开 PowerShell。

```powershell
.\build\build.ps1 -SelfTest
```

输出为 `dist\AgentWrapped.exe` 和 `dist\Agent-Wrapped-Setup-1.3.0-x64.exe`。如只需免安装版，使用 `-PortableOnly`。NSIS 没有加入 PATH 时可设置 `$env:NSISDIR` 为它的安装目录。构建脚本会运行前后端测试，`-SelfTest` 额外运行基于合成记录的隐藏桌面自检。

只看前端界面时，可以在不加载任何真实历史的情况下运行开发预览。

```powershell
npm.cmd --prefix frontend ci
npm.cmd --prefix frontend run dev -- --port 5173
```

打开 [本地演示](http://127.0.0.1:5173/?demo)。不带 `?demo` 时普通浏览器会显示无数据状态，桌面原生接口只在应用内提供。

## 一起改进

欢迎为 Cursor、Gemini CLI、OpenCode 或其他客户端提交有格式证据和合成测试的适配器。请勿上传自己的聊天记录、数据库或个人路径。

[贡献指南](CONTRIBUTING.md) · [问题报告与隐私](SECURITY.md) · [更新记录](CHANGELOG.md) · [MIT 许可](LICENSE) · [第三方说明](THIRD_PARTY_NOTICES.txt) · [插画来源](docs/ART.md)

本项目独立开发，与各客户端厂商没有隶属关系。数据源调研参考了 [AgentsView](https://github.com/kenn-io/agentsview) 和 [ccusage](https://ccusage.com/guide/codex/)。感谢这些项目对本地会话格式的公开研究。
