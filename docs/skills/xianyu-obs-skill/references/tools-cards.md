# 卡密库存域 · 工具逐条参考

> 数据来源：`internal/mcp` 注册定义与 `internal/capability/tool_risk.go`。参数与危险等级由源码导出，勿凭记忆改写。

标记说明：`只读` 无副作用；`写入` 含本地可逆写入与平台触达；`账号级` 改登录态、运行实例或账号生命周期；`不可逆` 为删除/清空/整表覆盖。带 `需 confirm=true` 的工具在触达用例前强制校验，缺参即拒绝、零副作用。

### `card_list` · 只读

列出全部卡券组的非敏感信息：类型、开关、延迟、规格匹配、库存行数。不返回明文卡密、API 请求头或密钥。只读。

**入参**：无

### `card_get` · 只读

读取单个卡券组详情：text 返回发货话术模板、image 返回图片地址、data 只返回库存行数、api 只返回脱敏配置摘要。绝不返回明文卡密或 API 密钥。只读。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `card_id` | integer | 是 | 卡券组标识。 |

### `card_create` · 写入

创建卡券组。按 type 提供对应内容：text 传 text_content（发货话术）；image 传 image_url；data 传 data_content（每行一条卡密，写入后不可经 MCP 读回）；api 传 api_config（完整 JSON 配置，含请求头密钥，仅保存不回显）。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `name` | string | 是 | 卡券组名称。 |
| `type` | string | 是 | 卡券类型：text=发货文本，data=逐行卡密，image=发货图片，api=接口取卡。（枚举：text / data / image / api） |
| `description` | string | 否 | 卡券组运营说明。 |
| `enabled` | boolean | 否 | 是否允许自动化规则使用该组，默认 true。 |
| `delay_seconds` | integer | 否 | 自动发货前延迟秒数，0-3600。 |
| `multi_spec` | boolean | 否 | 是否仅匹配指定商品规格。 |
| `spec_name` | string | 否 | 多规格匹配的规格名。 |
| `spec_value` | string | 否 | 多规格匹配的规格值。 |
| `text_content` | string | 否 | text 类型的发货话术。 |
| `image_url` | string | 否 | image 类型的发货图片公网地址。 |
| `data_content` | string | 否 | data 类型的逐行卡密，每行一条；更新时传入会整体替换库存，必须带 confirm=true。 |
| `api_config` | string | 否 | api 类型的完整 JSON 配置（密钥仅写入）。 |

### `card_update` · 写入

更新卡券组元数据与内容。覆盖 data 库存（传 data_content）会替换全部现有卡密，属于高风险操作，必须显式 confirm=true；仅改名/开关/延迟等元数据时不需要 confirm。api 配置更新必须重传完整 api_config。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `card_id` | integer | 是 | 卡券组标识。 |
| `name` | string | 否 | 卡券组名称；不传则保留现名称。 |
| `description` | string | 否 | 卡券组运营说明。 |
| `enabled` | boolean | 否 | 是否允许自动化规则使用该组，默认 true。 |
| `delay_seconds` | integer | 否 | 自动发货前延迟秒数，0-3600。 |
| `multi_spec` | boolean | 否 | 是否仅匹配指定商品规格。 |
| `spec_name` | string | 否 | 多规格匹配的规格名。 |
| `spec_value` | string | 否 | 多规格匹配的规格值。 |
| `text_content` | string | 否 | text 类型的发货话术。 |
| `image_url` | string | 否 | image 类型的发货图片公网地址。 |
| `data_content` | string | 否 | data 类型的逐行卡密，每行一条；更新时传入会整体替换库存，必须带 confirm=true。 |
| `api_config` | string | 否 | api 类型的完整 JSON 配置（密钥仅写入）。 |

### `card_delete` · 不可逆 · 需 confirm=true

删除卡券组及其全部库存与关联自动化配置（不可逆）。必须显式 confirm=true。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `card_id` | integer | 是 | 要删除的卡券组标识。 |

### `card_append_data` · 写入

向 data 卡券组追加逐行卡密（每行一条，空行忽略）；只写不读，返回新增行数。追加的卡密无法通过任何 MCP 工具读回。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `card_id` | integer | 是 | data 类型卡券组标识。 |
| `data_content` | string | 是 | 要追加的卡密文本，每行一条。 |

### `card_test_api` · 写入 · 需 confirm=true

用已保存的 api 卡券配置发起一次连通性测试（外部 HTTP 请求，受公网出站策略约束），返回状态码、媒体类型、响应顶层字段名与限长预览，不返回密钥。必须显式 confirm=true。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `card_id` | integer | 是 | api 类型卡券组标识。 |
