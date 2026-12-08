# 安全约定与调用红线

本文件是操作这套 MCP 工具的**强制约束**，任何动线、任何工具调用前先过这里的判断。违反红线的操作即使工具返回成功也视为错误操作。

## 危险等级的两个正交维度

源码对每个工具有两套标注，不要混淆：

| 维度 | 来源 | 取值 | 作用 |
| --- | --- | --- | --- |
| 危险等级 Risk | `capability/tool_risk.go` | read / quote / write / account / destructive | 描述动作语义与影响面，供风险评估。 |
| 破坏性标记 Destructive | `ToolDef.Destructive` | true / false | 决定协议层是否强制 `confirm=true`。 |

关键：二者不完全一致。例如 `order_manual_ship`、`item_publish_single`、`chat_send_text` 的 Risk 是 `write`（可补偿），但 Destructive 为 `true`（需 confirm）。判断能否调用看 Risk 评估影响，判断要不要 confirm 看 Destructive 标记。分域参考文件里每个工具都同时标了两项。

五个 Risk 等级的语义：

- `read`：进程内只读，无对外副作用、无额度消耗、重复调用结果一致。
- `quote`：生成对外承诺但不改写业务数据（本期无工具落在此级）。
- `write`：非高危动作，含本地可逆写入（改设置、建卡券组）与平台触达（刷新、同步、发布、发送、连通性测试）。有副作用或消耗额度，但可靠后续操作补偿。
- `account`：改动账号登录态、运行实例、平台资料或账号自身生命周期。
- `destructive`：删除、清空、整表覆盖或中止进行中动作，无法靠后续操作恢复。

## 调用红线（必须遵守）

1. **confirm 门**：凡标记「需 confirm=true」的工具，在确认影响前不得传 `confirm=true`；未传时框架在触达任何应用用例之前即拒绝，零副作用。传 `true` 前必须能清楚说明「会影响哪个账号、哪个订单/商品、是否可逆」。
2. **needs_review 禁止自动重放**：结果不确定时（自动化运行异常、死信延期任务、发货平台状态不明），禁止自动重试或重发，必须先人工核对平台真实状态。步骤全 success 只证明平台接口返回成功，不证明买家收到。
3. **凭证零触碰**：不读写 Cookie、Token、密码、加密 metadata；不尝试读取敏感设置原文（`settings_get_system` 只返回是否已配置的标记）；明文卡密不可经 MCP 读回，`card_get` 对 data 类型只返回库存行数。
4. **删除与覆盖三思**：`*_delete`、`*_clear_records`、`keyword_replace`、`card_update`（传 data_content）、`account_task_run`（task_type=delist 会真实下架且不可自动恢复）——这些动作先确认目标、备份必要数据、获得人工明确同意。
5. **平台状态不确定即停手**：无法从本地数据判断平台是否已发货/已取消/已完成时，明确标注「平台状态不确定」，转人工到平台核对，不猜测、不重发。
6. **归属校验**：几乎所有业务工具都要求 `account_id`（即 cookie_id），传错账号会对错误对象执行动作。调用前用 `account_list` 确认目标账号标识。

## 固定身份与审计

- 所有调用以固定管理员身份执行（`auth_whoami` 返回 role=admin），不区分调用方用户；不要假设自己有更小的权限。
- 每次工具/资源/提示调用都写入 `mcp_call_audit`，参数按键级白名单脱敏并截断；可用 `mcp_audit_list` 分页查询，按 category（tool/resource/prompt）、name、account_id、success 过滤。审计是追溯「谁在何时对哪个账号做了什么」的唯一依据。
- 凭证类设置（密码、密钥）只能写入不能读回；写操作走三态命令与审计。

## 工具结果与错误

- 业务错误归一为 JSON-RPC 的 `isError` 结果，中文错误类别稳定；不要把 isError 当成协议故障。
- 列表工具默认每页 20 条、上限 200 条（`page` / `page_size`）；大批量操作分批进行，避免一次拉取过大数据集。
- 工具返回的是应用层 DTO，已脱敏；不要在日志、通知或对外输出中拼回敏感字段。

## 运营动线通用节奏

任何运营任务都按「先只读摸底 → 再本地可逆写入 → 最后破坏性动作（人工确认后）」推进：

1. 用只读工具（或只读资源）确认现状与目标对象。
2. 用 dry-run / preview 类工具（`rule_preview`、`item_batch_preview`）预检。
3. 需要平台触达的写入，说明影响面并取得人工同意，再传 `confirm=true`。
4. 完成后用只读工具复核，并汇总为结论、异常与待办三段。

具体剧本见 `runbooks/` 目录；所有剧本末尾都带同一条人工确认提醒，不得省略。
