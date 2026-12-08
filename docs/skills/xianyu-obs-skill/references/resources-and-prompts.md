# 只读资源与内置提示

除 130 个工具外，MCP 服务还提供只读资源与内置提示。资源适合「一眼看现状」，提示适合「给出运营剧本」——两者都不代替管理员确认执行破坏性动作。

## 只读资源（7 个）

固定资源 4 个走 `resources/list`，参数化资源模板 3 个走 `resources/templates/list`；读取都用 `resources/read`。URI 前缀统一为 `ydisks://`，内容均为 `application/json`。每次读取写审计（类别 resource）。

| URI | 类型 | 内容 |
| --- | --- | --- |
| `ydisks://health` | 固定 | 服务健康与 MCP 启用状态：status、server、version、enabled、uri。 |
| `ydisks://dashboard` | 固定 | 全局计数概览：账号数、启用账号数、卡券组数、可用卡密库存、关键词数、订单数。 |
| `ydisks://accounts` | 固定 | 当前管理员的账号摘要列表（含 total）。 |
| `ydisks://accounts/{account_id}` | 模板 | 单个归属账号摘要。 |
| `ydisks://automation/issues` | 固定 | 待人工处理的自动化运行异常与死信任务。 |
| `ydisks://orders{?status,account_id,search,page,page_size}` | 模板 | 订单分页，支持状态、账号、关键词过滤与分页。 |
| `ydisks://cards/low-stock{?threshold}` | 模板 | 低库存卡券组；阈值默认 5、上限 1000，只统计非空卡密行数。 |

注意库存口径：`available_card_stock` 只统计 `enabled=1` 且 `type=data` 组中的非空卡密行数，`text` 组（发货话术模板）不消耗库存行；低库存资源同样只扫 `data` 类型。线上若全为 `text` 组，available=0 是正确结果而非故障。

## 内置提示（5 个）

用 `prompts/list` 查看、`prompts/get` 取剧本。提示只产出中文操作步骤、建议工具调用顺序与人工确认提醒，不执行业务动作。

| 提示名 | 参数 | 用途 |
| --- | --- | --- |
| `daily_inspection` | 无 | 每日巡检：账号状态、自动化异常、待发货订单、卡密库存，输出当日待办。 |
| `resolve_needs_review_orders` | `account_id`、`order_id`（均可选） | 梳理需人工核对的自动化异常与订单，逐条给核对步骤与处置建议。 |
| `onboard_account_automation` | `account_id`（必填） | 新账号自动化开通向导：卡密、模板、规则、AI 回复、连通性全流程清单。 |
| `restock_low_stock_cards` | `threshold`（可选，默认 5） | 卡密低库存排查补货：优先级、是否被规则引用、补货动作。 |
| `ai_config_health_check` | 无 | AI 配置体检：密钥可用性、模型连通性、账号级参数、改价方式冲突。 |

每个提示末尾都附带统一的人工确认提醒：破坏性工具须说明影响并在人工明确同意后才传 `confirm=true`；`needs_review` 禁止自动重试，必须先人工核对。

这些提示是 `runbooks/` 里扩展剧本的基础。扩展剧本保留了提示的工具调用顺序与安全红线，并补充了参数细节、判断分支与复核步骤。
