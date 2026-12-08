# 聊天域 · 工具逐条参考

> 数据来源：`internal/mcp` 注册定义与 `internal/capability/tool_risk.go`。参数与危险等级由源码导出，勿凭记忆改写。

标记说明：`只读` 无副作用；`写入` 含本地可逆写入与平台触达；`账号级` 改登录态、运行实例或账号生命周期；`不可逆` 为删除/清空/整表覆盖。带 `需 confirm=true` 的工具在触达用例前强制校验，缺参即拒绝、零副作用。

### `chat_session_list` · 只读

分页查询本地缓存的聊天会话（键集分页，稳定不重不漏）。下一页请原样回传 next_cursor 中的 last_message_at 与 chat_id。只读。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `account_id` | string | 是 | 闲鱼账号标识。 |
| `cursor_last_message_at` | integer | 否 | 上一页 next_cursor.last_message_at；首页不传。 |
| `cursor_chat_id` | string | 否 | 上一页 next_cursor.chat_id；首页不传。 |
| `limit` | integer | 否 | 每页会话数，默认 20，最大 200。 |

### `chat_session_refresh_contacts` · 写入 · 需 confirm=true

向闲鱼拉取并落库账号的最新联系人页（真实平台触达，账号需在线）。必须显式 confirm=true。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `account_id` | string | 是 | 闲鱼账号标识。 |
| `cursor` | integer | 否 | 平台游标；首页不传或传 0。 |
| `limit` | integer | 否 | 每页联系人数量，默认 50。 |

### `chat_history_refresh` · 写入 · 需 confirm=true

向闲鱼拉取并落库指定会话的最新消息页（真实平台触达，账号需在线）。必须显式 confirm=true。幂等：重复刷新同一页不会产生重复消息。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `account_id` | string | 是 | 闲鱼账号标识。 |
| `chat_id` | string | 是 | 平台聊天会话标识。 |
| `cursor` | integer | 否 | 平台游标；首页不传或传 0。 |
| `limit` | integer | 否 | 每页消息数量，默认 50。 |

### `chat_message_list` · 只读

分页查询本地已落库的聊天消息（按时间正序）。before_id 传当前页最早一条的 message_id 可继续向前翻页。只读。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `account_id` | string | 是 | 闲鱼账号标识。 |
| `chat_id` | string | 是 | 平台聊天会话标识。 |
| `before_id` | integer | 否 | 只看该消息标识之前的更早消息；首页不传。 |
| `limit` | integer | 否 | 每页消息数，默认 50，最大 500。 |

### `chat_send_text` · 写入 · 需 confirm=true

向指定会话发送一条文本消息（真实平台触达）。发送前会校验会话归属与账号在线状态；返回的 status 为 uncertain 时表示平台回执不明，必须先人工核对再决定是否重发。必须显式 confirm=true。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `account_id` | string | 是 | 执行发送的账号标识。 |
| `chat_id` | string | 是 | 目标会话标识。 |
| `text` | string | 是 | 文本内容，最多 2000 字。 |

### `chat_send_image` · 写入 · 需 confirm=true

向指定会话发送一张图片（真实平台触达）：image_url 只接受公网 http/https 地址，image_base64 解码后不得超过 10 MiB，两者必须二选一。必须显式 confirm=true。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `account_id` | string | 是 | 执行发送的账号标识。 |
| `chat_id` | string | 是 | 目标会话标识。 |
| `image_url` | string | 否 | 公网可访问的图片地址；与 image_base64 二选一。 |
| `image_base64` | string | 否 | 标准 base64 图片内容，解码后不超过 10 MiB；与 image_url 二选一。 |

### `chat_mark_read` · 写入

把指定会话标记为已读（本地立即生效，平台已读上报为尽力而为）。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `account_id` | string | 是 | 账号标识。 |
| `chat_id` | string | 是 | 会话标识。 |

### `chat_session_delete` · 不可逆 · 需 confirm=true

删除会话：隐藏会话并物理清空其展示消息（不可逆，残留 Automation 定位数据仍会保留）。必须显式 confirm=true。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `account_id` | string | 是 | 账号标识。 |
| `chat_id` | string | 是 | 要删除的会话标识。 |

### `chat_quick_reply_list` · 只读

列出指定账号的人工快捷回复（按创建时间倒序）。只读。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `account_id` | string | 是 | 账号标识。 |

### `chat_quick_reply_add` · 写入

为指定账号新增一条人工快捷回复；达到账号上限时会被拒绝。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `account_id` | string | 是 | 账号标识。 |
| `content` | string | 是 | 文本模板，最多 2000 字。 |

### `chat_quick_reply_delete` · 不可逆 · 需 confirm=true

删除指定账号下的一条人工快捷回复（不可逆）。必须显式 confirm=true。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `account_id` | string | 是 | 账号标识。 |
| `quick_reply_id` | integer | 是 | 快捷回复标识。 |

### `chat_buyer_note_get` · 只读

读取指定账号下买家的聊天备注；尚未填写时返回空正文。只读。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `account_id` | string | 是 | 账号标识。 |
| `buyer_id` | string | 是 | 买家平台标识。 |

### `chat_buyer_note_set` · 写入

保存指定账号下买家的聊天备注；传空正文会删除已有备注（仅影响备注，不影响会话）。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `account_id` | string | 是 | 账号标识。 |
| `buyer_id` | string | 是 | 买家平台标识。 |
| `content` | string | 否 | 备注正文，最多 2000 字；留空表示删除备注。 |

### `chat_item_list` · 只读

查询当前会话可发送的商品卡片：role=peer 查对方商品，role=self 查自己的商品。只读。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `account_id` | string | 是 | 闲鱼账号标识。 |
| `chat_id` | string | 是 | 平台聊天会话标识。 |
| `role` | string | 是 | 商品归属：peer=对方，self=当前账号。（枚举：peer / self） |
| `query` | string | 否 | 商品搜索词，最多 100 字。 |
| `page` | integer | 否 | 页码，从 1 开始，默认 1。 |
