# AI 与系统设置域 · 工具逐条参考

> 数据来源：`internal/mcp` 注册定义与 `internal/capability/tool_risk.go`。参数与危险等级由源码导出，勿凭记忆改写。

标记说明：`只读` 无副作用；`写入` 含本地可逆写入与平台触达；`账号级` 改登录态、运行实例或账号生命周期；`不可逆` 为删除/清空/整表覆盖。带 `需 confirm=true` 的工具在触达用例前强制校验，缺参即拒绝、零副作用。

### `settings_get_system` · 只读

读取系统设置（管理员可见）。敏感键（ai_api_key、smtp_password、qq_reply_secret_key、captcha.remote_secret_key、qqbot.app_secret）只返回 configured 标记，绝不返回值。本次读取会记录敏感键访问审计。只读。

**入参**：无

### `settings_update_system` · 写入

批量更新系统设置：values 提交普通键值；secrets 提交敏感键的三态命令，每项形如 {"action":"retain\|replace\|clear","value":"新值"}（replace 必须带非空 value）。敏感值只落库、不回传、不写入日志与审计。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `values` | object | 否 | 普通设置键值对象，例如 {"log_level":"info"}。 |
| `secrets` | object | 否 | 敏感设置三态命令对象，例如 {"ai_api_key":{"action":"replace","value":"sk-..."}}。 |

### `settings_set_system` · 写入

写入单项系统设置：普通键直接提交 value；敏感键需提交 action（retain/replace/clear）。MCP 自身状态键（mcp.server.enabled、mcp.server.allow_non_loopback）禁止经此修改。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `key` | string | 是 | 设置键。 |
| `value` | string | 否 | 普通设置的字符串值；敏感键 replace 时为新的秘密值。 |
| `action` | string | 否 | 仅敏感键使用：retain 保留、replace 覆盖、clear 清空。（枚举：retain / replace / clear） |

### `settings_user_list` · 只读

读取当前管理员的全部用户偏好设置。只读，不含任何系统级秘密。

**入参**：无

### `settings_user_get` · 只读

读取当前管理员的一项用户偏好设置；未配置时返回空值与 configured=false。只读。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `key` | string | 是 | 设置键。 |

### `settings_user_set` · 写入

保存当前管理员的一项用户偏好设置。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `key` | string | 是 | 设置键。 |
| `value` | string | 是 | 设置值。 |

### `ai_reply_list` · 只读

列出全部账号的 AI 回复设置摘要（开关、折扣上限、砍价轮次与自定义提示词）。不含模型地址与 API 密钥。只读。

**入参**：无

### `ai_reply_get` · 只读

读取指定账号的 AI 回复设置摘要；未配置时返回默认值。只读。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `account_id` | string | 是 | 账号标识。 |

### `ai_reply_set` · 写入

保存指定账号的 AI 回复设置：AI 议价、自动改价、折扣与砍价轮次上限、自定义提示词。开启自动改价前必须先启用 AI 议价；账号已有启用的固定改价规则时会被拒绝（避免两种改价方式冲突）。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `account_id` | string | 是 | 账号标识。 |
| `ai_enabled` | boolean | 是 | 是否启用 AI 回复/议价。 |
| `auto_adjust_price` | boolean | 否 | 是否自动应用 AI 报价改价，默认 false。 |
| `max_discount_percent` | integer | 否 | 最大折扣比例，0-100。 |
| `max_discount_amount` | integer | 否 | 最大折扣金额，非负整数。 |
| `max_bargain_rounds` | integer | 否 | 最大砍价轮次，1-10。 |
| `custom_prompts` | string | 否 | 账号自定义提示词。 |

### `ai_models_list` · 只读

读取 AI 服务可用模型列表。base_url 与 api_key 均可省略，省略时使用系统设置中已保存的配置。api_key 只在本次请求内使用，不回传、不落库。只读（会记录密钥使用审计）。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `base_url` | string | 否 | AI 服务地址；省略时使用系统设置。 |
| `api_key` | string | 否 | 临时 API 密钥；省略时使用系统设置中已保存的密钥。 |

### `ai_test_connection` · 写入

发送一次最小对话请求验证 API 地址、密钥与模型组合是否可用，返回延迟与回复摘要。base_url 与 api_key 省略时使用系统设置。api_key 只在本次请求内使用，不回传、不落库。只读。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `base_url` | string | 否 | AI 服务地址；省略时使用系统设置。 |
| `api_key` | string | 否 | 临时 API 密钥；省略时使用系统设置中已保存的密钥。 |
| `model` | string | 是 | 要测试的模型名称。 |
