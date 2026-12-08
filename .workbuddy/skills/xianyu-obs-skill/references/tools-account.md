# 账号域 · 工具逐条参考

> 数据来源：`internal/mcp` 注册定义与 `internal/capability/tool_risk.go`。参数与危险等级由源码导出，勿凭记忆改写。

标记说明：`只读` 无副作用；`写入` 含本地可逆写入与平台触达；`账号级` 改登录态、运行实例或账号生命周期；`不可逆` 为删除/清空/整表覆盖。带 `需 confirm=true` 的工具在触达用例前强制校验，缺参即拒绝、零副作用。

### `account_list_all` · 只读

列出系统中全部账号的非敏感摘要（管理员全局视图，含归属用户与启停状态）。只读，不返回 Cookie、令牌或密码字段。

**入参**：无

### `account_list` · 只读

列出当前管理员归属账号的非敏感详情列表（含开关、暂停、昵称、最近登录信息）。只读，不返回任何凭证明文。

**入参**：无

### `account_get` · 只读

读取单个归属账号的非敏感详情；目标账号不存在或不属于调用者时返回错误。只读。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `account_id` | string | 是 | 目标闲鱼账号标识（cookie_id）。 |

### `account_set_remark` · 写入

更新账号备注（仅本地配置，不触达平台）。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `account_id` | string | 是 | 目标闲鱼账号标识（cookie_id）。 |
| `remark` | string | 是 | 新的账号备注内容。 |

### `account_set_status` · 写入

启用或暂停账号的本地运行开关（停止/恢复该账号的自动化与长连接，不直接联系买家）。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `account_id` | string | 是 | 目标闲鱼账号标识（cookie_id）。 |
| `enabled` | boolean | 是 | true 启用账号，false 停用。 |

### `account_set_pause` · 写入

设置账号暂停时长（分钟）；传 0 立即恢复。暂停期间该账号不执行自动化动作。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `account_id` | string | 是 | 目标闲鱼账号标识（cookie_id）。 |
| `pause_minutes` | integer | 是 | 暂停分钟数；0 表示立即恢复。 |

### `account_get_pause` · 只读

读取账号当前暂停时长与截止时间。只读。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `account_id` | string | 是 | 目标闲鱼账号标识（cookie_id）。 |

### `account_set_auto_confirm` · 写入

更新账号自动确认收货开关（付款自动化链路总开关之一，仅本地配置）。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `account_id` | string | 是 | 目标闲鱼账号标识。 |
| `enabled` | boolean | 是 | 开关目标状态。 |

### `account_set_auto_consign` · 写入

更新账号发货后自动转已发货开关（仅本地配置，不改变砍价阶段免拼顺序）。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `account_id` | string | 是 | 目标闲鱼账号标识。 |
| `enabled` | boolean | 是 | 开关目标状态。 |

### `account_set_auto_bargain` · 写入

更新账号砍价“待刀成”阶段自动免拼开关（仅本地配置；实际免拼仍严格按 WS 阶段触发）。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `account_id` | string | 是 | 目标闲鱼账号标识。 |
| `enabled` | boolean | 是 | 开关目标状态。 |

### `account_update_settings` · 写入

一次性更新账号本地综合设置：备注、自动确认/寄售/免拼开关、暂停分钟数、免拼安抚模板。只传需要修改的字段；不提供任何凭证字段。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `account_id` | string | 是 | 目标闲鱼账号标识（cookie_id）。 |
| `remark` | string | 否 | 新备注；不传表示不修改。 |
| `auto_confirm` | boolean | 否 | 自动确认收货开关。 |
| `auto_consign` | boolean | 否 | 自动转已发货开关。 |
| `auto_bargain` | boolean | 否 | 砍价自动免拼开关。 |
| `pause_minutes` | integer | 否 | 暂停分钟数；0 恢复。 |
| `bargain_soothe_template` | string | 否 | 免拼前安抚模板内容，空串表示不发送。 |

### `account_get_long_login` · 只读

查询账号平台长登录可用与开启状态（平台只读查询，会更新本地会话但不修改业务数据）。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `account_id` | string | 是 | 目标闲鱼账号标识（cookie_id）。 |

### `account_set_long_login` · 账号级 · 需 confirm=true

向平台开启或关闭账号长登录（真实平台触达，会刷新会话）。必须显式 confirm=true。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `account_id` | string | 是 | 目标闲鱼账号标识（cookie_id）。 |
| `enabled` | boolean | 是 | true 开启长登录，false 关闭。 |

### `account_runtime_status` · 只读

返回全部账号运行时状态总览（连接状态、失败计数、令牌阶段等非敏感诊断）。只读。

**入参**：无

### `account_restart` · 账号级 · 需 confirm=true

重启指定账号的运行实例（断开并重新建立长连接，真实平台触达）。必须显式 confirm=true。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `account_id` | string | 是 | 目标闲鱼账号标识（cookie_id）。 |

### `account_refresh_profile` · 账号级 · 需 confirm=true

向平台刷新账号昵称与头像资料（真实平台只读触达）。必须显式 confirm=true。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `account_id` | string | 是 | 目标闲鱼账号标识（cookie_id）。 |

### `account_delete` · 账号级 · 需 confirm=true

删除指定账号的本地记录（不可逆；不删除平台侧账号，会先停止该账号运行实例）。必须显式 confirm=true。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `account_id` | string | 是 | 目标闲鱼账号标识（cookie_id）。 |

### `account_task_get_settings` · 只读

读取账号自动评价与每日擦亮配置。只读。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `account_id` | string | 是 | 目标闲鱼账号标识（cookie_id）。 |

### `account_task_update_settings` · 写入

更新账号自动评价开关/评价内容、每日擦亮开关/执行时间与每日定时下架开关/执行时间/商品白名单（仅本地配置，不触达平台）。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `account_id` | string | 是 | 目标闲鱼账号标识（cookie_id）。 |
| `auto_rate_enabled` | boolean | 否 | 是否启用自动评价。 |
| `rate_content` | string | 否 | 自动评价内容。 |
| `auto_polish_enabled` | boolean | 否 | 是否启用每日擦亮。 |
| `polish_time` | string | 否 | 每日擦亮时间，格式 HH:mm。 |
| `auto_delist_enabled` | boolean | 否 | 是否启用每日定时下架。 |
| `delist_time` | string | 否 | 每日下架时间，格式 HH:mm，默认 09:00。 |
| `delist_item_ids` | array&lt;string&gt; | 否 | 下架商品白名单（平台商品 ID 数组），空数组表示不下架任何商品。 |

### `account_task_list_runs` · 只读

查询账号自动评价/擦亮/下架的最近运行记录。只读。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `account_id` | string | 是 | 目标闲鱼账号标识（cookie_id）。 |
| `limit` | integer | 否 | 返回条数上限，默认 20，最大 200。 |

### `account_task_run` · 账号级 · 需 confirm=true

立即执行一次账号自动评价、擦亮或定时下架任务（真实平台触达，受账号开关与平台风控约束）。task_type 取 rate（评价）、polish（擦亮）或 delist（按下架白名单下架商品，不可逆，需人工重新上架）。必须显式 confirm=true。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `account_id` | string | 是 | 目标闲鱼账号标识（cookie_id）。 |
| `task_type` | string | 是 | 要立即执行的任务类型：rate=自动评价，polish=商品擦亮，delist=按下架白名单下架商品。（枚举：rate / polish / delist） |
