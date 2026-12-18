# 参与 Agent Wrapped 1.3.0 开发

先阅读[统计口径](docs/METRICS.md)和[数据层设计](docs/ARCHITECTURE.md)。对格式变更，请先给出客户端版本、结构证据和合成失败用例。公开交流请使用虚构数据。

## 本地开发

桌面应用使用 Go 和 Wails 2，界面使用 React 和 TypeScript。请准备 Go 1.26 或更新版本、Node.js 22.17+ 和 npm，在仓库根目录执行当前平台的构建命令。首次运行会下载依赖。

### Linux x64

推荐使用 Ubuntu 24.04，安装 [README 所列开发库](README.md#从源码构建)。`bash build/linux.sh --self-test` 构建 DEB 与 tar.gz 并在虚拟显示器中运行桌面自检。单独运行 Go 测试或静态检查时使用 `go test -tags webkit2_41 ./...` 和 `go vet -tags webkit2_41 ./...`，保持 cgo 启用。

### Windows x64

准备 WebView2 运行时和 NSIS 3，在 PowerShell 中运行构建脚本。

```powershell
.\build\build.ps1 -SelfTest
```

检查 `dist` 中的独立程序和安装包。手动回归时，用 `Ctrl+1` 至 `Ctrl+7` 切换页面，用 `F5` 刷新。在设置中开启「关闭到托盘」，关闭窗口后验证今日摘要、恢复窗口和退出。

### macOS 13 及以上

在 Mac 上安装 Xcode 命令行工具并确认 `python3` 可用。桌面自检需要图形会话，会打开使用合成记录的 WebKit 窗口。

```bash
bash build/macos.sh --self-test
```

脚本分别为 Apple 芯片和 Intel 编译可执行文件，合并为通用应用，再生成 `dist/Agent-Wrapped-1.3.0-macOS-Universal.dmg`。应用采用临时签名（ad hoc），未经过 Apple 公证。

自检从只读挂载的 DMG 复制应用，检查架构和签名后，启动当前机器对应的架构。验证另一种架构时，请在对应的 Mac 上用同一份镜像运行测试脚本。

```bash
bash build/macos/test.sh dist/Agent-Wrapped-1.3.0-macOS-Universal.dmg
```

手动检查 `⌘1` 至 `⌘7` 切页、`⌘R` 刷新和 `⌘,` 打开设置。启用「关闭到菜单栏」后，检查关闭窗口、查看今日摘要、恢复窗口和 `⌘Q` 退出。最低部署版本与实际测试版本请分开记录。

### 分层测试

- 单独测试解析器可直接执行 `go test ./internal/data`。修改实时监听时，执行 `go test -count=1 ./internal/watch`，覆盖目录重建、文件替换和连续写入。
- 手动运行 `go test ./...` 或 `go vet ./...` 前，先执行 `npm --prefix frontend ci` 和 `npm --prefix frontend run build`。Go 的 `embed` 指令需要前端构建输出。Windows PowerShell 中可将 `npm` 换成 `npm.cmd`。
- 修改汇总、导出或快捷键时，在 `frontend/tests` 添加边界用例，并运行 `npm --prefix frontend test`。提交前使用 `gofmt` 格式化改动的 Go 文件。前端使用 Prettier 3 的单引号、无分号、115 列配置。
- `frontend/src/demo.ts` 只提供开发演示。请使用合成数据制作测试、README 和截图。提交前按[隐私说明](SECURITY.md)检查改动。

## 增加一个客户端

1. 在 `internal/data` 中实现 `Adapter`。`Discover` 仅查找已知位置。以稳定逻辑 ID 归组，识别活跃、归档与备份镜像，返回扫描概要。无需扫描整块硬盘。
2. `Parse` 接受取消信号。证据不足的消息跳过或标记受限。系统、工具、子代理、推理与自动化不能进入用户正文。数据库以只读模式打开，不创建旁路文件。
3. 使用 `Fact` 描述经过筛选的 prompt、reply 和 usage。每个事实都需要时间、客户端、会话、回合与稳定去重键。缺失的模型用空字符串，缺失用量用 nil，零保留为零。不要记录消息原文、异常行或凭据。
4. 加入 `adapters()`、设置、数据源状态、指纹与前端客户端列表，更新 `cacheFormat`。在 `internal/watch` 限定监听目录和文件类型，并在 Windows、Linux 和 macOS 上检查更新行为。更改解析口径时，旧缓存需由原始记录重建。
5. 测试归档、同条消息多种投影、追加和截断、压缩、异常字段、未知模型、跨日、重复用量、重试、异常来源和隐私。解释哪些数字仍是估算。

提交的变更沿用项目 MIT 许可。引入依赖后，请更新 `build/notices.mjs` 的前端依赖清单，并重新生成第三方许可。
