# MCP 数组入参元素类型契约缺陷诊断（2026-12-10）

> **诊断对象**：对外 MCP 服务入站工具 `rule_create` / `rule_preview` / `item_batch_preview` / `item_batch_create` 的 `actions` / `rows` 数组入参。
> **环境**：本机 `main` 分支，工作区 `/Users/wanghui/Code/Ydisks-Xianyu-Helper`；缺陷态镜像 `ydisks-xianyu-helper:local`（`version=v1.0.60-local-20261210`、commit `952d525382fb`、build_time `2026-12-10T00:08:12Z`），发布后镜像（`version=v1.0.61-local-20261211`、commit `832dbb25bae2`、build_time `2026-12-10T16:43:34Z`）。
> **时间窗**：2026-12-10 20:09~23:59（GMT+8）首次发现与取证、出具诊断；同日 22:34~23:53 另一会话实施修复并合入 main；2026-12-11 00:05~00:50（GMT+8）本会话完成发布与实调验证。
> **方法**：只读源码核对（`internal/mcp/*`）、客户端 schema 校验与服务端解析交叉验证、MCP 工具实调、后台 HTTP API 对照写入、`git log -S` 定位修复提交、`git merge-base --is-ancestor` 判定发布状态、`/health` 版本与 commit 核对、`rule_preview` dry-run 端到端实调。
> **红线声明**：诊断阶段未改动任何源码；写入仅通过后台 HTTP API 完成既定运营任务（创建 10 条自动发货规则，rule_id 49~58）。发布阶段经用户明确授权后执行，未触碰数据库结构或任何凭证；账号停用后已全部恢复；未向平台发送买家消息。

---

## ① 结论速览

**最终判定：这是代码缺陷（MCP 工具契约声明错误），不是能力边界、配置问题或外部行为。** 缺陷由另一会话在 2026-12-10 22:34 起修复并合入 main（合并 `ccc0b329`）；本会话于 2026-12-11 00:46 完成发布与端到端实调验证，台账 M1 已转 `已发布`。

**发布实证**：旧镜像 `/health` commit `952d525`、build_time `2026-12-10T00:08:12Z`；新镜像 `version=v1.0.61-local-20261211`、commit `832dbb25bae2`、build_time `2026-12-10T16:43:34Z`，四个修复提交均为其祖先。`rule_preview` 传对象 JSON 字符串数组（12-10 被服务端拒绝的同一组入参）现返回 `dry_run:true` + 规范化预览，证明线上工具已恢复。

| 候选判定 | 结论 | 依据 |
|---|---|---|
| 能力边界：服务端不支持对象数组入参 | ❌ 排除 | 服务端 `ruleDraftRequest.Actions` 就是 `[]ruleActionRequest` 对象数组，HTTP API 走对象数组创建成功（§3、§2 第 5 行） |
| 配置问题：工具档位未开启 | ❌ 排除 | 工具已曝光并能收到请求，错误来自参数校验而非 “not an available deferred tool”（§2 第 1~2 行） |
| 客户端参数构造错误 | ❌ 排除 | 对象与 JSON 字符串两种表示分别被两端拒绝，不存在可同时满足的入参形式（§2、§4） |
| 代码缺陷：schema 元素类型声明遗漏 | ✅ 成立 | `ArgArray` 未声明 `ItemType` 时默认 string，与服务端对象数组解析冲突（§3） |

**一句话因果链**：`ArgSpec` 的 `actions` 只写 `Type: ArgArray`、漏写元素类型 → schema 生成器把元素默认成 `string` → 客户端按 `string[]` 校验、服务端按对象数组解析 → 两条入参路径互相冲突，`rule_create` / `rule_preview` 不可用 → 运营任务只能改走后台 HTTP API。

---

## ② 事件时间线（GMT+8）

| 时刻 | 事件 | 证据来源 |
|---|---|---|
| 2026-12-10 20:09~20:12 | 查询账号 2206802628110 商品与参照账号规则，完成 10 款同款映射 | MCP `account_list` / `item_list` / `rule_list` 返回；工作日志 `2026-12-10.md` |
| 20:11 | **首次触发缺陷**：`rule_preview` 传对象数组被客户端拒绝 | 返回 `/actions/0: received object; expected string` |
| 20:11 | **二次触发**：改传 JSON 字符串数组被服务端拒绝 | 返回「工具入参字段类型与 schema 不一致，请检查嵌套数组与对象结构」 |
| 20:11 | 查源码定位根因：`ArgArray` 默认元素为 string、`actions` 未声明 `ItemType` | `internal/mcp/registry.go:233-239`（当时）、`internal/mcp/tools_automation.go:435`（当时） |
| 20:11~20:12 | **改走后台 HTTP API**：登录取 cookie → 先建 1 条回读验证 → 再批量建 9 条 | `POST /api/v1/session/login`、`POST /api/v1/automation-rules` 返回 rule_id 49~58；`rule_list` 回读 10 条全部一致 |
| 20:21 | 用户要求记录「MCP 搞不定 → HTTP API → 代码根治」规则 | 会话记录 |
| 20:24 | 用户指定规则落点为 AGENTS.md（非 MEMORY.md） | 会话记录；提交 `0ea829b9` |
| 22:34~23:53 | **另一会话实施修复并合入 main** | `git log`：`9c9855a6` → `597b045d` → `b59edb2d` → `c7d025aa`，合并 `ccc0b329` |
| 23:59 | 本次复核：确认已修复但未发布 | `git merge-base --is-ancestor` 四提交均 false；`/health` commit `952d525`、build_time `00:08:12Z` |
| 12-11 00:03 | 本机验证修复有效：`go test ./internal/mcp` 全绿，7 项规则草稿/schema 测试 PASS | 会话记录；定向 `-v` 输出 |
| 00:05 | 用户授权完整发布；磁盘已释放至 60Gi（≥10Gi 门槛） | `df -h`、`docker system df`；授权询问记录 |
| 00:05~00:08 | 前置：rollback tag `rollback-20261211-0005`（旧镜像 `7c4f179cd780`）、停用 3 账号、`make check` 全绿（清 golangci-lint 陈旧缓存后） | 命令输出；`/tmp/accounts-original-state.json` |
| 00:43~00:45 | **新镜像构建**：`APP_VERSION=v1.0.61-local-20261211`、`VCS_REF=832dbb25...`、宿主代理 7890 | `BUILD_EXIT=0`，镜像 ID `f1ef801fbfd8`，`/tmp/docker-build-publish.log` |
| 00:46 | **部署并核对**：`docker compose ... up -d app`，postgres 未动 | `/health` → `version=v1.0.61-local-20261211`、commit `832dbb25bae2`、build_time `16:43:34Z`，双容器 healthy |
| 00:46 | **端到端实调通过**：`rule_preview` 传对象 JSON 字符串数组（12-10 被拒的同一组入参）返回 `dry_run:true` + 规范化预览 | MCP 工具返回 |
| 00:47 | 恢复 3 账号 enabled=true，台账 M1 转 `已发布` | `/api/v1/accounts/details` 回读；`docs/SDD.md` |

---

## ③ 代码事实（file:line）

### 修复前（缺陷态，行号按当时快照）

| 位置 | 事实 | 与现象对照 |
|---|---|---|
| `internal/mcp/registry.go:233-239` | `ArgArray` 取 `spec.ItemType`，为空则 `itemType = ArgString`，生成 `Items({"type":"string"})` | 解释了「expected string」 |
| `internal/mcp/tools_automation.go:435` | `actions` 只有 `{Name, Type: ArgArray, Required: true, Description}`，无 `ItemType` | 命中默认 string 分支 |
| `internal/mcp/tools_automation.go:249` | `ruleDraftRequest.Actions []ruleActionRequest` | 服务端按对象数组解析，与 schema 相反 |
| `internal/mcp/tools_automation.go:252-278` | `ruleActionRequest` 含 `action_type` / `card_id` / `delivery_count` / `template_bindings` 等字段 | 对象结构确定，不是字符串 |

### 修复后（当前 main）

| 位置 | 事实 | 作用 |
|---|---|---|
| `internal/mcp/registry.go:233-242` | 优先用 `spec.ItemSchema`；无则退回 `ItemType`，最后才默认 string | 支持对象数组且不破坏既有字符串数组工具 |
| `internal/mcp/tools_automation.go:445` | `actions` 补 `ItemType: ArgObject, ItemSchema: ruleActionItemSchema()` | 消除 `rule_create` / `rule_preview` 根因（共用 `ruleDraftArgs`） |
| `internal/mcp/tools_items_register.go:367,379` | `rows` 同步补 `ItemType: ArgObject, ItemSchema: batchRowItemSchema()` | 消除批量发布同类缺陷 |
| `internal/mcp/registry_schema_test.go:48-82` | `TestPropertyOptionObjectArrayItems` / `TestPropertyOptionArrayItemsDefaultString` | 锁定对象元素 schema 原样保留、默认 string 回归不破 |
| `internal/mcp/tools_automation_test.go:873` | 断言 `actions.items.type == "object"` | 规则工具契约级回归 |
| `internal/mcp/tools_items_test.go:269` | 断言 `rows.items.type == "object"` | 批量工具契约级回归 |

### 运行时数据对照

| 来源 | 观察 | 状态 |
|---|---|---|
| 客户端 schema 校验 | 传对象报 `received object; expected string` | 确定发生 |
| 服务端解析 | 传字符串报「字段类型与 schema 不一致」 | 确定发生 |
| HTTP API `POST /api/v1/automation-rules` | 传对象数组成功创建 10 条规则 | 确定发生 |
| 修复前运行镜像是否含修复 | 四修复提交均非 `952d525` 祖先 | 确定未发生（缺陷态镜像） |
| 发布后运行镜像是否含修复 | `/health` commit `832dbb25bae2` 含全部修复 | 确定发生 |
| 修复后 MCP 工具实调是否恢复 | `rule_preview` 返回 `dry_run:true` + 规范化预览 | 确定发生 |

---

## ④ 与结论相反的观察

1. **`rule_preview` 的错误文案来自服务端而非客户端**，看似「服务端另有校验」。解释：这正是根因的另一半——客户端 schema 说 string、服务端解码结构说 object，两者互相拒绝；不是第二个独立缺陷（见 §3 修复前表）。
2. **同类工具 `messages` / `keywords` / `order_ids` 也用 `ArgArray` 却工作正常**。解释：它们本就是字符串数组，默认 string 恰好正确；缺陷只在元素应为对象的数组上显现（`actions`、`rows`）。
3. **修复已合入 main，看似问题已解决**。解释：按台账四态，合 main 仅到 `在树`；12-10 23:59 复核时运行镜像 commit 仍早于修复提交，线上是缺陷态。此观察在 12-11 00:46 发布后已消解——新镜像 commit `832dbb25bae2` 含全部修复并经实调确认（见 §2 时间线），故最终转 `已发布`；保留本条以说明为何「合 main」当时不能判完成。
4. **后台 HTTP API 全程可用**，看似 MCP 工具不重要。解释：HTTP API 需登录 cookie 且无 MCP 审计与统一鉴权，不能替代对外 MCP 服务；兜底只是解阻塞，不构成不修的理由。

---

## ⑤ 修复建议（按优先级）

**P0 · 已实施并发布（12-11 00:46）**

- 保持 `9c9855a6` + `597b045d` + `b59edb2d` 三个提交的实现：工具层支持 `ItemSchema`、规则与批量数组声明 `ArgObject`、动作元素 schema 收紧。它们直接消除根因，而非掩盖症状。
- **本机已验证**（12-11 00:03）：`go test ./internal/mcp -count=1` → `ok 0.570s`；`TestPropertyOptionObjectArrayItems` / `TestPropertyOptionArrayItemsDefaultString` 定向 `-v` 均 PASS。
- **端到端解码已由单测覆盖**：`TestRuleCreateDeclaresObjectActions`（`actions` 元素为 object 且 `additionalProperties=false`、字段声明齐全）、`TestRuleDraftAcceptsJSONStringAction`（兼容对象 JSON 字符串）、`TestRuleDraftRejectsNonObjectStringAction`（拒绝非对象字符串）、`TestRulePreviewKeepsTemplateBindingKeys`、`TestRulePreviewDryRunAndNormalizePort`、`TestRuleCreateAndUpdatePassNormalizedInput`、`TestRuleToolErrorsAreChinese` 共 7 项定向 `-v` 全部 PASS（0.325s）。本机代码层修复有效，且兼容 12-10 触发缺陷的两种入参形式。

**发布 SOP（已于 12-11 00:05~00:50 执行完毕，以下为执行记录与规范）**

1. 磁盘 ≥10Gi（AGENTS.md §0.1 硬门槛）。执行前 `df -h` 曾为 9.1Gi，发布时已自然释放至 60Gi，无需删除任何镜像；Build Cache 20.66GB 未动。**不要删除 rollback 镜像**（回滚依据）。
2. 本机 `make check` 全绿。首次跑因 golangci-lint 陈旧缓存引用已删除的 `.worktree/ops-markdown-table/` 报幻影 SA1012，`golangci-lint cache clean` 后重跑 EXIT=0。
3. 按 §4.1 停用 3 个启用账号，旧镜像打 `rollback-20261211-0005`（ID `7c4f179cd780`）；原状态存 `/tmp/accounts-original-state.json`。
4. **必须传新的 `APP_VERSION`**：沿用同名版本会使 `/health` 的 `version` 串不变，无法区分新旧镜像。本次用 `v1.0.61-local-20261211`，并传 `VCS_REF=832dbb25...`、`BUILD_TIME=2026-12-10T16:43:34Z`。
5. 构建用 `--progress=plain > /tmp/docker-build-publish.log`，带宿主代理 7890 五个 build-arg（HTTP_PROXY/HTTPS_PROXY/http_proxy/https_proxy/NO_PROXY）；容器内预验证 `host.docker.internal:7890` 可达（HTTP 200）再启动。本次有缓存，耗时 2m9s。**不要用 LaunchAgent 定时任务或脚本内 `nohup ... &`**（后台任务会随会话轮次被回收），本次用会话托管的后台任务。
6. 部署前 `docker compose ls` 确认项目名 `ydisks-xianyu-helper`；`docker compose -f compose.yml -f compose.override.yml up -d app`，postgres 未动。部署后 `/health` → commit `832dbb25bae2`、build_time `16:43:34Z`，双容器 healthy。
7. MCP `rule_preview` 实传对象 JSON 字符串数组返回 `dry_run:true` + 规范化预览；3 账号恢复 enabled=true；台账 M1 转 `已发布`。

**P1 · 防复发**

- 保留 `registry_schema_test.go` / `tools_automation_test.go:873` / `tools_items_test.go:269` 三条断言，并纳入 `make check` 常规路径。任何新增 `ArgArray` 若元素应为对象而漏声明 `ItemType`，应在 review 或 CI 暴露。
- 在对外 MCP 服务文档（`docs/wiki/MCP开放服务.zh-CN.md` 与技能参考 `references/tools-automation.md`）核对 `actions` 的元素类型描述，避免文档仍写字符串数组。

**P2 · 流程固化**

- 已落 AGENTS.md「MCP 工具兜底顺序」三条规则（提交 `0ea829b9`）：MCP 搞不定走 HTTP API、写入前先建一条回读验证、兜底后回头修工具契约并补测试。本缺陷是该流程首次完整闭环实例。

**不要做什么**

- **不要**把 `ArgArray` 的默认元素类型从 string 改为 object。多数既有工具（`order_ids`、`messages`、`keywords`、`delist_item_ids`、`image_urls`）依赖默认 string，全局改默认值会造成大范围回归；正确做法是逐项显式声明（当前修复即如此）。
- **不要**用「把对象数组序列化成 JSON 字符串传参」作为长期方案。服务端按 `[]ruleActionRequest` 解码，不会二次解析字符串，此路只会被拒（§2 第二次触发）。
- **不要**因为 HTTP API 已完成任务就把工具缺陷降级或关闭。不修将使下一次运营操作重复绕路，且 MCP 审计链路缺失。

---

## ⑥ 未验证清单（勿当结论传播）

| 项 | 状态 | 证据强度 | 不能验证的原因 |
|---|---|---|---|
| 修复后 `rule_create` / `rule_preview` 端到端解码是否恢复 | 已验证为**是** | 强：7 项规则草稿/schema 定向 `-v` 全 PASS；发布后 `rule_preview` 线上 dry-run 实调返回规范化预览 | — |
| 发布后线上工具是否可用 | 已验证为**是** | 强：`rule_preview` 传 12-10 被拒的同一组对象 JSON 字符串数组，返回 `dry_run:true` + 规范化动作列表 | 仅验证 dry-run；未再创建真实规则（避免污染生产） |
| 运行镜像是否已包含修复（发布后） | 已验证为**是** | 强：`/health` commit `832dbb25bae2`、build_time `2026-12-10T16:43:34Z`；`git merge-base --is-ancestor` 四修复提交均为 HEAD `832dbb25` 祖先 | — |
| 修复是否引入回归 | 已验证为**否** | 强：`go test ./internal/mcp -count=1` → ok；发布前 `make check` 全量门禁 EXIT=0（fmt/架构/契约/vet/lint/单测/注释） | — |
| 客户端 deferred 工具契约快照是否同步为新 schema | 已验证为**否** | 中：`ToolSearch` 显示 `actions` 的 `items.type` 仍为 `string` | 属客户端集成层缓存，非服务端缺陷；服务端 `/mcp` 需令牌，本次未取令牌直查 `tools/list`。不影响「已发布」判定（判定依据是镜像构建时间 + `/health` + 线上实调） |
| 第 11 款商品「AI量化策略实战教学」是否已在平台创建成功 | 未验证 | 无 | 12-10 发布时触发 `FAIL_SYS_USER_VALIDATE`，错误明确禁止自动重试；需人工核对闲鱼商品列表。此项与本缺陷无因果关系，单列以免混淆 |

**发布前置阻塞（已消解）**：12-11 00:03 实测 `df -h` 可用 9.1Gi < 10Gi 硬门槛；至 00:05 发布前复核已自然释放至 60Gi，达标后按 §5 P0 SOP 执行发布，未因磁盘不足违规启动构建。

---

## ⑦ 可审计操作清单

**诊断阶段（12-10 20:09~23:59，只读）**

| 读（源码） | 查（只读） | 未执行 |
|---|---|---|
| `internal/mcp/registry.go:225-246`（schema 投影） | `/health`：`version` / `commit` / `build_time` | 未改动任何源码或测试 |
| `internal/mcp/tools_automation.go:232-278,429-452`（请求 DTO 与入参定义） | `docker ps` 查看 `-app-1` 镜像与状态 | 未重建或替换镜像 |
| `internal/mcp/tools_items_register.go:360-385`（批量行入参） | `git log` / `git log -S ItemSchema` 定位修复提交 | 未重启容器、未改数据库结构 |
| `internal/mcp/registry_schema_test.go:47-82`、`tools_automation_test.go:873`、`tools_items_test.go:269` | `git merge-base --is-ancestor` 判定四提交与运行镜像关系 | 未改动账号状态、未向买家发消息 |
| `api/openapi.yaml:9117-9144`（HTTP API 契约对照） | MCP `rule_list` 回读 rule_id 49~58 | 未触碰凭证、Cookie 或密钥原文 |
| `docs/diagnostic-report-standard.md`（报告结构规范） | — | 未自动重试平台安全验证失败项 |

**发布阶段（12-11 00:05~00:50，经用户授权）**

| 操作 | 结果 | 回滚依据 |
|---|---|---|
| 经 HTTP API 创建 10 条自动发货规则（20:11 运营任务） | rule_id 49~58 | 规则可删除 |
| 停用 3 个账号 | 发布后全部恢复 enabled=true | `/tmp/accounts-original-state.json` |
| 打 rollback tag、构建新镜像、替换 app 容器 | `/health` 健康、postgres 未动 | `rollback-20261211-0005`（旧镜像 `7c4f179cd780`） |
| `rule_preview` dry-run 实调 | 返回规范化预览 | 零写入 |

**写入声明**：诊断阶段唯一的写操作是经后台 HTTP API 完成既定运营任务（10 条规则）；发布阶段全部写操作均经用户明确授权，且已保留回滚 tag、恢复账号原状态。全程未向平台发送买家消息，未触碰凭证、Cookie 或密钥原文。
