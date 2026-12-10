# MCP 工具精简勾选清单

> 目标：把默认启用数控制在 80 以下。本清单基于源码导出的 130 个工具，按使用频次与误用代价分档。
>
> **服务端已内建档位开关**（Agent 中心 → 对外 MCP 服务 → 工具开放档位）：默认开启核心档 66 个与发布档 8 个，按需档 25 个与受限档 31 个关闭，切换即时生效。服务端档位是能力上限，客户端工具开关是在上限内进一步收敛；被服务端关闭的工具不会出现在客户端列表里。本清单的四档划分与服务端 `internal/capability/tool_tiers.go` 完全一致，可直接对照使用。

## 一、建议禁用（31 个）— 优先全部关闭

这批以删除、清空、整表覆盖、平台同步、本地 CRUD 为主，23 个需 confirm；查询需求已被同域 `*_list` 工具覆盖。

| 域 | 工具 | 危险等级 |
| --- | --- | --- |
| 自检/管理员 | `admin_user_delete`（需confirm） | destructive |
| 账号 | `account_set_remark` | write |
| 账号 | `account_update_settings` | write |
| 账号 | `account_restart`（需confirm） | account |
| 账号 | `account_refresh_profile`（需confirm） | account |
| 账号 | `account_delete`（需confirm） | account |
| 商品/发布 | `item_create` | write |
| 商品/发布 | `item_update` | write |
| 商品/发布 | `item_delete`（需confirm） | destructive |
| 商品/发布 | `item_set_multi_spec` | write |
| 商品/发布 | `item_set_multi_quantity` | write |
| 商品/发布 | `item_sync_all`（需confirm） | write |
| 商品/发布 | `item_sync_page`（需confirm） | write |
| 商品/发布 | `item_batch_cancel`（需confirm） | write |
| 商品/发布 | `item_batch_retry_failed`（需confirm） | write |
| 商品/发布 | `item_batch_delete`（需confirm） | destructive |
| 卡密 | `card_delete`（需confirm） | destructive |
| 自动化 | `rule_trigger_counts` | read |
| 自动化 | `rule_delete`（需confirm） | destructive |
| 自动化 | `template_delete`（需confirm） | destructive |
| 自动化 | `default_reply_delete`（需confirm） | destructive |
| 自动化 | `default_reply_clear_records`（需confirm） | destructive |
| 自动化 | `keyword_replace`（需confirm） | destructive |
| 自动化 | `keyword_delete`（需confirm） | destructive |
| 自动化 | `keyword_delete_by_index`（需confirm） | destructive |
| 自动化 | `item_reply_delete`（需confirm） | destructive |
| 聊天 | `chat_session_refresh_contacts`（需confirm） | write |
| 聊天 | `chat_session_delete`（需confirm） | destructive |
| 聊天 | `chat_quick_reply_delete`（需confirm） | destructive |
| 聊天 | `chat_buyer_note_set` | write |
| 通知 | `notification_channel_delete`（需confirm） | destructive |

## 二、发布档（8 个）— 默认开启

商品上架与批量发布是日常运营主线，服务端默认开启整档；这 8 个工具从原按需档拆出，不再需要手工勾选。

| 域 | 工具 | 危险等级 |
| --- | --- | --- |
| 商品/发布 | `item_category_recommend` | read |
| 商品/发布 | `item_publish_single`（需confirm） | write |
| 商品/发布 | `item_batch_preview` | read |
| 商品/发布 | `item_batch_create` | write |
| 商品/发布 | `item_batch_start`（需confirm） | write |
| 商品/发布 | `item_batch_list` | read |
| 商品/发布 | `item_batch_get` | read |
| 商品/发布 | `item_batch_result_csv` | read |

## 三、按需开启（25 个）— 用到再开，平时关闭

标 ⭐ 的是日常配置高频项，若需要可优先开启；其余仅在对应场景（通知配置、管理员多用户、账号高级任务）临时开启。发布族工具已移入默认开启的发布档，不在本表。开启时留意总数上限：核心 66 + 发布 8 + 按需开启数需 ≤ 80，即按需最多同时开 6 个。

| 域 | 工具 | 建议 |
| --- | --- | --- |
| 自检/管理员 | `admin_user_list` | 场景开启 |
| 账号 | `account_list_all` | 场景开启 |
| 账号 | `account_set_auto_consign` | 场景开启 |
| 账号 | `account_set_auto_bargain` | 场景开启 |
| 账号 | `account_task_update_settings` | ⭐优先 |
| 账号 | `account_task_run` | 场景开启 |
| 订单/履约 | `order_refresh` | ⭐优先 |
| 订单/履约 | `order_refresh_job_create` | 场景开启 |
| 订单/履约 | `order_refresh_job_cancel` | 场景开启 |
| 订单/履约 | `analytics_orders` | 场景开启 |
| 订单/履约 | `analytics_valid_orders` | 场景开启 |
| 卡密 | `card_test_api` | 场景开启 |
| 自动化 | `rule_list_all` | 场景开启 |
| 自动化 | `template_update` | ⭐优先 |
| 自动化 | `default_reply_set` | ⭐优先 |
| 自动化 | `keyword_add` | ⭐优先 |
| 自动化 | `keyword_update` | ⭐优先 |
| 自动化 | `item_reply_set` | ⭐优先 |
| 聊天 | `chat_quick_reply_add` | 场景开启 |
| 通知 | `notification_channel_create` | 场景开启 |
| 通知 | `notification_channel_update` | 场景开启 |
| 通知 | `notification_uncertain_list_all` | 场景开启 |
| 设置/AI | `settings_update_system` | ⭐优先 |
| 设置/AI | `settings_set_system` | ⭐优先 |
| 设置/AI | `settings_user_set` | 场景开启 |

## 四、默认保留核心档（66 个）— 建议始终开启

覆盖 5 条运营动线的全部必需工具。按域列出，供核对：

**自检/管理员（6）**：`system_ping`、`system_version`、`auth_whoami`、`mcp_audit_list`、`admin_stats`、`admin_background_tasks`

**账号（11）**：`account_list`、`account_get`、`account_set_status`、`account_set_pause`、`account_get_pause`、`account_set_auto_confirm`、`account_get_long_login`、`account_set_long_login`、`account_runtime_status`、`account_task_get_settings`、`account_task_list_runs`

**订单/履约（9）**：`order_list`、`order_get`、`order_refresh_single`、`order_refresh_job_get`、`order_manual_ship`、`analytics_dashboard`、`issue_list`、`issue_resolve_run`、`issue_resolve_deferred`

**商品/发布（2）**：`item_list`、`item_get`

**卡密（5）**：`card_list`、`card_get`、`card_create`、`card_update`、`card_append_data`

**自动化（12）**：`rule_list`、`rule_preview`、`rule_create`、`rule_update`、`template_list`、`template_get`、`template_create`、`default_reply_list`、`default_reply_get`、`keyword_list`、`item_reply_list`、`item_reply_get`

**聊天（9）**：`chat_session_list`、`chat_history_refresh`、`chat_message_list`、`chat_send_text`、`chat_send_image`、`chat_mark_read`、`chat_quick_reply_list`、`chat_buyer_note_get`、`chat_item_list`

**通知（4）**：`notification_channel_list`、`notification_channel_get`、`notification_channel_test`、`notification_uncertain_list`

**设置/AI（8）**：`settings_get_system`、`settings_user_list`、`settings_user_get`、`ai_reply_list`、`ai_reply_get`、`ai_reply_set`、`ai_models_list`、`ai_test_connection`

## 五、达标路径

1. 服务端默认即核心 66 + 发布 8 = 74 个，已低于 80。
2. 受限档 31 个默认关闭，不要为了「万一要用」而整档打开。
3. 若需部分按需工具，每开一个占一个名额，累计不超过 6 个（74 + 6 = 80）。
4. 在客户端重连后用 `tools/list` 核对实际数量；`mcp_audit_list` 可确认工具调用仍正常。

注意：关闭工具不会影响服务端，也不改变破坏性工具的 confirm 强制校验；它只减少模型一次看到的工具数量，降低选错工具的概率与上下文开销。