# MCP 发布能力开放与运营 Agent 兼容性修复实施计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 让 MCP 与运营 Agent 都能真实上架商品、创建并关联自动发货规则，并终止模型工具标记泄漏到消息正文。

**Architecture:** 分三条互不依赖的修复线：①工具入参架构补上「对象数组」表达，修好规则与批量发布的 schema 与严格校验；②MCP 档位新增独立的「发布档」，把上架族从按需档拆出并默认开放；③Agent 循环增加模型原生工具标记的解析与清洗，运营消息在写入与读取两侧统一净化。

**Tech Stack:** Go 1.26、golangci-lint v2.12.2、React + Vite、SQLite/PostgreSQL 双方言、mcp-go。

**Spec:** 无独立 spec。诊断结论与证据见本文件「问题诊断」节，计划直接以该节为准。

## Global Constraints

- 提交前默认门禁是 `make check`（fmt、架构、契约、vet、lint、单测、注释）。
- 改前端源码后必须跑 `go run ./tools/architecturecheck` 与 `npm --prefix frontend run test:coverage`。
- 改 `api/openapi.yaml` 后必须 `npm run api:generate --prefix frontend && make api-check`。
- 前端嵌入产物 `internal/webui/static` 单独一条 `build(webui): 重建前端嵌入产物` 提交。
- 新增或修改的声明都要中文语义注释；禁止占位注释。
- 一任务一提交，首行中文类型 + 简述；新增测试与该任务同批提交。
- 禁止跳过、删除、弱化测试，禁止用白名单绕过门禁。
- 任务在 `.worktree/<任务名>` 内执行，不在主工作区直接开发。

## 问题诊断（实证）

### 问题 1：MCP 看不到任何上架工具

- `internal/capability/tool_tiers.go` 把 `item_publish_single`、`item_batch_preview/create/start/list/get/result_csv`、`item_category_recommend` 全部登记为 `TierOptional`。
- `internal/db/mcp_auth.go` 的 `DefaultMCPTierSettings()` 只开 `Core`；线上 `system_settings` 无任何 `mcp.server.tier_*` 键，因此按需档关闭。
- `internal/mcp/tier_filter.go` 对未开放档位的工具在 `tools/list` 与 `tools/call` 两处同时过滤，工具既不可见也不可调用。
- 结论：不是服务没启动（`system_ping` 正常，`mcp.server.enabled=1`），是发布族被档位关掉了。

### 问题 2：运营 Agent 尝试上架失败

- 证据：`ops_thread_messages.id=61` 的正文是 `<｜｜DSML｜｜ calls>` / `<｜｜DSML｜｜ invoke name="propose_item_publish_single">` / `<｜｜DSML｜｜ parameter name="location" ...>` 原文，不是模型结构化 `tool_calls`。
- `internal/agent/model_default.go` 只把 OpenAI `message.ToolCalls` 解析为 `ToolCall`；流式路径只累积 `delta.ToolCalls`。模型把调用写成 DSML 文本时，`delta.ToolCalls` 为空。
- `internal/agent/loop.go:106` 在 `len(result.ToolCalls)==0` 时直接 `return result.Content` 当作最终答复。于是：调用没执行 → 没有 `pending` 动作 → 用户看到「上架失败」，实际是「从未发起」。
- 结论：这是**工具调用协议兼容性缺陷**，不是发布用例或账号权限问题。

### 问题 3：消息里出现 `<｜｜DSML｜｜ parameter name="location"`

- 与问题 2 同源：原始标记被当作正文持久化。
- `internal/application/opschat/turns.go:360` 直接 `Content: reply` 落库；`internal/application/opschat/threads.go:220` 的 `Messages` 读取也不做净化；全仓库没有 `｜DSML｜` 相关清洗代码（`grep -rn "｜DSML｜" internal --include="*.go"` 为空）。
- 影响面：`ops_thread_messages` 现有 id 10、32、61 三条脏数据；前端 `OpsMessageList` 按 markdown 渲染，标记会被原样展示。

### 问题 4：运营系统与 MCP 都不能创建/关联自动发货规则

- MCP 侧：`internal/mcp/tools_automation.go` 的 `ruleDraftArgs()` 把 `actions` 声明为 `ArgArray` 但**未设 `ItemType`**。`internal/mcp/registry.go:233` 的 `propertyOption` 在 `ItemType==""` 时按 `ArgString` 生成元素 schema，即对模型宣告 `actions: array<string>`；模型据此传字符串，而 `ruleDraftRequest.Actions` 是 `[]ruleActionRequest`，`decodeToolArguments` 必然失败。
- 同一缺陷也命中 `item_batch_preview` / `item_batch_create` 的 `rows`：`rows` 同样是对象数组却宣告为字符串数组，所以即使开了发布档，批量发布仍会失败。
- 运营侧：`internal/composition/runtime/ops_agent_runner.go` 的 `newOpsToolRegistry` 只注册账号、商品、订单、AI 四域，**从未注册规则域**；`internal/application/opschat/actions.go` 的 `WriteToolNames` 也不含 `rule_create`/`rule_update`。因此模型既看不到 `rule_list`/`rule_preview`，也拿不到 `propose_rule_create`。
- 结论：MCP 是 schema 与结构不匹配，运营是工具目录与白名单缺项，两处必须分别修。

## Review Focus

- 模型正文含半截 `invoke`（无闭合）时，绝不能把标记当最终答复展示，也不能静默丢弃成空回复。
- `actions`/`rows` 传对象数组与传 JSON 字符串两种形态，必须给出可用结果或可直接修正的中文错误。
- 发布档切换必须在 `tools/list` 与 `tools/call` 同时生效，读取失败按全关处理（fail-closed）。
- 既有脏数据（id 10/32/61）在 Web 与远程通道都必须不再泄漏标记。
- 运营 `propose_rule_create` 的严格校验不得放行未声明键或越权卡券。

---

### Task 1: 工具入参支持「对象数组」

**Files:**
- Modify: `internal/toolkit/defs.go:36-43`（`ArgSpec` 增加 `ItemSchema`）
- Modify: `internal/toolkit/schema.go:20-22`
- Modify: `internal/mcp/registry.go:233-240`
- Test: `internal/toolkit/schema_test.go`、`internal/toolkit/validate_test.go`

**Interfaces:**
- Consumes: 无。
- Produces: `ArgSpec.ItemSchema map[string]any`——数组元素为对象时的完整 JSON Schema 片段；`ArgArray` + `ItemType: ArgObject` + `ItemSchema` 三件套供 Task 2 使用。

- [ ] **Step 1: 写失败测试（schema 投影对象元素）**

```go
func TestToolDefJSONSchemaObjectArrayItems(t *testing.T) {
	def := ToolDef{Name: "demo", Args: []ArgSpec{{
		Name: "actions", Type: ArgArray, Required: true, ItemType: ArgObject,
		ItemSchema: map[string]any{"type": "object", "additionalProperties": true},
	}}}
	prop := def.JSONSchema()["properties"].(map[string]any)["actions"].(map[string]any)
	items := prop["items"].(map[string]any)
	if items["type"] != "object" {
		t.Fatalf("数组元素类型应为 object，实际 %v", items["type"])
	}
}
```

- [ ] **Step 2: 运行确认失败**

Run: `go test ./internal/toolkit -run TestToolDefJSONSchemaObjectArrayItems -count=1 -v`
Expected: FAIL，`ItemSchema` 字段不存在或编译失败。

- [ ] **Step 3: 实现**

在 `ArgSpec` 增加带中文注释的 `ItemSchema map[string]any`；`schema.go` 改为：

```go
if spec.Type == ArgArray {
	items := spec.ItemSchema
	if items == nil {
		itemType := spec.ItemType
		if itemType == "" {
			itemType = ArgString
		}
		items = map[string]any{"type": string(itemType)}
	}
	property["items"] = items
}
```

`registry.go` 的 `ArgArray` 分支复用同一规则：`ItemSchema != nil` 时 `mcpproto.Items(spec.ItemSchema)`。

- [ ] **Step 4: 补严格校验放行对象元素**

```go
func TestValidateArgumentsAcceptsObjectArrayItems(t *testing.T) {
	def := ToolDef{Name: "demo", Args: []ArgSpec{{Name: "actions", Type: ArgArray, Required: true, ItemType: ArgObject}}}
	args := map[string]any{"actions": []any{map[string]any{"action_type": "send_card", "card_id": float64(3)}}}
	if err := ValidateArguments(def, args); err != nil {
		t.Fatalf("对象数组应通过校验，实际 %v", err)
	}
}
```

- [ ] **Step 5: 运行测试**

Run: `go test ./internal/toolkit -count=1 && go test ./internal/mcp -run TestToolDefJSONSchema -count=1`
Expected: PASS。

- [ ] **Step 6: 提交**

```bash
git add internal/toolkit internal/mcp/registry.go
git commit -m "feat(toolkit): 数组入参支持对象元素 schema"
```

---

### Task 2: 修正规则与批量发布的数组声明

**Files:**
- Modify: `internal/mcp/tools_automation.go:414-440`（`ruleDraftArgs`）
- Modify: `internal/mcp/tools_items_register.go:378-410`（`rows`）
- Test: `internal/mcp/tools_automation_test.go`、`internal/mcp/tools_items_test.go`

**Interfaces:**
- Consumes: Task 1 的 `ItemSchema`。
- Produces: `func ruleActionItemSchema() map[string]any`、`func batchRowItemSchema() map[string]any`（均在各自文件内私有）。

- [ ] **Step 1: 写失败测试（schema 元素为对象）**

```go
func TestRuleCreateDeclaresObjectActions(t *testing.T) {
	def := lookupToolDef(t, "rule_create")
	prop := def.JSONSchema()["properties"].(map[string]any)["actions"].(map[string]any)
	if prop["items"].(map[string]any)["type"] != "object" {
		t.Fatalf("actions 元素应为 object，实际 %v", prop["items"])
	}
}
```

`item_batch_preview` 的 `rows` 用同样的断言写一条。

- [ ] **Step 2: 运行确认失败**

Run: `go test ./internal/mcp -run 'TestRuleCreateDeclaresObjectActions|TestBatchPreviewDeclaresObjectRows' -count=1 -v`
Expected: FAIL，元素类型是 `string`。

- [ ] **Step 3: 实现**

`ruleDraftArgs()` 的 `actions` 改为 `{Name: "actions", Type: ArgArray, Required: true, ItemType: ArgObject, ItemSchema: ruleActionItemSchema(), Description: 原描述不变}`。

`ruleActionItemSchema()` 返回对象 schema：

```go
map[string]any{
	"type": "object",
	"properties": map[string]any{
		"action_type": {"type": "string", "description": "动作类型，如 send_card / send_template / message"},
		"action_id": {"type": "integer"}, "card_id": {"type": "integer"},
		"delivery_count": {"type": "integer"}, "message_template": {"type": "string"},
		"delay_seconds": {"type": "integer"}, "config_json": {"type": "string"},
		"enabled": {"type": "boolean"}, "sort_order": {"type": "integer"},
		"delivery_template_id": {"type": "integer"},
		"template_bindings": map[string]any{"type": "array", "items": map[string]any{
			"type": "object", "properties": map[string]any{
				"variable_key": {"type": "string"}, "card_id": {"type": "integer"}, "delivery_count": {"type": "integer"},
			}}},
		"custom_variables": {"type": "object", "additionalProperties": true},
	},
	"additionalProperties": false,
}
```

`batchRowItemSchema()` 同理列出 `account_id/title/description/price/original_price/quantity/postage_mode/postage/image_urls/category`。

- [ ] **Step 4: 兼容字符串形态的元素**

在 `ruleDraftFromArgs` 解码前增加归一化：`actions` 元素若是 `string`，先 `json.Unmarshal` 成对象再入结构；失败返回 `InvalidArgument("actions 元素必须是对象或对象 JSON 字符串")`。`rows` 同理放在批量工具的解码处。

```go
func TestRuleDraftAcceptsJSONStringAction(t *testing.T) {
	args := Arguments{
		"account_id":   "213683525",
		"trigger_type": "order_paid",
		"actions": []any{`{"action_type":"send_card","card_id":3,"delivery_count":1}`},
	}
	if _, err := ruleDraftFromArgs(args); err != nil {
		t.Fatalf("对象 JSON 字符串应被接受，实际 %v", err)
	}
}
```

- [ ] **Step 5: 运行测试**

Run: `go test ./internal/mcp -count=1`
Expected: PASS，且既有工具注册对照测试不回归。

- [ ] **Step 6: 提交**

```bash
git add internal/mcp/tools_automation.go internal/mcp/tools_items_register.go internal/mcp/*_test.go
git commit -m "fix(mcp): 规则与批量发布数组入参改为对象 schema"
```

---

### Task 3: 运营 Agent 开放规则创建与预览

**Files:**
- Modify: `internal/composition/runtime/ops_agent_runner.go:28-35`（只读白名单）、`:293-297`（注册规则域）
- Modify: `internal/application/opschat/actions.go:78-82`（写白名单）
- Test: `internal/composition/runtime/ops_agent_runner_test.go`、`internal/application/opschat/actions_test.go`

**Interfaces:**
- Consumes: `mcp.RegisterRuleTools(capability.RulePorts)`、`newMCPRulePorts(ports)`（已存在）。
- Produces: 运营回合可见 `rule_list`、`rule_preview` 只读工具与 `propose_rule_create`、`propose_rule_update` 提议工具。

- [ ] **Step 1: 写失败测试**

```go
func TestOpsToolSourceExposesRuleProposal(t *testing.T) {
	source := newOpsTurnToolSource(registryWithRules(t), 7, fakeProposal{})
	if _, ok := source.proposals["propose_rule_create"]; !ok {
		t.Fatal("缺少 propose_rule_create 提议工具")
	}
	if _, ok := source.defs["rule_preview"]; !ok {
		t.Fatal("缺少 rule_preview 只读工具")
	}
}
```

`actions_test.go` 断言 `WriteToolAllowed("rule_create")` 与 `WriteToolAllowed("rule_update")` 为真。

- [ ] **Step 2: 补提议工具的严格校验用例**

```go
func TestProposeRuleCreateRejectsUnknownKey(t *testing.T) {
	def := lookupToolDef(t, "rule_create")
	args := map[string]any{
		"account_id": "213683525", "trigger_type": "order_paid",
		"actions":        []any{map[string]any{"action_type": "send_card", "card_id": float64(3)}},
		"cookie_secret":  "should-be-rejected",
	}
	if err := toolkit.ValidateArguments(def, args); err == nil {
		t.Fatal("未声明键应被拒绝")
	}
}
```

- [ ] **Step 3: 运行确认失败**

Run: `go test ./internal/composition/runtime -run TestOpsToolSourceExposesRuleProposal -count=1 -v`
Expected: FAIL。

- [ ] **Step 4: 实现**

`opsReadToolNames` 追加 `"rule_list", "rule_preview"`；`newOpsToolRegistry` 在 `mcp.RegisterAITools` 之后追加 `mcp.RegisterRuleTools(newMCPRulePorts(ports))`；`WriteToolNames` 追加 `"rule_create", "rule_update"`。

- [ ] **Step 5: 运行测试**

Run: `go test ./internal/composition/runtime ./internal/application/opschat -count=1`
Expected: PASS。

- [ ] **Step 6: 提交**

```bash
git add internal/composition/runtime/ops_agent_runner.go internal/application/opschat/actions.go internal/*/*_test.go
git commit -m "feat(ops): 运营 Agent 开放规则创建与预检工具"
```

---

### Task 4: 新增 MCP「发布档」并在后端默认开放

**Files:**
- Modify: `internal/capability/tool_tiers.go:16-36`、`:140-160`
- Modify: `internal/db/mcp_auth.go:587-655`
- Modify: `internal/adapter/mcp_admin_repository.go:46-65`
- Modify: `internal/application/mcpadmin/service.go:33-40`
- Modify: `internal/composition/runtime/mcp_transport.go:53-72`
- Modify: `internal/server/mcp_admin_handlers.go:12-60`
- Test: `internal/capability/tool_tiers_test.go`、`internal/db/mcp_auth_test.go`、`internal/mcp/tier_filter_test.go`

**Interfaces:**
- Consumes: 无。
- Produces: `capability.TierPublish ToolTier = "publish"`；`db.MCPTierSettings.Publish bool`；`mcpadmin.TierSettings.Publish bool`；设置键 `mcp.server.tier_publish`。

- [ ] **Step 1: 写失败测试（默认值与往返）**

```go
func TestMCPTierSettingsPublishDefaultsTrueAndRoundTrip(t *testing.T) {
	store := newTestMCPStore(t)
	got, err := store.TierSettings(ctx)
	if err != nil || !got.Publish {
		t.Fatalf("发布档应默认开放，实际 %v err=%v", got.Publish, err)
	}
	if err := store.SetTierSettings(ctx, MCPTierSettings{Core: true, Publish: false}); err != nil {
		t.Fatal(err)
	}
	got, _ = store.TierSettings(ctx)
	if got.Publish {
		t.Fatal("发布档关闭未生效")
	}
}
```

- [ ] **Step 2: 运行确认失败**

Run: `go test ./internal/db -run TestMCPTierSettingsPublishDefaultsTrueAndRoundTrip -count=1 -v`
Expected: FAIL，字段不存在。

- [ ] **Step 3: 实现档位与存储**

`tool_tiers.go`：新增 `TierPublish` 常量并纳入 `Valid()`；把 `item_publish_single`、`item_batch_preview`、`item_batch_create`、`item_batch_start`、`item_batch_list`、`item_batch_get`、`item_batch_result_csv`、`item_category_recommend` 从 `TierOptional` 改为 `TierPublish`。

`db/mcp_auth.go`：`MCPTierSettings` 增加 `Publish`；`DefaultMCPTierSettings()` 返回 `{Core: true, Publish: true}`；读取键 `mcp.server.tier_publish`，缺失时保留默认开启；写入与 `Core` 一样显式写 `"0"`/`"1"`（区分未配置与显式关闭）。

`adapter`、`mcpadmin.TierSettings`、`mcp_transport.EnabledTiers`（`settings.Publish` → `capability.TierPublish`）、`server` DTO 同步补字段。

- [ ] **Step 4: 补档位过滤器测试**

```go
func TestTierFilterPublishTierVisibility(t *testing.T) {
	// 仅开 publish 档时，item_publish_single 可见，item_delete 不可见
}
```

- [ ] **Step 5: 运行测试**

Run: `go test ./internal/capability ./internal/db ./internal/mcp ./internal/adapter ./internal/server -count=1`
Expected: PASS。

- [ ] **Step 6: 提交**

```bash
git add internal/capability internal/db internal/adapter internal/application/mcpadmin internal/composition/runtime/mcp_transport.go internal/server/mcp_admin_handlers.go
git commit -m "feat(mcp): 新增发布档并默认开放上架工具"
```

---

### Task 5: 发布档 API 契约与前端开关

**Files:**
- Modify: `api/openapi.yaml`（`McpTierSettings`）
- Regenerate: `frontend/app/api/generated/*`
- Modify: `frontend/app/features/settings/models.ts:115-123`、`api.ts:140-175`、`components/MCPServiceCard.tsx:100-140`
- Test: `frontend/app/features/settings/apiAdapters.test.ts`（或同目录既有适配器测试）

**Interfaces:**
- Consumes: Task 4 的 `publish` 字段。
- Produces: `MCPTierSettings.publish: boolean`，前端开关 `checked={tiers.publish}`。

- [ ] **Step 1: 改契约并生成**

`McpTierSettings` 增加 `publish: {type: boolean}`；然后：

```bash
npm run api:generate --prefix frontend && make api-check
```

- [ ] **Step 2: 写失败测试（适配器透传 publish）**

```ts
it('透传发布档开关', () => {
  const model = toMCPStatus({ enabled: true, allow_non_loopback: false, tiers: { core: true, publish: false } } as never);
  expect(model.tiers.publish).toBe(false);
});
```

- [ ] **Step 3: 实现前端模型与卡片**

`MCPTierSettings` 增加 `publish`；`api.ts` 的映射补 `publish: response.tiers?.publish !== false`（缺省按开放，与后端默认一致）；`MCPServiceCard` 增加「发布档（上架/批量发布）」开关，保存时带上 `publish`。

- [ ] **Step 4: 运行前端门禁**

```bash
go run ./tools/architecturecheck
npm --prefix frontend run test -- --run
npm --prefix frontend run build
```

Expected: 全部通过；`internal/webui/static` 有变更。

- [ ] **Step 5: 提交（两条）**

```bash
git add api/openapi.yaml frontend/app
git commit -m "feat(settings): 前端暴露 MCP 发布档开关"
git add internal/webui/static
git commit -m "build(webui): 重建前端嵌入产物"
```

---

### Task 6: Agent 解析模型原生工具标记

**Files:**
- Create: `internal/agent/toolmarkup.go`
- Create: `internal/agent/toolmarkup_test.go`
- Modify: `internal/agent/loop.go:100-118`
- Test: `internal/agent/loop_test.go`

**Interfaces:**
- Consumes: `ToolCall{ID, Name string; Args map[string]any}`。
- Produces: `func ParseToolMarkup(content string) (calls []ToolCall, remainder string, found bool)`；`func StripToolMarkup(content string) string`。

- [ ] **Step 1: 写失败测试（单调用、多调用、参数类型）**

```go
func TestParseToolMarkupSingleInvoke(t *testing.T) {
	raw := "<｜｜DSML｜｜ calls>\n<｜｜DSML｜｜ invoke name=\"item_get\">\n" +
		"<｜｜DSML｜｜ parameter name=\"account_id\" string=\"true\">213683525</｜｜DSML｜｜ parameter>\n" +
		"<｜｜DSML｜｜ parameter name=\"item_id\" string=\"true\">1088</｜｜DSML｜｜ parameter>\n" +
		"</｜｜DSML｜｜ invoke>\n</｜｜DSML｜｜ calls>"
	calls, rest, found := ParseToolMarkup(raw)
	if !found || len(calls) != 1 || calls[0].Name != "item_get" {
		t.Fatalf("解析失败: found=%v calls=%+v", found, calls)
	}
	if calls[0].Args["account_id"] != "213683525" {
		t.Fatalf("字符串参数错误: %v", calls[0].Args)
	}
	if strings.TrimSpace(rest) != "" {
		t.Fatalf("正文应清空，实际 %q", rest)
	}
}
```

再补 `TestParseToolMarkupNestedJSONParameter`（`location` 传 JSON 对象、`price_cents` 传数字）与 `TestParseToolMarkupUnparsableKeepsFound`（未闭合时 `found=true`、`calls` 为空）。

- [ ] **Step 2: 运行确认失败**

Run: `go test ./internal/agent -run TestParseToolMarkup -count=1 -v`
Expected: FAIL，函数未定义。

- [ ] **Step 3: 实现解析器**

按 `<｜｜DSML｜｜ calls>` 起始切块；逐个 `invoke` 提取 `name`；逐个 `parameter` 提取 `name`、`string` 属性与标签内文本。`string="true"` 取值原文；否则先 `json.Unmarshal`，失败回落字符串。工具未闭合或参数非法时返回 `found=true, calls=nil`，由调用方判错。

- [ ] **Step 4: 接入循环**

`loop.go` 在 `if len(result.ToolCalls) == 0` 分支开头插入：

```go
if calls, rest, found := ParseToolMarkup(result.Content); found {
	if len(calls) == 0 {
		return "", ErrToolMarkupUnparsed
	}
	result.ToolCalls, result.Content = calls, rest
}
```

`ErrToolMarkupUnparsed` 新增为 `errors.New("模型返回的工具调用标记不完整")`。若解析成功，后续既有工具执行路径不动。

- [ ] **Step 5: 补循环集成测试**

`TestLoopExecutesParsedMarkupInsteadOfFinalAnswer`：模型第一步返回标记文本、第二步返回纯文本，断言工具被调用一次且最终答复不含 `｜DSML｜`。

- [ ] **Step 6: 运行测试**

Run: `go test ./internal/agent -count=1`
Expected: PASS。

- [ ] **Step 7: 提交**

```bash
git add internal/agent
git commit -m "fix(agent): 解析模型原生工具标记并阻止其进入正文"
```

---

### Task 7: 运营消息净化（写读双向 + 前端兜底）

**Files:**
- Create: `internal/application/opschat/sanitize.go`、`internal/application/opschat/sanitize_test.go`
- Modify: `internal/application/opschat/turns.go:355-365`（写入 Agent 回复）
- Modify: `internal/application/opschat/threads.go:220-231`（读取净化）
- Create: `frontend/app/features/ops-agent/lib/sanitize.ts`、同目录测试
- Modify: `frontend/app/features/ops-agent/components/OpsMessageList.tsx`（渲染前调用）

**Interfaces:**
- Consumes: Task 6 的 `agent.StripToolMarkup`（可复用同一正则语义，但 opschat 不得依赖 agent 包，按架构规则自持实现）。
- Produces: `func SanitizeContent(content string) string`。

- [ ] **Step 1: 写失败测试**

```go
func TestSanitizeContentStripsToolMarkup(t *testing.T) {
	raw := "已核对。\n<｜｜DSML｜｜ calls>\n<｜｜DSML｜｜ invoke name=\"item_get\">\n</｜｜DSML｜｜ invoke>\n</｜｜DSML｜｜ calls>"
	if got := SanitizeContent(raw); strings.Contains(got, "｜DSML｜") || strings.Contains(got, "invoke") {
		t.Fatalf("标记未清除: %q", got)
	}
}
```

- [ ] **Step 2: 运行确认失败**

Run: `go test ./internal/application/opschat -run TestSanitizeContentStripsToolMarkup -count=1 -v`
Expected: FAIL。

- [ ] **Step 3: 实现并接入**

`SanitizeContent`：删除 `<｜｜DSML｜｜ …>` 成对块与残留标记、删除 `<|…|>` 形态 token、把连续 3 个以上换行压成 2 个、`TrimSpace`。在 `turns.go` 落库前与 `threads.go` 的 `Messages` 映射处各调用一次（读取侧覆盖历史脏数据 id 10/32/61）。

- [ ] **Step 4: 前端兜底**

`sanitizeOpsContent` 用同一套正则，`OpsMessageList` 在 markdown 渲染前调用；补一条用例断言含标记的正文渲染后不含 `｜DSML｜`。

- [ ] **Step 5: 运行测试**

Run: `go test ./internal/application/opschat -count=1 && npm --prefix frontend run test -- --run`
Expected: PASS。

- [ ] **Step 6: 提交**

```bash
git add internal/application/opschat frontend/app/features/ops-agent
git commit -m "fix(ops): 清洗运营消息中的模型工具标记"
```

---

### Task 8: 全量门禁与回归

**Files:** 无新增。

- [ ] **Step 1: 后端门禁**

```bash
make check
```

Expected: 全绿；`go fmt` 未改动任何文件（`git status` 复核）。

- [ ] **Step 2: 前端门禁**

```bash
go run ./tools/architecturecheck
npm --prefix frontend run test:coverage
npm --prefix frontend run build
```

Expected: 架构检查通过；页面分片预算未超限（入口 100KiB）。

- [ ] **Step 3: 单点验收（只读）**

MCP 侧重连后确认 `item_publish_single` 可见；运营侧发一条「列出自动发货规则」确认 `rule_list` 被真实调用、消息正文不含标记。不执行真实发布。

- [ ] **Step 4: 提交（如有产物变更）**

```bash
git add internal/webui/static
git commit -m "build(webui): 重建前端嵌入产物"
```
