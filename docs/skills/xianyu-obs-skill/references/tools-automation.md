# 自动化配置域 · 工具逐条参考

> 数据来源：`internal/mcp` 注册定义与 `internal/capability/tool_risk.go`。参数与危险等级由源码导出，勿凭记忆改写。

标记说明：`只读` 无副作用；`写入` 含本地可逆写入与平台触达；`账号级` 改登录态、运行实例或账号生命周期；`不可逆` 为删除/清空/整表覆盖。带 `需 confirm=true` 的工具在触达用例前强制校验，缺参即拒绝、零副作用。

### `rule_list` · 只读

分页查询自动化规则，并返回按触发类型统计的数量。可按账号、触发类型、启用状态与关键词过滤。只读，不返回卡密明文与任何凭证。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `account_id` | string | 否 | 可选账号标识过滤条件。 |
| `trigger_type` | string | 否 | 可选触发类型过滤条件。（枚举：order_created / order_paid / buyer_reviewed / review_missing_timeout） |
| `enabled` | boolean | 否 | 可选启用状态过滤条件。 |
| `search` | string | 否 | 可选搜索词，匹配规则名称或商品。 |
| `page` | integer | 否 | 页码，从 1 开始，默认 1。 |
| `page_size` | integer | 否 | 每页条数，默认 20，最大 200。 |

### `rule_list_all` · 只读

返回当前管理员全部自动化规则（不分页）。规则数量较多时请改用 rule_list。只读。

**入参**：无

### `rule_trigger_counts` · 只读

按触发类型统计自动化规则数量，支持的过滤条件与 rule_list 一致（不含分页）。只读。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `account_id` | string | 否 | 可选账号标识过滤条件。 |
| `trigger_type` | string | 否 | 可选触发类型过滤条件。（枚举：order_created / order_paid / buyer_reviewed / review_missing_timeout） |
| `enabled` | boolean | 否 | 可选启用状态过滤条件。 |
| `search` | string | 否 | 可选搜索词，匹配规则名称或商品。 |

### `rule_preview` · 只读

规范化 dry-run 预览：按 rule_list 相同的业务校验规则校验规则草稿并返回规范化结果，不产生任何写入。传 rule_id 时按更新语义校验（可保留规则已引用的停用模板）。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `rule_id` | integer | 否 | 可选；传该参数表示按更新语义校验既有规则。 |
| `account_id` | string | 是 | 规则所属账号标识。 |
| `trigger_type` | string | 是 | 触发类型：order_created=拍下未付款，order_paid=付款后，buyer_reviewed=评价后，review_missing_timeout=超时未评价。（枚举：order_created / order_paid / buyer_reviewed / review_missing_timeout） |
| `actions` | array | 是 | 动作对象数组，每项含 action_type、action_id（更新既有动作时传）、card_id、delivery_count、message_template、delay_seconds、config_json、enabled、sort_order、delivery_template_id、template_bindings、custom_variables。 |
| `item_id` | string | 否 | 可选商品标识；省略表示账号级规则。 |
| `name` | string | 否 | 可选规则名称；省略时按触发类型生成。 |
| `enabled` | boolean | 否 | 是否启用规则，默认 false。 |
| `priority` | integer | 否 | 匹配优先级，数值越小越优先；非正数按服务端默认值处理。 |
| `config_json` | string | 否 | 可选规则扩展配置 JSON 文本。 |

### `rule_create` · 写入

创建自动化规则：先经服务端规范化校验，通过后写入并返回 rule_id。触发类型与动作组合约束由服务端校验，失败时返回可直接修正的中文原因。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `account_id` | string | 是 | 规则所属账号标识。 |
| `trigger_type` | string | 是 | 触发类型：order_created=拍下未付款，order_paid=付款后，buyer_reviewed=评价后，review_missing_timeout=超时未评价。（枚举：order_created / order_paid / buyer_reviewed / review_missing_timeout） |
| `actions` | array | 是 | 动作对象数组，每项含 action_type、action_id（更新既有动作时传）、card_id、delivery_count、message_template、delay_seconds、config_json、enabled、sort_order、delivery_template_id、template_bindings、custom_variables。 |
| `item_id` | string | 否 | 可选商品标识；省略表示账号级规则。 |
| `name` | string | 否 | 可选规则名称；省略时按触发类型生成。 |
| `enabled` | boolean | 否 | 是否启用规则，默认 false。 |
| `priority` | integer | 否 | 匹配优先级，数值越小越优先；非正数按服务端默认值处理。 |
| `config_json` | string | 否 | 可选规则扩展配置 JSON 文本。 |

### `rule_update` · 写入

更新既有自动化规则：先按更新语义规范化校验（保留已引用的停用模板），再整体覆盖写入。未提交的动作会被移除，请提交完整动作列表。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `rule_id` | integer | 是 | 要更新的规则标识。 |
| `account_id` | string | 是 | 规则所属账号标识。 |
| `trigger_type` | string | 是 | 触发类型：order_created=拍下未付款，order_paid=付款后，buyer_reviewed=评价后，review_missing_timeout=超时未评价。（枚举：order_created / order_paid / buyer_reviewed / review_missing_timeout） |
| `actions` | array | 是 | 动作对象数组，每项含 action_type、action_id（更新既有动作时传）、card_id、delivery_count、message_template、delay_seconds、config_json、enabled、sort_order、delivery_template_id、template_bindings、custom_variables。 |
| `item_id` | string | 否 | 可选商品标识；省略表示账号级规则。 |
| `name` | string | 否 | 可选规则名称；省略时按触发类型生成。 |
| `enabled` | boolean | 否 | 是否启用规则，默认 false。 |
| `priority` | integer | 否 | 匹配优先级，数值越小越优先；非正数按服务端默认值处理。 |
| `config_json` | string | 否 | 可选规则扩展配置 JSON 文本。 |

### `rule_delete` · 不可逆 · 需 confirm=true

删除自动化规则（不可逆）。规则仍有待处理运行时会被拒绝，需要先在 Web 端处理运行记录。必须显式 confirm=true。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `rule_id` | integer | 是 | 要删除的规则标识。 |

### `template_list` · 只读

列出发货模板及其有序消息、变量键。只读，不返回卡密明文。

**入参**：无

### `template_get` · 只读

读取单个发货模板详情：有序消息、卡密变量键与自定义变量键。只读。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `template_id` | integer | 是 | 发货模板标识。 |

### `template_create` · 写入

创建发货模板：提交名称与有序消息数组，返回 template_id。消息中的 {变量名} 会被登记为卡密变量键，供自动化规则绑定卡密组。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `name` | string | 是 | 模板名称。 |
| `enabled` | boolean | 否 | 是否允许新规则引用该模板，默认 false。 |
| `messages` | array | 是 | 按发送顺序排列的消息正文数组，每条消息独立发送；支持 {变量名} 卡密变量。 |

### `template_update` · 写入

整体更新发货模板：消息数组会替换全部现有消息。被自动化规则引用且变量键发生不兼容变化时会被拒绝。提交前建议先用 template_get 读取现内容。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `template_id` | integer | 是 | 要更新的模板标识。 |
| `name` | string | 是 | 模板名称。 |
| `enabled` | boolean | 否 | 是否允许新规则引用该模板，默认 false。 |
| `messages` | array | 是 | 按发送顺序排列的消息正文数组，每条消息独立发送；支持 {变量名} 卡密变量。 |

### `template_delete` · 不可逆 · 需 confirm=true

删除发货模板（不可逆）。仍被自动化规则引用时会被拒绝，需要先删除或调整相关规则。必须显式 confirm=true。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `template_id` | integer | 是 | 要删除的模板标识。 |

### `default_reply_list` · 只读

列出全部账号的默认回复配置（启用状态、文字、图片地址与单次发送开关）。只读。

**入参**：无

### `default_reply_get` · 只读

读取指定账号的默认回复配置。只读；账号尚未配置时返回未找到。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `account_id` | string | 是 | 目标账号标识。 |

### `default_reply_set` · 写入

保存或覆盖指定账号的默认回复配置。文字与图片可同时配置；reply_once 为 true 时同一聊天只回复一次。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `account_id` | string | 是 | 目标账号标识。 |
| `enabled` | boolean | 是 | 是否启用默认回复。 |
| `reply_content` | string | 否 | 默认回复文字内容。 |
| `reply_image_url` | string | 否 | 默认回复图片公网地址。 |
| `reply_once` | boolean | 否 | 同一聊天是否只发送一次，默认 false。 |

### `default_reply_delete` · 不可逆 · 需 confirm=true

删除指定账号的默认回复配置（不可逆）。必须显式 confirm=true。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `account_id` | string | 是 | 目标账号标识。 |

### `default_reply_clear_records` · 不可逆 · 需 confirm=true

清空指定账号的默认回复投递记录，使已回复过的聊天可以重新触发默认回复（不影响配置本身，不可逆）。必须显式 confirm=true。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `account_id` | string | 是 | 目标账号标识。 |

### `keyword_list` · 只读

列出指定账号的全部关键词回复规则（含商品级规则）。只读。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `account_id` | string | 是 | 账号标识。 |

### `keyword_add` · 写入

新增一条关键词回复规则，命中关键词时自动回复。账号级与商品级规则可共存。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `account_id` | string | 是 | 账号标识。 |
| `keyword` | string | 是 | 触发匹配文本。 |
| `reply` | string | 否 | 文字回复内容；type=text 时必填。 |
| `type` | string | 否 | 回复类型，默认 text。（枚举：text / image） |
| `image_url` | string | 否 | 图片回复公网地址；type=image 时必填。 |
| `item_id` | string | 否 | 可选商品标识；省略表示账号级规则。 |

### `keyword_replace` · 不可逆 · 需 confirm=true

原子替换指定账号的全部关键词回复：未提交的规则会被删除，影响范围大且不可逆。必须显式 confirm=true。建议先 keyword_list 读取现状后再提交完整列表。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `account_id` | string | 是 | 账号标识。 |
| `keywords` | array | 是 | 替换后的完整关键词规则对象数组，每项含 keyword、reply、type、image_url、item_id。 |

### `keyword_update` · 写入

更新指定关键词规则：关键字、回复内容与商品范围都会被整体覆盖。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `account_id` | string | 是 | 账号标识。 |
| `keyword_id` | integer | 是 | 关键词规则标识。 |
| `keyword` | string | 是 | 触发匹配文本。 |
| `reply` | string | 否 | 文字回复内容；type=text 时必填。 |
| `type` | string | 否 | 回复类型，默认 text。（枚举：text / image） |
| `image_url` | string | 否 | 图片回复公网地址；type=image 时必填。 |
| `item_id` | string | 否 | 可选商品标识；省略表示账号级规则。 |

### `keyword_delete` · 不可逆 · 需 confirm=true

按标识删除关键词回复规则（不可逆）。必须显式 confirm=true。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `account_id` | string | 是 | 账号标识。 |
| `keyword_id` | integer | 是 | 关键词规则标识。 |

### `keyword_delete_by_index` · 不可逆 · 需 confirm=true

按 keyword_list 返回顺序中的零基索引删除关键词规则（不可逆，索引易变请先列表确认）。必须显式 confirm=true。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `account_id` | string | 是 | 账号标识。 |
| `index` | integer | 是 | 关键词规则在列表中的零基序号。 |

### `item_reply_list` · 只读

列出全部账号的指定商品回复配置。只读。

**入参**：无

### `item_reply_get` · 只读

读取指定账号与商品的回复配置。只读；未配置时返回未找到。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `account_id` | string | 是 | 账号标识。 |
| `item_id` | string | 是 | 商品标识。 |

### `item_reply_set` · 写入

保存或覆盖指定账号与商品的回复内容。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `account_id` | string | 是 | 账号标识。 |
| `item_id` | string | 是 | 商品标识。 |
| `reply_content` | string | 是 | 商品命中后的回复正文。 |

### `item_reply_delete` · 不可逆 · 需 confirm=true

删除指定账号与商品的回复配置（不可逆）。必须显式 confirm=true。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `account_id` | string | 是 | 账号标识。 |
| `item_id` | string | 是 | 商品标识。 |
