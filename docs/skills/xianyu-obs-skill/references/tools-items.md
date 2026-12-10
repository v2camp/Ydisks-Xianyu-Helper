# 商品货架与批量发布域 · 工具逐条参考

> 数据来源：`internal/mcp` 注册定义与 `internal/capability/tool_risk.go`。参数与危险等级由源码导出，勿凭记忆改写。

标记说明：`只读` 无副作用；`写入` 含本地可逆写入与平台触达；`账号级` 改登录态、运行实例或账号生命周期；`不可逆` 为删除/清空/整表覆盖。带 `需 confirm=true` 的工具在触达用例前强制校验，缺参即拒绝、零副作用。

### `item_list` · 只读

列出指定账号下的本地货架商品（标题、价格、多规格/多数量标记）。只读，不读取平台凭证。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `account_id` | string | 是 | 归属账号标识。 |

### `item_get` · 只读

读取单个本地商品详情（含描述与扩展详情 JSON）。只读。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `account_id` | string | 是 | 归属账号标识。 |
| `item_id` | string | 是 | 平台商品标识。 |

### `item_create` · 写入

在本地货架创建或恢复商品记录（不触达平台；平台上架请用 item_publish_single）。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `account_id` | string | 是 | 归属账号标识。 |
| `item_id` | string | 是 | 平台商品标识（账号内唯一键）。 |
| `title` | string | 是 | 商品标题。 |
| `description` | string | 否 | 商品描述。 |
| `price` | string | 否 | 商品价格文本。 |
| `category` | string | 否 | 平台类目标识。 |
| `multi_spec` | boolean | 否 | 是否多规格交付。 |
| `multi_quantity_delivery` | boolean | 否 | 是否多数量交付。 |

### `item_update` · 写入

局部更新本地商品字段：标题、描述、价格、类目、多规格/多数量标记；未传字段保持不变。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `account_id` | string | 是 | 归属账号标识。 |
| `item_id` | string | 是 | 平台商品标识。 |
| `title` | string | 否 | 新标题。 |
| `description` | string | 否 | 新描述。 |
| `price` | string | 否 | 新价格文本。 |
| `category` | string | 否 | 新类目标识。 |
| `multi_spec` | boolean | 否 | 多规格交付标记。 |
| `multi_quantity_delivery` | boolean | 否 | 多数量交付标记。 |

### `item_delete` · 不可逆 · 需 confirm=true

逻辑删除本地商品及其商品级自动化规则（不可逆，不影响平台侧商品）。必须显式 confirm=true。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `account_id` | string | 是 | 归属账号标识。 |
| `item_id` | string | 是 | 要删除的平台商品标识。 |

### `item_set_multi_spec` · 写入

更新商品多规格交付标记（本地配置，不触达平台）。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `account_id` | string | 是 | 归属账号标识。 |
| `item_id` | string | 是 | 平台商品标识。 |
| `multi_spec` | boolean | 是 | 标记目标状态。 |

### `item_set_multi_quantity` · 写入

更新商品多数量交付标记（本地配置，不触达平台）。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `account_id` | string | 是 | 归属账号标识。 |
| `item_id` | string | 是 | 平台商品标识。 |
| `multi_quantity_delivery` | boolean | 是 | 标记目标状态。 |

### `item_sync_all` · 写入 · 需 confirm=true

从平台全量同步账号在售商品并与本地记录对账（真实平台触达，可能新增/软删本地商品）。必须显式 confirm=true。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `account_id` | string | 是 | 归属账号标识。 |
| `max_pages` | integer | 否 | 最多读取页数；不传或 0 表示不限制。 |

### `item_sync_page` · 写入 · 需 confirm=true

从平台按页同步账号在售商品（真实平台触达）。必须显式 confirm=true。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `account_id` | string | 是 | 归属账号标识。 |
| `page` | integer | 是 | 平台页码，从 1 开始。 |
| `page_size` | integer | 否 | 单页条数。 |

### `item_category_recommend` · 只读

按商品关键词获取平台建议发布类目（只读平台查询）。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `account_id` | string | 是 | 归属账号标识。 |
| `keyword` | string | 是 | 商品关键词，如“虚拟教程”。 |

### `item_publish_single` · 写入 · 需 confirm=true

向平台发布单个商品（真实平台触达）。图片仅接受公网 HTTP(S) URL；不传类目时沿用自动推荐与电子资料兜底。平台要求发货地，缺失会被拒绝。必须显式 confirm=true。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `account_id` | string | 是 | 归属账号标识。 |
| `title` | string | 是 | 商品标题。 |
| `description` | string | 否 | 商品描述。 |
| `price_cents` | integer | 是 | 售价，单位分。 |
| `original_price_cents` | integer | 否 | 原价，单位分。 |
| `quantity` | integer | 否 | 库存数量，默认 1。 |
| `postage_mode` | string | 否 | 邮费模式：free 包邮或 fixed 固定邮费。（枚举：free / fixed） |
| `postage_cents` | integer | 否 | 固定邮费，单位分（postage_mode=fixed 时使用）。 |
| `image_urls` | array&lt;string&gt; | 否 | 商品图片公网 URL 数组。 |
| `category_cat_id` | string | 否 | 指定闲鱼类目 CatID；不传走自动推荐。 |
| `location` | object | 否 | 发货地对象。必填 province（省）、city（市）、division_id（行政区划编码）、longitude、latitude（非 0）；可选 area（区县）、poi_id、poi_name。 |

### `item_batch_preview` · 只读

对批量发布 JSON 行做本地预检（不触达平台、不落库）。每行是对象，字段与上传表格一致：`account_id`、`title`、`description`、`price`、`original_price`、`quantity`、`postage_mode`、`postage`、`image_urls`（公网图片 URL 数组）、`category_cat_id`（类目 CatID，可附带 `category_cat_name`、`channel_category_id`、`tb_category_id`）。图片只接受公网 URL。只读。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `default_account_id` | string | 否 | 未指定 account_id 的行使用的默认账号。 |
| `rows` | array | 是 | 批量发布行对象数组。 |

### `item_batch_create` · 写入

把批量发布 JSON 行预检通过后持久化为待发布批次，返回 batch_id（不自动开始发布）。行字段与 `item_batch_preview` 一致（含 `image_urls`、`category_cat_id`、`category_cat_name`、`channel_category_id`、`tb_category_id`）；图片只接受公网 URL；location 为整批统一发货地，缺发布时平台会拒绝。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `default_account_id` | string | 否 | 默认发布账号。 |
| `rows` | array | 是 | 批量发布行对象数组。 |
| `publish_interval_seconds` | integer | 否 | 相邻发布请求最小间隔秒数。 |
| `filename` | string | 否 | 来源名称标记，便于审计识别。 |
| `location` | object | 否 | 发货地对象。必填 province（省）、city（市）、division_id（行政区划编码）、longitude、latitude（非 0）；可选 area（区县）、poi_id、poi_name。 |

### `item_batch_start` · 写入 · 需 confirm=true

启动一个已预检持久化的批量发布任务（真实平台触达，后台执行）。必须显式 confirm=true。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `batch_id` | string | 是 | item_batch_create 返回的批次标识。 |

### `item_batch_list` · 只读

查询最近的批量发布批次及成功/失败计数。只读。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `limit` | integer | 否 | 返回条数，默认 20，最大 200。 |

### `item_batch_get` · 只读

查询单个批量发布批次的状态与逐行发布结果。只读。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `batch_id` | string | 是 | 批次标识。 |

### `item_batch_cancel` · 写入 · 需 confirm=true

请求取消批量发布批次（不会回滚已发布商品）。必须显式 confirm=true。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `batch_id` | string | 是 | 批次标识。 |

### `item_batch_retry_failed` · 写入 · 需 confirm=true

让批次中失败的商品行重新排队发布（真实平台触达）。必须显式 confirm=true。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `batch_id` | string | 是 | 批次标识。 |

### `item_batch_delete` · 不可逆 · 需 confirm=true

删除非运行批次及其本地记录（不可逆，不影响已上架商品）。必须显式 confirm=true。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `batch_id` | string | 是 | 批次标识。 |

### `item_batch_result_csv` · 只读

导出批量发布批次的逐行结果 CSV 文本（含行号、状态、商品链接、失败原因）。只读。

**入参**：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `batch_id` | string | 是 | 批次标识。 |
