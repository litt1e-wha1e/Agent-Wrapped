# 验证与复现

Windows 本地环境使用 Go 1.27.5、Node.js 22.17.1、NSIS 3.11 和 WebView2。macOS 构建使用系统 SDK 和 WebKit，在 GitHub 的 Apple 芯片和 Intel 两类 macOS 15 运行器中验证。依赖版本由 go.mod、go.sum 和 frontend/package-lock.json 固定。

## 快速自检

### Linux x64

[Linux 工作流](../.github/workflows/linux.yml)使用 Ubuntu 24.04 和系统 WebKitGTK 4.1。安装 [README 所列依赖](../README.md#从源码构建)后运行 `bash build/linux.sh --self-test`。脚本会检查桌面快捷方式、解压 DEB 和 tar.gz、对比可执行文件，并使用 Xvfb 和独立的 D-Bus 会话启动程序。CI 另用 apt 安装、核对程序与桌面文件，再卸载 DEB。监听测试覆盖 inotify 写入、新建和移动目录、重建及取消。托盘测试使用模拟的 StatusNotifier 宿主。真实 GNOME、KDE、Wayland 的托盘交互仍需单独验证。

### macOS

在项目目录中执行构建和桌面自检。

```bash
bash build/macos.sh --self-test
```

已有 DMG 时，在 Mac 上可直接运行 `bash build/macos/test.sh dist/Agent-Wrapped-1.3.0-macOS-Universal.dmg`。脚本只读挂载映像，检查 Applications 快捷方式，把应用拷贝到临时目录，推出映像，核对两种架构、许可文件、应用图标、Info.plist 与签名，再启动应用。自检确认菜单栏已创建，并用合成数据测试下述交互。Intel 任务直接使用 Apple 芯片任务上传的 DMG，不重新打包。

[macOS 构建工作流](../.github/workflows/macos.yml)在 Apple 芯片运行器额外执行 Go 测试，覆盖文件级通知、临时文件过滤、监控目录重定向、取消订阅，以及关闭窗口与退出的区别。Intel 运行器执行同一套桌面自检。检查结果见对应提交的 GitHub Actions。

macOS 13 为部署目标。CI 未模拟从浏览器下载后 Gatekeeper 的首次打开提示，也未读取个人 Mac 中的真实对话。交互验收还应检查菜单栏点击、Dock 恢复、⌘Q 完全退出、原生文件选择器和保存对话框。

### Windows

在解压后的项目目录执行下列命令。

```powershell
.\build\build.ps1 -SelfTest
```

桌面自检在独立临时目录中建立三组来源的合成记录，Windows 使用隐藏 WebView2 窗口，macOS 使用临时 WebKit 窗口。先核对 2 轮、5 个输入字符、9 个可见回复字符、131 个 Token，再依次向 Codex 和 Antigravity 写入合成记录，等待界面自动从 2 轮增至 3 轮再到 4 轮。接着创建两个 CLI 和 Claude 桌面端记录，再从 Claude CLI 续聊，核对 8 轮、18 个输入字符、29 个回复字符、288 个 Token。检查全部 CLI、全部桌面端及各入口分别统计，确认同一 Claude 会话只计一次。随后检查客户端筛选、七个页面、模型明细、趋势、PNG、隐藏模型名、设置、缓存复用、清空后暂停与再扫描恢复。通过后程序返回 0。开发机器上也可以直接运行已有的独立文件。

```powershell
& .\dist\AgentWrapped.exe --self-test | Out-String
$LASTEXITCODE
```

正常启动会读取真实历史。自检使用独立数据库，Windows 测试不启用托盘。自检模式下单实例锁关闭。

## Windows 与前端验证

测试组数来自 1.3.0 的 Windows 本地运行，按顶层测试计数。既有数据集成和安装器隔离验证沿用之前版本的验收记录。

| 层 | 验证内容 | 本地结果 |
| --- | --- | --- |
| Go 数据、监听与导出 | Unicode 组合字符、代码标记、受控词表、消息优先级、触发类型、模型变更、用量重置、有效零、镜像、短 ID、压缩、归档、缓存、清空、取消、二进制步骤、子任务、加密、PNG / CSV / JSON 格式、目录替换、合并、溢出、半行与独立重试 | 46 组通过 |
| TypeScript | 轮次和提示、可见消息合并、时间交集、缺失与零、跨月和闰日、报告周期、模型和成就边界、CSV 防公式与隐藏标识、跨日可加总列、版本差量、隐藏窗口与竞态恢复、Mac 快捷键 | 21 组通过 |
| 依赖与静态检查 | 严格 TypeScript、Go 竞态检测、Go vet、Go module 校验、前端生产依赖检查 | 通过 |
| 浏览器视图 | 7 个页面，深浅模式，日期和客户端菜单，图表交互，模型展开，5 种热力图，PNG 和表格。分别检查宽屏和最小窗口 | 通过 |
| 本地桌面 | 使用编译后的程序进行 WebView2 自检，安装后再次运行相同自检并比对二进制哈希 | 通过 |
| 既有 Codex 和 Antigravity 桌面历史核验 | 在单独的测试构建中使用临时缓存和隐藏的 Wails 窗口，检查两类桌面来源、完整汇总、模型表、海报与托盘初始化 | 通过 |
| 安装与卸载 | 以 `/S /ISOLATED /D=独立测试目录` 安装并静默卸载，未改系统菜单和用户卸载注册项 | 通过 |

GUI 安装向导、实际开始菜单快捷方式、系统托盘点击和系统保存对话框需要交互桌面人工回归。隔离模式跳过注册表与快捷方式，不能替代这部分检查。Windows 应用未签名，Mac 应用使用临时签名。三个 CLI 和 Claude Code 桌面端的数据兼容性使用合成记录验证。未在个人设备上逐个登录这些客户端或验证云端历史。

## 复现监听和增量解析

```powershell
go test -count=1 -v ./internal/watch
go test -count=1 -bench 'BenchmarkCodexLiveAppend|BenchmarkLiveDuplicate' -benchtime=30x -benchmem ./internal/data
```

Windows 原生测试向三个文件连续写入 37 次，检查合并回调次数，以及目录删除、重建和同路径替换后的通知。一次合成测试观察到约 0.59 秒后触发一次刷新。该时间只覆盖写入到回调，不含实际客户端落盘等待、解析和绘图。

增量基准向 8 MiB 的合成 Codex 会话追加工具输出，比较按文件重读、续读和重复通知。工具输出不应增加聊天字数。结果受机器与文件缓存影响，不能代替整机功耗测试。需要检查并发时，使用支持 cgo 的编译器并运行 `go test -race -count=1 ./...`。本地 Windows 测试使用了 `-ldflags=-linkmode=external`。

## 使用自己的历史核对

如需在桌面应用之外审计数据，在源目录显式指定独立缓存。运行后会读取本机真实记录，只输出计数与耗时。请勿将该目录加入版本库。

```powershell
go run ./cmd/verify -cache ./.local/verify
go run ./cmd/verify -cache ./.local/verify
```

第一次记录文件组、过滤、降级、异常、会话、轮数、可见字数、模型数。第二次检查缓存命中。当前仍在交互的会话可在两次运行间增长。仅由已确认的变更解释差异。

真实数据在本地进行了两类来源核对和汇总复核。公开仓库只放合成输入与开发演示截图，不放私人报告、原始对话、缓存或账户信息。

1. Codex 用可读取的线程项投影对照 JSONL / Zstandard 历史。对角色、轮次 ID、消息 ID 做匹配，使用独立的 Unicode 字素分割计算长度。匹配的可见输入和回复长度均一致。回退历史、没有投影的会话，以及空白回复分别处理，不要求原始日志和当前会话树行数相同。
2. Antigravity 用只读 SQLite 查看步骤类型、索引、时间、正文与生成元数据，和完整日志逐步比对。先剥离请求包装，再排除没有显式用户输入的后台步骤。比较可见文本和已报告的用量。不同消息源不能相加。
3. 最后独立汇总年度字符数，对比界面和按日导出的 CSV、JSON，并确认 PNG 分辨率及隐藏模型名后的图像确实不同。

处理格式变化时，以客户端实际证据为准。测试通过仅代表这些样本和公开测试覆盖的场景。每次更新优先查看设置中的降级、失败和跳过计数。
