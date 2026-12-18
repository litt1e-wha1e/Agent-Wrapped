# 客户端可行性调研

调研覆盖桌面与 CLI 的本地记录、配套索引、公开协议和解析器。下文说明哪些字段可以用来判定角色、模型和可见正文。

macOS 版沿用相同的用户目录相对路径和文件格式识别。通过合成日志验证平台接入，真实客户端版本的记录可用性以本机数据源检查为准。Mac 从 Finder 启动时可能读不到 shell 设置的环境变量，可在设置中选择目录。

## 发现与取舍

Codex 活跃和归档记录可能包含压缩副本、后台子线程和自动化事件。直接按文件数统计会高估会话数。Antigravity 的 SQLite 步骤库和同 ID 日志可能描述同一场对话，统计前需要去重。

| 证据 | 读取方式 | 选择依据 |
| --- | --- | --- |
| [ccusage 的 Codex 数据源说明](https://ccusage.com/guide/codex/) | CODEX_HOME 或 ~/.codex 的 sessions、archived_sessions，识别 .jsonl 和 .jsonl.zst | 借鉴其优先活跃目录、同版优先明文、处理累计用量的思路。它也能计入子代理用量，本项目统计人机对话，范围更窄。 |
| [AgentsView 的 Codex 解析器](https://github.com/kenn-io/agentsview/blob/v0.52.0/internal/parser/codex.go) | session_meta、turn_context、response_item、event_msg、token_usage_record | 同一轮多种事件是同一事实的不同投影。令牌总量、可见文字和模型上下文须分开取值。 |
| [AgentsView 的可见正文约定](https://www.agentsview.io/docs/conversation-export/) | 对话正文与工具、思考分离 | 与本项目隐私目标一致。无需安装 AgentsView，也无需复制整份对话索引。 |
| [Antigravity 数据库字段](https://github.com/kenn-io/agentsview/blob/v0.52.0/internal/parser/antigravity.go) 与 [brain 日志](https://github.com/kenn-io/agentsview/blob/v0.52.0/internal/parser/antigravity_brain_transcript.go) | 消息按 step_index 排序和去重，生成元数据按步骤关联 | 优先识别含角色、时间、正文、模型的完整日志。用步骤库交叉验证缺漏，禁止把工具结果或 thinking 当正文。 |

## Codex 桌面端和交互式 CLI

[Codex 协议源码](https://github.com/openai/codex/blob/main/codex-rs/protocol/src/protocol.rs)中的 `SessionMeta`、`SessionSource`、`ThreadSource` 分别说明会话头、入口和线程用途。优先排除 exec、MCP、内部任务和子线程，保留交互式 CLI。公开的 [CLI 回放样本](https://github.com/openai/codex/issues/68149)使用 `source=cli` 和 `originator=codex_cli_rs`。[跨平台观察](https://github.com/seanthegeek/doubleagent/blob/main/research/codex-cli.md#L1155-L1162)还记录了 Windows 版 CLI 和桌面端同时使用 `source=vscode` 的情况。此时根据 `codex-tui` 和 `Codex Desktop` 区分。不能从 `cli_version` 判断入口。会话头不一定随跨端恢复变动，因此只承诺会话级归属。

部分版本的 state_5.sqlite 会标记主会话的 source 为 vscode、originator 为 Codex Desktop 或早期 codex_vscode。thread_history_1.sqlite 有 thread_turns 与 thread_items，后者把 userMessage、agentMessage、reasoning、工具等分开。它是用于对照的独立投影，不是日常依赖。应用直接读 rollout，不依赖固定 SQLite 版本号。

- 当前桌面版 event_msg.item_completed.item 的 UserMessage.content 中有 text、图片等项。AgentMessage.content 为 Text 项，phase 可为 commentary 或 final_answer。正文包含可见进度和最终回复。response_item.message、task_complete.last_agent_message 等镜像不可重复计算。
- turn_context.model 随轮变化。token_usage_record 有 usage、turn_id、response_id，部分带 model。相邻 token_count 可能重复报告同一次生成，也可能是累计值。需要按优先级择一，不能直接把全部字段累加。
- 同一线程中可能同时出现 composer、automation_heartbeat_scheduled、自动重试等触发。仅凭路径或用户角色无法识别。派生历史、归档、上下文重播必须去重。
- 历史版本可能没有 item_completed。旧 user_message 和 agent_message 事件或经过过滤的 response_item.message 作为后备，明确标出降级来源。客户端没有可靠标志区分部分早期桌面端与 IDE 记录，以 Codex 未知端保留。

## Claude Code

[本地会话和字段依据](CLAUDE.md)涵盖桌面 Code 标签页、CLI、自动任务、分支与缓存 Token。当前版本使用合成会话验证。

## Google Antigravity

[桌面与 agy 的适配说明](ANTIGRAVITY.md)涵盖独立路径、数据库来源、重写日志和跨端恢复去重。CLI 使用合成记录验证。

检查 `~/.gemini/antigravity`、`~/.gemini/antigravity-ide` 和 `~/.gemini/antigravity-cli`。每个会话可同时存在 `conversations/<id>.db` 以及 `brain/<id>/.system_generated/logs/transcript_full.jsonl`、`transcript.jsonl`。

- 可识别的完整日志中，USER_INPUT 来自 USER_EXPLICIT，content 内含 USER_REQUEST 和附加元数据。只取请求标签内正文。PLANNER_RESPONSE 来自 MODEL，content、thinking、tool_calls 完全分离。很多步骤只有工具调用。GENERIC、CHECKPOINT、SYSTEM_MESSAGE 和 ERROR_MESSAGE 不能当回复。
- 数据库的 steps 表包含 idx、step_type 和 step_payload。Protobuf 结构中 14 和 15 分别为输入与规划回复，外层字段 19 和 20 承载正文结构，时间在 5 → 1，生成元数据 gen_metadata.data 关联模型与用量。仅处理可辨识结构。
- 加密 .pb、未知编码、缺字段、打开中的 WAL、损坏的尾行、丢失一侧记录，都需要单独说明。没有明文来源时保留未支持状态，不尝试破解、不调用账户凭证或远程接口。

## 精度边界

可精确重算的量包括可见消息、可见文本的 Unicode 字素簇、用户发言日期和有明确归属的模型。是否手打或粘贴、屏幕实际阅读时长、键盘输入时长、无时间戳内容的准确日期不可获知。Markdown 代码分类、从提交到首条可见回复的时间、活跃时间和趣味换算需要标注口径。令牌与字符无固定换算关系。
