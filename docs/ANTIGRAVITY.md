# Antigravity 桌面端与 CLI

Agent Wrapped 读取本机的 Antigravity App、IDE 和 `agy`。Google 的 [CLI 配置说明](https://antigravity.google/docs/cli/using/) 指出了专用目录。`agy` 和旧版 Gemini CLI 的历史格式不同，本适配器不会把 Gemini CLI 记录计入 Antigravity。

## 发现与归属

| 默认目录 | 没有可用数据库来源标记时的归属 |
| --- | --- |
| `~/.gemini/antigravity/`、`~/.gemini/antigravity-ide/` | Antigravity |
| `~/.gemini/antigravity-cli/` | Antigravity CLI |

`~` 表示当前用户的主目录。Windows 使用当前用户配置文件夹。两个自定义位置都留空时才搜索以上默认目录。填入其中一项或两项后，扫描和监听都限于指定位置。可以选包含 `brain` 或 `conversations` 的根目录，也可以直接选这两个子目录之一。两个选项指向同一根目录时只扫描一次，缺少可靠来源的记录标为未知端。

[跨平台数据库观察与字段记录](https://seanthegeek.net/doubleagent/research/antigravity.html) 显示，桌面与命令行使用相近的本地存储结构。在可读的 `conversations/<id>.db` 中，优先检查 `trajectory_meta`。已识别的交互轨迹类型为 4，`source=1` 指向桌面端，`source=17` 指向 CLI。来源标记缺失或未指定时按目录回退，并标记覆盖受限。跳过其他来源，包括重放、SDK 和子代理。存在父轨迹引用或明确的嵌套深度时跳过整个会话及其文本副本。

只有文本日志或只提供会话级来源的版本无法证明每条消息实际使用哪个界面。移动文件、交叉导入和第三方工具写入可能使记录归属不完整。

## 计数与去重

- 读取 `brain/<id>/.system_generated/logs/` 中的 `transcript_full.jsonl` 和 `transcript.jsonl`。按步骤编号连接相同记录。优先保留完整日志，使用 SQLite 补缺。部分 [CLI 版本会在检查点重写两份日志](https://github.com/jerrywu001/cc-sessions-viewer/blob/main/site-docs/agents/antigravity-cli.md)，因此对 CLI 还会检查另一份日志中未被截断的步骤。文件变化时重新解析受影响的会话，避免只从旧文件末尾读取。
- 只计用户主动输入及模型的可见规划回复。从用户内容中剥离 `USER_REQUEST` 外层和附加元数据。隐式输入会切断前一轮的归属。思考、工具、错误和系统步骤都不当成可见回复。客户端自行注入却标成显式用户输入的文字可能无法区分。
- SQLite 的 `steps.step_type` 为 14 和 15 时，按已知的 Protobuf 字段读取输入及规划回复。步骤元数据位于字段 5，时间和来源分别位于其子字段 1 和 3。已知显式用户来源为 4，模型来源为 2。输入在字段 19，回复在字段 20。只有文本日志达到秒级精度时，允许在同一步骤内关联精度更高的数据库时间。
- 生成记录 `gen_metadata.data` 以步骤索引关联模型与用量。模型优先读取显示名，再读响应模型标识。已明确的文本用量和数据库用量只取一次。缺少输入或输出数时保留未知。有关字段的独立实现可参考 [AgentsView 的步骤与用量解析](https://github.com/kenn-io/agentsview/blob/main/internal/parser/antigravity.go)、[CLI 适配器](https://github.com/kenn-io/agentsview/blob/main/internal/parser/antigravity_cli.go) 和 [ccusage 的格式讨论](https://github.com/ccusage/ccusage/issues/1402)。
- Google 的 [CLI 恢复说明](https://antigravity.google/docs/cli/commands/resume/) 允许将桌面会话复制到终端。相同会话 ID 按步骤和事件类别去重。不同 ID 的跨端副本仅在提问与第一条可见回复的步骤号、时间及正文都一致时尝试匹配，再逐项核对并优先保留桌面副本。后续仅在终端发生的轮次保留为 CLI。单独一句“继续”不会触发跨 ID 合并。内容被改写、时间变化或首条回复丢失时，无法可靠消除所有副本。

去重时，来自副本的补充回复、模型名和用量随保留的提问归入同一端、同一会话和同一轮。删除原始文件后，可以从仍在的副本恢复相应归属。滚动日志缺少角色时不会覆盖完整日志中的有效步骤。若重合步骤时间冲突，本次跳过这份滚动日志，并标记覆盖受限。

## 边界与验证

打开 SQLite 时启用只读与不可变选项，未写回主库的 WAL 数据可能延迟显示。可用的日志可以先行反映部分步骤。目前不拼接分块日志，不读命令历史、工作区索引或附件，不解析隐式任务目录，也不解密旧版 `.pb`。若只剩加密会话，统计会显示相应覆盖限制。

本地缓存为跨端去重保留组合哈希，界面与导出不包含这些内部匹配键。测试全部使用合成记录，不需要账号、凭据或正在运行的客户端。可在仓库根目录运行以下命令，验证来源、重写、补缺、去重、续聊与缓存恢复。

```sh
go test -count=1 ./internal/data -run 'TestAnti|TestLiveAnti|TestLivePartial'
```
