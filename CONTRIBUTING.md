# 参与开发

先阅读[统计口径](docs/METRICS.md)和[数据层设计](docs/ARCHITECTURE.md)。对格式变更，请先给出客户端版本、结构证据和合成失败用例。公开交流请使用虚构数据。

## 本地开发

- 桌面应用使用 Go 和 Wails 2，界面为 React + TypeScript。Windows 依赖及完整构建命令见 [README](README.md)。
- 先执行 `npm.cmd --prefix frontend ci` 和 `npm.cmd --prefix frontend run build`。Go 的 `embed` 指令需要该构建输出。只测解析器可直接执行 `go test ./internal/data`。
- 修改使用习惯、汇总或导出时，在 `frontend/tests` 添加边界用例。执行 `npm.cmd --prefix frontend test`。
- 提交前运行 `gofmt`、`go test ./...`、`go vet ./...` 及 `.\build\build.ps1 -SkipInstall -SelfTest`。前端使用 Prettier 3 的单引号、无分号、115 列配置。
- `frontend/src/demo.ts` 只提供开发演示。不要将任何实际数据放进测试、README 或截图。

## 增加一个客户端

1. 在 `internal/data` 中实现 `Adapter`。`Discover` 仅查找已知位置。以稳定逻辑 ID 归组，识别活跃、归档与备份镜像，返回扫描概要。无需扫描整块硬盘。
2. `Parse` 接受取消信号。证据不足的消息跳过或标记受限。系统、工具、子代理、推理与自动化不能进入用户正文。数据库以只读模式打开，不创建旁路文件。
3. 使用 `Fact` 描述经过筛选的 prompt、reply 和 usage。每个事实都需要时间、客户端、会话、回合与稳定去重键。缺失的模型用空字符串，缺失用量用 nil，零保留为零。不要记录消息原文、异常行或凭据。
4. 加入 `adapters()`、设置、数据源状态、指纹与前端客户端列表，更新 `cacheFormat`。更改解析口径时，旧缓存需由原始记录重建。
5. 测试归档、同条消息多种投影、追加和截断、压缩、异常字段、未知模型、跨日、重复用量、重试、异常来源和隐私。解释哪些数字仍是估算。

提交的变更沿用项目 MIT 许可。引入依赖后，请更新 `build/notices.mjs` 的前端依赖清单，并重新生成第三方许可。
