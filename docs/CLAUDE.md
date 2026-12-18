# Claude Code 本地记录

Agent Wrapped 读取 Claude 桌面应用 **Code 标签页的本地会话** 和 **交互式 Claude Code CLI**。两个入口共用一棵记录目录。只需启用一次 Claude Code 数据源，统计页面可分别筛选桌面端和 CLI。Claude Chat、Cowork、编辑器扩展、SDK 和纯云端会话不在本适配范围。

## 目录与实时更新

按以下顺序选择目录，前一项有设置时覆盖后一项。

1. 设置里指定的 Claude Code 配置目录，或其中的 `projects` 目录。
2. Agent Wrapped 启动时可见的 `CLAUDE_CONFIG_DIR`。
3. 默认检查 `~/.claude/projects` 和 `~/.config/claude/projects`。Windows 的 `~` 指当前用户主目录。

只读扫描 `projects/<项目>/<会话>.jsonl`，排除 `agent-*.jsonl`、嵌套的 `subagents` 和工具输出目录。不会合并 `history.jsonl` 或桌面侧边栏索引。这两处可能只有提问或会话摘要，混用容易重复统计。删除、过期、未落盘的记录无法恢复。

实时模式与 Codex 共用追加读取机制。首次检测到活跃文件发生变化时解析该文件，后续追加从已校验的边界继续。重写、截短、替换或超过内存上限时重新解析该文件。缓存和追加读取状态只保留统计用的字段、受控词表计数和哈希标识。

## 归属和过滤

| 记录 | 处理 |
| --- | --- |
| `entrypoint: claude-desktop` 或 `claude-desktop-3p` | 桌面端 |
| `entrypoint: cli` | Claude Code CLI |
| 缺少入口 | 尝试用同轮助手记录补齐。仍无法确定时标记为“Claude Code · 未知端”。 |
| 其他明确入口、`remoteSourced`、`isSidechain` 或含 `agentId` | 跳过。`sdk-cli` 可用于非交互执行和远程控制，不能当作用户在终端直接输入。 |
| `type: user` | 一次有效主动发送开始一轮。读取字符串或顶层 `text` 块。纯图片和文档可计一次发送，附件内容不折算字符。 |
| `type: assistant` | 只读取有效用户轮次内的可见文本。工具参数、内部推理、API 错误和合成提示不计回复字符。 |

以 `origin.kind`、`turnOrigin`、`promptSource` 和元消息标记过滤自动触发。另排除压缩摘要、工具返回、系统提醒、本地命令包装和中断提示。旧版本缺少标记时，外观与手工输入完全相同的自动任务无法可靠识别。极少数手动输入若恰好以客户端内部包装标签开头，也可能被略过。

- 同一会话切换入口时，按用户每次发送的入口归属。用户提问采用该轮首个有效的助手 `message.model`，不同回复保留各自的模型。字段缺失时保留未知。
- 使用原始消息 `uuid` 及可用的 `forkedFrom.messageUuid` 去掉分支复制的历史，不按文本内容合并。缺少 UUID 时退回文件与行号并标记有限，无法保证跨文件去重。分支若重新分配标识且没有原记录引用，也无法可靠还原。
- 同一轮内按 `requestId` 与 `message.id` 识别请求。`apiBlockIndex` 可区分同一请求的多个回复块。重复用量快照只取最大有效总量一次，缺少稳定请求标识时退回消息 UUID。
- Token 统计加总 `input_tokens`、`output_tokens`、`cache_creation_input_tokens` 和 `cache_read_input_tokens`。缓存的细分项不会再加一次。用量可能包含工具、上下文和推理消耗。没有可靠用量时不按字符推算，也不代表实际费用。

## 格式依据与验证

- [Claude Code 官方会话说明](https://code.claude.com/docs/en/how-claude-code-works#work-with-sessions)、[配置目录](https://code.claude.com/docs/en/settings)和 [Hooks 的主会话及子代理路径示例](https://code.claude.com/docs/en/hooks#subagentstart)说明默认存储、恢复与分叉行为。[ccusage 目录说明](https://github.com/ccusage/ccusage/blob/main/docs/guide/getting-started.md)列出另一处常见配置目录。
- [Trajectory 的 Claude Desktop 说明](https://github.com/datadog-labs/trajectory/blob/main/docs/CLIENT-INSTRUMENTATION.md#claude-desktop)、[桌面入口记录](https://github.com/anthropics/claude-code/issues/94866)与 [DoubleAgent 的跨平台记录观察](https://seanthegeek.net/doubleagent/research/claude-code.html)提供 `entrypoint`、`apiBlockIndex` 和触发来源字段的实例。
- [定时任务标记](https://github.com/anthropics/claude-code/issues/93559)、[本地命令包装](https://github.com/anthropics/claude-code/issues/84958)与 [分支重复写入](https://github.com/anthropics/claude-code/issues/40363)是兼容性处理的依据。
- [Anthropic 的 Token 口径](https://platform.claude.com/docs/en/build-with-claude/prompt-caching)与 [ccusage 的重复快照案例](https://github.com/ccusage/ccusage/issues/888)说明缓存用量和中间快照的处理。

上述 JSONL 字段可能随版本变化。`go test ./internal/data -run TestClaude` 使用合成记录覆盖目录边界、入口切换、自动化过滤、Unicode、模型、Token、分支去重、缓存和实时追加。测试不依赖真实对话、账号或 API Key。
