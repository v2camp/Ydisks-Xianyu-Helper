# 通知域 · 工具逐条参考

> 数据来源：`internal/mcp` 注册定义与 `internal/capability/tool_risk.go`。参数与危险等级由源码导出，勿凭记忆改写。

标记说明：`只读` 无副作用；`写入` 含本地可逆写入与平台触达；`账号级` 改登录态、运行实例或账号生命周期；`不可逆` 为删除/清空/整表覆盖。带 `需 confirm=true` 的工具在触达用例前强制校验，缺参即拒绝、零副作用。

### `notification_channel_list` · 只读

列出全部通知渠道的非敏感摘要（名称、类型、订阅事件与开关）；不含任何密钥。只读。

**入参**：无

### `notification_channel_get` · 只读

读取单个通知渠道的编辑态：名称、类型、订阅事件、开关与邮件收件地址。SMTP 密码、机器人 secret 等敏感字段永不返回。只读。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `channel_id` | integer | 是 | 渠道标识。 |

### `notification_channel_create` · 写入

创建通知渠道：config_json 是渠道完整配置（含密钥，只写不读）。邮件渠道示例：{"to_email":"a@b.com"}；SMTP 发件配置属于当前用户，不在渠道内维护。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `name` | string | 是 | 渠道名称。 |
| `type` | string | 是 | 渠道类型，例如 email、qq、captcha。 |
| `config_json` | string | 否 | 渠道完整配置 JSON（含密钥，只写不读）。 |
| `event_types` | string | 否 | 订阅的事件类型编码，例如全部或逗号分隔列表。 |
| `enabled` | boolean | 否 | 创建后是否启用，默认 false。 |

### `notification_channel_update` · 写入

部分更新通知渠道：只提交需要变更的字段，未提交字段保留现值。密钥类字段通过 config_json 整体重写（只写不读）；邮件渠道可直接用 config_json 提交 to_email。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `channel_id` | integer | 是 | 渠道标识。 |
| `name` | string | 否 | 新的渠道名称。 |
| `type` | string | 否 | 新的渠道类型。 |
| `config_json` | string | 否 | 渠道完整配置 JSON（含密钥，只写不读）。 |
| `event_types` | string | 否 | 新的订阅事件类型编码。 |
| `enabled` | boolean | 否 | 新的启用状态。 |

### `notification_channel_delete` · 不可逆 · 需 confirm=true

删除通知渠道及其账号绑定（不可逆，会停止相关通知投递）。必须显式 confirm=true。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `channel_id` | integer | 是 | 要删除的渠道标识。 |

### `notification_channel_test` · 写入 · 需 confirm=true

向指定渠道发送一条测试通知（真实外部触达：邮件或机器人消息）。必须显式 confirm=true。失败提示不回显渠道密钥。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `channel_id` | integer | 是 | 渠道标识。 |

### `notification_uncertain_list` · 只读

列出当前管理员渠道下结果不确定的通知（外部已尝试发送但本地确认失败），只返回事件分类与计数等脱敏元数据，便于人工核对。只读。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `limit` | integer | 否 | 最多返回条数，默认 20，最大 200。 |

### `notification_uncertain_list_all` · 只读

管理员全局视图：列出全部用户的渠道不确定通知摘要（含所属用户标识），用于跨用户排查。只读。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `limit` | integer | 否 | 最多返回条数，默认 20，最大 200。 |
