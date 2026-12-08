# 订单与履约域 · 工具逐条参考

> 数据来源：`internal/mcp` 注册定义与 `internal/capability/tool_risk.go`。参数与危险等级由源码导出，勿凭记忆改写。

标记说明：`只读` 无副作用；`写入` 含本地可逆写入与平台触达；`账号级` 改登录态、运行实例或账号生命周期；`不可逆` 为删除/清空/整表覆盖。带 `需 confirm=true` 的工具在触达用例前强制校验，缺参即拒绝、零副作用。

### `order_list` · 只读

分页查询订单，支持状态、账号与关键词（订单号/商品/买家）过滤。只读，列表不含收货地址详情。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `page` | integer | 否 | 页码，从 1 开始。 |
| `page_size` | integer | 否 | 每页条数，默认 20，最大 200。 |
| `status` | string | 否 | 按订单状态过滤。 |
| `account_id` | string | 否 | 按账号标识过滤。 |
| `search` | string | 否 | 订单号、商品或买家关键词。 |

### `order_get` · 只读

读取单个订单详情，含规格、金额、状态与收货信息；不返回 Cookie 或会话字段。只读。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `order_id` | string | 是 | 目标订单标识。 |

### `order_refresh_single` · 写入 · 需 confirm=true

向平台刷新单个订单的最新状态与详情（真实平台触达，受风控约束）。必须显式 confirm=true。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `order_id` | string | 是 | 目标订单标识。 |

### `order_refresh` · 写入 · 需 confirm=true

向平台批量刷新订单：传 account_id 刷新该账号，传 status 刷新指定状态订单，都不传则全量。真实平台触达，可能耗时较长。必须显式 confirm=true。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `account_id` | string | 否 | 按账号刷新；与 status 二选一或组合。 |
| `status` | string | 否 | 按订单状态刷新。 |

### `order_refresh_job_create` · 写入

创建后台批量订单刷新任务并立即排队执行；返回任务 ID 供查询。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `account_id` | string | 否 | 限定账号；空表示全部账号。 |
| `status` | string | 否 | 限定订单状态。 |

### `order_refresh_job_get` · 只读

查询后台订单刷新任务的状态与失败原因。只读。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `job_id` | string | 是 | 任务标识。 |

### `order_refresh_job_cancel` · 写入

取消排队或运行中的后台订单刷新任务；不回滚已经写入的订单数据。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `job_id` | string | 是 | 任务标识。 |

### `order_manual_ship` · 写入 · 需 confirm=true

手动发货：status_only 只标记本地已发货（不触发平台动作），full_delivery 执行完整发货链路，严格沿用既有的砍价阶段与人工核对话术。真实平台触达，必须显式 confirm=true。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `order_ids` | array | 是 | 要发货的订单标识数组。 |
| `ship_mode` | string | 是 | 发货模式：status_only=仅本地标记，full_delivery=完整平台发货。（枚举：status_only / full_delivery） |

### `analytics_dashboard` · 只读

返回账号、卡密库存、关键词与订单的全局非敏感计数概览。只读。

**入参**：无

### `analytics_orders` · 只读

返回日期范围内的订单收益汇总，以及按日、按状态的聚合统计。只读。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `start_date` | string | 否 | 起始日期，格式 YYYY-MM-DD（本地时区）。 |
| `end_date` | string | 否 | 结束日期，格式 YYYY-MM-DD（本地时区）。 |

### `analytics_valid_orders` · 只读

分页查询参与经营分析的有效订单明细（已归一化状态与金额）。只读。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `start_date` | string | 否 | 起始日期，格式 YYYY-MM-DD（本地时区）。 |
| `end_date` | string | 否 | 结束日期，格式 YYYY-MM-DD（本地时区）。 |
| `page` | integer | 否 | 页码，从 1 开始。 |
| `page_size` | integer | 否 | 每页条数，默认 20，最大 200。 |

### `issue_list` · 只读

列出需要人工处理的自动化异常运行与死信延期任务（needs_review 队列）。只读。

**入参**：无

### `issue_resolve_run` · 写入 · 需 confirm=true

对一条 needs_review 运行异常执行人工处理决议（由应用层校验决议是否合法）。必须显式 confirm=true。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `run_id` | integer | 是 | 异常运行标识。 |
| `resolution` | string | 是 | 人工处理决议（如 resolve/retry，由后端规则校验）。 |

### `issue_resolve_deferred` · 写入 · 需 confirm=true

处理死信延期任务：retry 重新入队，dismiss 放弃。必须显式 confirm=true。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `task_id` | integer | 是 | 死信任务标识。 |
| `resolution` | string | 是 | retry=重新排队执行，dismiss=放弃该任务。（枚举：retry / dismiss） |
