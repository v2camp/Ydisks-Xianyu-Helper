# 运营 Agent 后台对话 · Plan 1：后端共享接缝

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 抽出 MCP 与运营 Agent 共用的工具目录、按用户推送的实时事件 Hub，以及服务端 WS 多路复用接缝；不改变任何现有用户行为。

**Architecture:** 新建协议无关的 `internal/toolkit`（工具声明、入参视图、注册表），`internal/mcp` 通过类型别名与注册器接口改为它的投影；新建 `internal/realtime` 泛型事件 Hub；把 `internal/server/chat_handlers.go` 的 WebSocket 生命周期抽成可复用的 `serveUserEventStream`，先只挂聊天 provider，为运营事件留出接缝。

**Tech Stack:** Go 1.26、`github.com/coder/websocket`、`github.com/mark3labs/mcp-go`、标准库 `sync`/`context`/`encoding/json`。

---

## 范围说明：本功能拆成 3 份计划

| 计划 | 内容 | 交付物 |
|---|---|---|
| **Plan 1（本文件）** | 工具目录抽取、实时 Hub、WS 多路复用 | 现有行为不变，两个新包与新的统一 WS 端点可测试 |
| Plan 2 | 00071 迁移、按日会话内核、运营 Agent 回合、确认卡片、免授权、运营 API | 后台 Web 对话可端到端使用 |
| Plan 3 | `frontend/shared/chat`、`frontend/shared/realtime`、`features/ops-agent`、e2e | 运营页 UI 与在线聊天共享套件 |

Plan 2 与 Plan 3 在本计划执行完成后按同一格式补充；本计划不写它们的占位任务。

## 文件结构

```text
internal/toolkit/defs.go             工具声明、ArgSpec、CallIdentity、HandlerFunc、ToolDef
internal/toolkit/arguments.go        Arguments 入参视图与类型化读取
internal/toolkit/registry.go         Registrar 接口与 Registry 实现
internal/toolkit/defs_test.go        入参读取与错误分支
internal/toolkit/registry_test.go    注册、查找、排序、重复名
internal/mcp/toolkit_alias.go        对 toolkit 的类型别名与 InvalidArgument 别名
internal/mcp/registry.go             删除已迁移类型；保留 MCP 协议投影与审计
internal/mcp/errors.go               Classify 识别 toolkit.ArgumentError
internal/mcp/gate.go                 CallIdentity.Source 改为 string
internal/mcp/resources.go            审计 Source 转换
internal/mcp/tools_system.go         whoami Source 转换
internal/mcp/tools_account_register.go  注册函数改为 toolkit.Registrar
internal/mcp/tools_items_register.go    注册函数改为 toolkit.Registrar
internal/mcp/tools_orders.go            注册函数改为 toolkit.Registrar
internal/mcp/tools_ai.go                注册函数改为 toolkit.Registrar
internal/mcp/registrar_test.go          用 Registry 验证业务域工具可被非 MCP 消费方注册
internal/realtime/hub.go             泛型按用户事件 Hub
internal/realtime/hub_test.go        订阅、过滤、慢消费者、幂等取消
internal/server/user_event_stream.go 统一 WS 生命周期与多 provider 合并
internal/server/chat_handlers.go     chatWebSocket 改为调用 serveUserEventStream
internal/server/versioned_chat_task_routes.go 新增 /api/v1/events
internal/server/user_event_stream_test.go     统一端点鉴权与帧测试
```

---

### Task 1: 新建 toolkit 工具声明与注册表

**Files:**
- Create: `internal/toolkit/defs.go`
- Create: `internal/toolkit/arguments.go`
- Create: `internal/toolkit/registry.go`
- Test: `internal/toolkit/defs_test.go`
- Test: `internal/toolkit/registry_test.go`

- [ ] **Step 1: 写失败测试**

`internal/toolkit/registry_test.go`：

```go
package toolkit

import (
	"context"
	"errors"
	"testing"

	"xianyu-go/internal/capability"
)

// testHandler 是注册表测试使用的最小工具处理器。
func testHandler(context.Context, *CallIdentity, Arguments) (any, error) {
	return "ok", nil
}

// TestRegistryRegisterAndLookup 验证按名查找、排序与重复名后写覆盖。
func TestRegistryRegisterAndLookup(t *testing.T) {
	// registry 是被测注册表。
	registry := NewRegistry()
	registry.RegisterTools(
		ToolDef{Name: "b_tool", Risk: capability.RiskRead, Handler: testHandler},
		ToolDef{Name: "a_tool", Risk: capability.RiskRead, Handler: testHandler},
	)
	if names := registry.Names(); len(names) != 2 || names[0] != "a_tool" || names[1] != "b_tool" {
		t.Fatalf("工具名排序错误: %v", names)
	}
	if def, ok := registry.Lookup("a_tool"); !ok || def.Name != "a_tool" {
		t.Fatalf("按名查找失败: %+v ok=%v", def, ok)
	}
	registry.RegisterTools(ToolDef{Name: "a_tool", Risk: capability.RiskWrite, Handler: testHandler})
	if def, _ := registry.Lookup("a_tool"); def.Risk != capability.RiskWrite {
		t.Fatalf("重复注册应后写覆盖，实际=%q", def.Risk)
	}
}

// TestRegistryNilSafe 验证 nil 注册表不会 panic 且返回空结果。
func TestRegistryNilSafe(t *testing.T) {
	// registry 是未初始化的注册表指针。
	var registry *Registry
	if registry.Names() != nil || registry.Defs() != nil {
		t.Fatalf("nil 注册表应返回空结果")
	}
	if _, ok := registry.Lookup("x"); ok {
		t.Fatalf("nil 注册表不应命中")
	}
}

// TestArgumentsReadHelpers 验证类型化读取的正常与错误分支。
func TestArgumentsReadHelpers(t *testing.T) {
	// args 是覆盖全部读取方法的入参视图。
	args := Arguments{
		"text": "值", "flag": true, "count": float64(3), "page": float64(2), "page_size": float64(10),
		"items": []any{"a", "b"},
	}
	if value, err := args.String("text"); err != nil || value != "值" {
		t.Fatalf("String 失败: %q %v", value, err)
	}
	if value, err := args.Bool("flag"); err != nil || !value {
		t.Fatalf("Bool 失败: %v %v", value, err)
	}
	if value, err := args.Int("count"); err != nil || value != 3 {
		t.Fatalf("Int 失败: %d %v", value, err)
	}
	limit, offset := args.Page()
	if limit != 10 || offset != 10 {
		t.Fatalf("Page 计算错误: limit=%d offset=%d", limit, offset)
	}
	if values, err := args.StringArray("items"); err != nil || len(values) != 2 {
		t.Fatalf("StringArray 失败: %v %v", values, err)
	}
	if _, err := args.String("missing"); err == nil {
		t.Fatalf("缺失参数应返回错误")
	}
	var argErr *ArgumentError
	if _, err := args.Int("text"); !errors.As(err, &argErr) {
		t.Fatalf("类型错误应返回 ArgumentError，实际=%T", err)
	}
}
```

- [ ] **Step 2: 运行测试确认失败**

Run: `go test ./internal/toolkit -run 'TestRegistry|TestArguments' -v`

Expected: FAIL，`no Go files` 或 `undefined: NewRegistry`。

- [ ] **Step 3: 写最小实现**

`internal/toolkit/defs.go`：

```go
// Package toolkit 定义与协议无关的工具声明、入参视图与执行入口。
// MCP 与运营 Agent 共用这一份定义，避免同一动作出现两套 Schema 与 Handler。
package toolkit

import (
	"context"

	"xianyu-go/internal/capability"
)

// ArgType 是工具入参的 JSON Schema 基础类型。
type ArgType string

const (
	// ArgString 是字符串类型入参。
	ArgString ArgType = "string"
	// ArgBoolean 是布尔类型入参。
	ArgBoolean ArgType = "boolean"
	// ArgInteger 是整数类型入参。
	ArgInteger ArgType = "integer"
	// ArgNumber 是数字类型入参。
	ArgNumber ArgType = "number"
	// ArgArray 是数组类型入参，元素类型由 ArgSpec.ItemType 指定。
	ArgArray ArgType = "array"
	// ArgObject 是对象类型入参，用于键值表或命令映射。
	ArgObject ArgType = "object"
)

// ArgSpec 描述一个工具入参的名称、类型、中文说明、必填性与枚举值。
type ArgSpec struct {
	// Name 是入参 JSON 键名，使用稳定 snake_case。
	Name string
	// Type 是入参 JSON 类型。
	Type ArgType
	// Description 是给模型或 Harness 的中文业务说明。
	Description string
	// Required 表示该入参是否必填。
	Required bool
	// Enum 非空时把字符串入参限制为枚举值之一。
	Enum []string
	// ItemType 在 Type=ArgArray 时指定元素类型，默认字符串。
	ItemType ArgType
}

// CallIdentity 是调用者身份视图；MCP 与运营 Agent 共用，Source 为不透明来源标签。
type CallIdentity struct {
	// UserID 是调用者数据归属用户标识，所有工具用例都以该身份执行。
	UserID int64
	// Source 是调用来源标签，例如 persisted、environment、ops_web。
	Source string
}

// HandlerFunc 是工具业务处理器：接收调用身份与已解析入参，返回可 JSON 序列化的结果。
// 返回的错误由消费方归一为协议响应；处理器不得自行构造协议响应。
type HandlerFunc func(ctx context.Context, identity *CallIdentity, args Arguments) (any, error)

// ToolDef 是一个工具的完整注册定义。
type ToolDef struct {
	// Name 是工具名，按域前缀蛇形命名。
	Name string
	// Description 是工具的中文用途与风险说明。
	Description string
	// Destructive 为 true 时 MCP 投影会要求显式 confirm=true。
	Destructive bool
	// Risk 是该工具的危险等级；权威来源是 capability.ToolRiskTable。
	Risk capability.Risk
	// Args 是工具业务入参定义。
	Args []ArgSpec
	// Handler 是工具业务处理器。
	Handler HandlerFunc
}
```

`internal/toolkit/arguments.go`：

```go
package toolkit

const (
	// defaultPageSize 是列表工具未指定 page_size 时的默认条数。
	defaultPageSize = 20
	// maxPageSize 是列表工具单页最大条数。
	maxPageSize = 200
)

// ArgumentError 是工具入参错误，携带可直接展示的中文摘要。
type ArgumentError struct {
	// Message 是中文可操作提示，不含内部细节。
	Message string
}

// Error 实现 error 接口。
func (e *ArgumentError) Error() string {
	return e.Message
}

// InvalidArgument 构造一个工具入参错误。
func InvalidArgument(message string) *ArgumentError {
	return &ArgumentError{Message: message}
}

// Arguments 包装工具入参并提供带中文错误的类型化读取方法。
type Arguments map[string]any

// String 读取必填字符串入参；缺失或类型错误时返回中文参数错误。
func (a Arguments) String(name string) (string, error) {
	value, ok := a[name]
	if !ok {
		return "", InvalidArgument("缺少必填参数 " + name)
	}
	text, ok := value.(string)
	if !ok {
		return "", InvalidArgument("参数 " + name + " 必须是字符串")
	}
	if text == "" {
		return "", InvalidArgument("参数 " + name + " 不能为空")
	}
	return text, nil
}

// OptionalString 读取可选字符串入参；缺失时返回默认值。
func (a Arguments) OptionalString(name, fallback string) string {
	value, ok := a[name]
	if !ok {
		return fallback
	}
	text, ok := value.(string)
	if !ok {
		return fallback
	}
	return text
}

// Bool 读取必填布尔入参。
func (a Arguments) Bool(name string) (bool, error) {
	value, ok := a[name]
	if !ok {
		return false, InvalidArgument("缺少必填参数 " + name)
	}
	flag, ok := value.(bool)
	if !ok {
		return false, InvalidArgument("参数 " + name + " 必须是布尔值 true 或 false")
	}
	return flag, nil
}

// OptionalBool 读取可选布尔入参；缺失时返回默认值。
func (a Arguments) OptionalBool(name string, fallback bool) bool {
	value, ok := a[name]
	if !ok {
		return fallback
	}
	flag, ok := value.(bool)
	if !ok {
		return fallback
	}
	return flag
}

// Int 读取必填整数入参；JSON 数字以 float64 到达，拒绝非整数。
func (a Arguments) Int(name string) (int, error) {
	value, ok := a[name]
	if !ok {
		return 0, InvalidArgument("缺少必填参数 " + name)
	}
	return asInt(name, value)
}

// OptionalInt 读取可选整数入参；缺失时返回默认值。
func (a Arguments) OptionalInt(name string, fallback int) int {
	value, ok := a[name]
	if !ok {
		return fallback
	}
	number, err := asInt(name, value)
	if err != nil {
		return fallback
	}
	return number
}

// Page 从 page 与 page_size 入参归一为分页大小与偏移量；入参从 1 开始计数。
func (a Arguments) Page() (limit int, offset int) {
	size := a.OptionalInt("page_size", defaultPageSize)
	if size <= 0 {
		size = defaultPageSize
	}
	if size > maxPageSize {
		size = maxPageSize
	}
	page := a.OptionalInt("page", 1)
	if page < 1 {
		page = 1
	}
	return size, (page - 1) * size
}

// StringArray 读取字符串数组入参；非数组或元素非字符串时返回中文错误。
func (a Arguments) StringArray(name string) ([]string, error) {
	value, ok := a[name]
	if !ok {
		return nil, InvalidArgument("缺少必填参数 " + name)
	}
	raw, ok := value.([]any)
	if !ok {
		return nil, InvalidArgument("参数 " + name + " 必须是字符串数组")
	}
	items := make([]string, 0, len(raw))
	for _, element := range raw {
		text, ok := element.(string)
		if !ok {
			return nil, InvalidArgument("参数 " + name + " 的每个元素都必须是字符串")
		}
		items = append(items, text)
	}
	return items, nil
}

// OptionalStringArray 读取可选字符串数组；缺失时返回空切片。
func (a Arguments) OptionalStringArray(name string) []string {
	value, ok := a[name]
	if !ok {
		return []string{}
	}
	raw, ok := value.([]any)
	if !ok {
		return []string{}
	}
	items := make([]string, 0, len(raw))
	for _, element := range raw {
		if text, ok := element.(string); ok {
			items = append(items, text)
		}
	}
	return items
}

// asInt 把 JSON 反序列化产生的数字值安全转换为整数。
func asInt(name string, value any) (int, error) {
	number, ok := value.(float64)
	if !ok {
		return 0, InvalidArgument("参数 " + name + " 必须是整数")
	}
	truncated := int(number)
	if float64(truncated) != number {
		return 0, InvalidArgument("参数 " + name + " 必须是整数")
	}
	return truncated, nil
}
```

`internal/toolkit/registry.go`：

```go
package toolkit

import "sort"

// Registrar 是工具注册的最小接缝；MCP Endpoint 与运营 Agent Registry 都实现它。
type Registrar interface {
	// RegisterTools 批量登记工具定义；同名工具后写覆盖。
	RegisterTools(defs ...ToolDef)
}

// Registry 是按名索引的工具定义集合，供非 MCP 消费方筛选与执行。
type Registry struct {
	// defs 是按工具名索引的定义集合；首次写入时惰性初始化。
	defs map[string]ToolDef
}

// NewRegistry 构造空注册表。
func NewRegistry() *Registry {
	return &Registry{defs: make(map[string]ToolDef)}
}

// RegisterTools 批量登记工具定义；nil 注册表直接忽略。
func (r *Registry) RegisterTools(defs ...ToolDef) {
	if r == nil {
		return
	}
	if r.defs == nil {
		r.defs = make(map[string]ToolDef)
	}
	for _, def := range defs {
		if def.Name == "" {
			continue
		}
		r.defs[def.Name] = def
	}
}

// Defs 返回按工具名升序排列的定义快照。
func (r *Registry) Defs() []ToolDef {
	if r == nil || len(r.defs) == 0 {
		return nil
	}
	names := r.Names()
	defs := make([]ToolDef, 0, len(names))
	for _, name := range names {
		defs = append(defs, r.defs[name])
	}
	return defs
}

// Names 返回按字典序排列的工具名。
func (r *Registry) Names() []string {
	if r == nil || len(r.defs) == 0 {
		return nil
	}
	names := make([]string, 0, len(r.defs))
	for name := range r.defs {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// Lookup 按名查找工具定义；未登记时返回零值与 false。
func (r *Registry) Lookup(name string) (ToolDef, bool) {
	if r == nil {
		return ToolDef{}, false
	}
	def, ok := r.defs[name]
	return def, ok
}
```

- [ ] **Step 4: 运行测试确认通过**

Run: `go test ./internal/toolkit -count=1`

Expected: PASS。

- [ ] **Step 5: 提交**

```bash
git add internal/toolkit
git commit -m "refactor(toolkit): 新增与协议无关的工具声明与注册表"
```

---

### Task 2: MCP 改为 toolkit 的投影

**Files:**
- Create: `internal/mcp/toolkit_alias.go`
- Modify: `internal/mcp/registry.go`
- Modify: `internal/mcp/errors.go`
- Modify: `internal/mcp/gate.go:147`
- Modify: `internal/mcp/resources.go`（`Source` 转换）
- Modify: `internal/mcp/tools_system.go:57`
- Modify: `internal/mcp/*_test.go`（`Source: SourcePersisted` → `Source: string(SourcePersisted)`）

- [ ] **Step 1: 写失败测试**

在 `internal/mcp/toolkit_alias_test.go` 新增：

```go
package mcp

import (
	"errors"
	"testing"

	"xianyu-go/internal/toolkit"
)

// TestToolkitArgumentErrorClassified 验证 toolkit 入参错误被归一为 invalid_argument。
func TestToolkitArgumentErrorClassified(t *testing.T) {
	// class、message 是统一分类结果。
	class, message := Classify(toolkit.InvalidArgument("缺少必填参数 x"))
	if class != ClassInvalidArgument || message != "缺少必填参数 x" {
		t.Fatalf("分类结果错误: class=%q message=%q", class, message)
	}
	var target *toolkit.ArgumentError
	if !errors.As(toolkit.InvalidArgument("x"), &target) {
		t.Fatalf("ArgumentError 应可被 errors.As 命中")
	}
}
```

- [ ] **Step 2: 运行测试确认失败**

Run: `go test ./internal/mcp -run TestToolkitArgumentErrorClassified -v`

Expected: FAIL，`undefined: toolkit.ArgumentError` 在 Classify 中未识别或编译错误。

- [ ] **Step 3: 写最小实现**

`internal/mcp/toolkit_alias.go`：

```go
// toolkit_alias.go 把 MCP 工具层对共享工具目录的依赖收敛为类型别名。
// 业务工具代码继续使用原有短名，实际类型与入参错误由 internal/toolkit 提供。
package mcp

import "xianyu-go/internal/toolkit"

// 工具声明类型统一复用共享目录，避免 MCP 与运营 Agent 各自维护一份。
type (
	// ArgType 是工具入参 JSON 类型。
	ArgType = toolkit.ArgType
	// ArgSpec 是工具入参声明。
	ArgSpec = toolkit.ArgSpec
	// HandlerFunc 是工具业务处理器。
	HandlerFunc = toolkit.HandlerFunc
	// ToolDef 是工具完整定义。
	ToolDef = toolkit.ToolDef
	// Arguments 是工具入参视图。
	Arguments = toolkit.Arguments
	// CallIdentity 是调用者身份视图。
	CallIdentity = toolkit.CallIdentity
)

const (
	// ArgString 是字符串入参。
	ArgString = toolkit.ArgString
	// ArgBoolean 是布尔入参。
	ArgBoolean = toolkit.ArgBoolean
	// ArgInteger 是整数入参。
	ArgInteger = toolkit.ArgInteger
	// ArgNumber 是数字入参。
	ArgNumber = toolkit.ArgNumber
	// ArgArray 是数组入参。
	ArgArray = toolkit.ArgArray
	// ArgObject 是对象入参。
	ArgObject = toolkit.ArgObject
)

// InvalidArgument 复用共享目录的中文入参错误构造。
var InvalidArgument = toolkit.InvalidArgument
```

`internal/mcp/errors.go` 的 `Classify` 在 `ClassifiedError` 分支后新增：

```go
	// argument 是共享工具目录的入参错误，按入参类错误返回中文摘要。
	var argument *toolkit.ArgumentError
	if errors.As(err, &argument) {
		return ClassInvalidArgument, argument.Message, true
	}
```

并在 import 中增加 `"xianyu-go/internal/toolkit"`，删除原 `InvalidArgument` 函数。

`internal/mcp/registry.go`：

- 删除 `ArgType`、常量、`ArgSpec`、`HandlerFunc`、`ToolDef`、`Arguments` 及其全部方法；这些已由 toolkit 提供。
- 保留 `defaultPageSize`、`maxPageSize`、`asInt`：它们仍被 `tools_chat.go`、`tools_items_register.go`、`tools_notifications.go` 等 MCP 专属代码直接使用；不要删。
- 保留 `RegisterTools`、`ToolDefs`、`registerOne`、`invokeTool`、`writeAudit`、`propertyOption`。
- `CallIdentity` 的 `Source` 现在为 `string`；`writeAudit` 中改为 `Source: TokenSource(identity.Source)`。

`internal/mcp/gate.go:147`：

```go
identity := &CallIdentity{UserID: userID, Source: string(tokenSource)}
```

`internal/mcp/resources.go` 与 `tools_system.go` 中把 `identity.Source` 传给 `TokenSource` 字段时加显式转换：

```go
Source: TokenSource(identity.Source)
```

测试中的 `&CallIdentity{UserID: 1, Source: SourcePersisted}` 全量替换为：

```go
&CallIdentity{UserID: 1, Source: string(SourcePersisted)}
```

Run:

```bash
grep -rn "Source: SourcePersisted" internal/mcp
grep -rn "Source: SourceEnvironment" internal/mcp
```

把命中的每一处都按上面的形式加 `string(...)`。

- [ ] **Step 4: 运行 MCP 与 toolkit 测试确认通过**

Run:

```bash
go test ./internal/toolkit ./internal/mcp -count=1
```

Expected: PASS，工具名、入参错误与契约测试全部通过。

- [ ] **Step 5: 提交**

```bash
git add internal/mcp internal/toolkit
git commit -m "refactor(mcp): 改为共享工具目录的协议投影"
```

---

### Task 3: 账号域注册函数改用 Registrar

**Files:**
- Modify: `internal/mcp/tools_account_register.go`
- Test: `internal/mcp/registrar_test.go`

- [ ] **Step 1: 写失败测试**

`internal/mcp/registrar_test.go`：

```go
package mcp

import (
	"testing"

	"xianyu-go/internal/toolkit"
)

// TestAccountToolsRegisterIntoSharedRegistry 验证账号域工具可由非 MCP 注册表承载。
func TestAccountToolsRegisterIntoSharedRegistry(t *testing.T) {
	// registry 是共享工具注册表。
	registry := toolkit.NewRegistry()
	RegisterAccountTools(registry, &fakeAccountPorts{})
	// required 是运营 Agent 依赖的账号工具名。
	required := []string{"account_list", "account_get", "account_runtime_status", "account_set_status"}
	for _, name := range required {
		if _, ok := registry.Lookup(name); !ok {
			t.Fatalf("共享注册表缺少账号工具 %s，现有=%v", name, registry.Names())
		}
	}
}
```

`fakeAccountPorts` 可复用 `tools_account_test.go` 中的假端口；若该类型在该文件已定义，直接使用。

- [ ] **Step 2: 运行测试确认失败**

Run: `go test ./internal/mcp -run TestAccountToolsRegisterIntoSharedRegistry -v`

Expected: FAIL，`undefined: RegisterAccountTools`。

- [ ] **Step 3: 写最小实现**

`internal/mcp/tools_account_register.go` 做以下机械替换：

```go
// 原方法保留为兼容包装。
func (e *Endpoint) RegisterAccountTools(p capability.AccountPorts) {
	RegisterAccountTools(e, p)
}

// RegisterAccountTools 把账号域工具登记到任意注册器；MCP 与运营 Agent 共用。
func RegisterAccountTools(r toolkit.Registrar, p capability.AccountPorts) {
	if p == nil {
		return
	}
	// accountID 是所有账号级工具共用的必填账号参数定义。
	accountID := ArgSpec{Name: "account_id", Type: ArgString, Required: true,
		Description: "目标闲鱼账号标识（cookie_id）。"}
	registerAccountListTools(r, p, accountID)
	registerAccountSettingTools(r, p, accountID)
	registerAccountComprehensiveTools(r, p, accountID)
	registerAccountRuntimeTools(r, p, accountID)
	registerAccountTaskTools(r, p, accountID)
}
```

其余 `func (e *Endpoint) registerAccountXxxTools(...)` 改为 `func registerAccountXxxTools(r toolkit.Registrar, ...)`，函数体内所有 `e.RegisterTools(` 改为 `r.RegisterTools(`。

- [ ] **Step 4: 运行测试确认通过**

Run: `go test ./internal/mcp -run 'TestAccount|TestAccountToolsRegisterIntoSharedRegistry' -count=1`

Expected: PASS。

- [ ] **Step 5: 提交**

```bash
git add internal/mcp/tools_account_register.go internal/mcp/registrar_test.go
git commit -m "refactor(mcp): 账号工具注册改为共享注册器"
```

---

### Task 4: 商品域注册函数改用 Registrar

**Files:**
- Modify: `internal/mcp/tools_items_register.go`
- Test: `internal/mcp/registrar_test.go`

- [ ] **Step 1: 写失败测试**

在 `registrar_test.go` 新增：

```go
// TestItemToolsRegisterIntoSharedRegistry 验证商品域工具可由非 MCP 注册表承载。
func TestItemToolsRegisterIntoSharedRegistry(t *testing.T) {
	registry := toolkit.NewRegistry()
	RegisterItemTools(registry, &fakeAccountPorts{}, &fakeItemPorts{})
	required := []string{"item_list", "item_get", "item_publish_single", "item_update"}
	for _, name := range required {
		if _, ok := registry.Lookup(name); !ok {
			t.Fatalf("共享注册表缺少商品工具 %s，现有=%v", name, registry.Names())
		}
	}
}
```

`fakeItemPorts` 复用 `tools_items_test.go` 中的假端口。

- [ ] **Step 2: 运行测试确认失败**

Run: `go test ./internal/mcp -run TestItemToolsRegisterIntoSharedRegistry -v`

Expected: FAIL，`undefined: RegisterItemTools`。

- [ ] **Step 3: 写最小实现**

`internal/mcp/tools_items_register.go` 做与账号域相同的机械替换：

```go
func (e *Endpoint) RegisterItemTools(accounts capability.AccountPorts, items capability.ItemPorts) {
	RegisterItemTools(e, accounts, items)
}

func RegisterItemTools(r toolkit.Registrar, accounts capability.AccountPorts, items capability.ItemPorts) {
	if items == nil {
		return
	}
	// requireAccount 是本地商品写入前统一的归属复核闭包。
	requireAccount := func(ctx context.Context, identity *CallIdentity, cookieID string) error {
		if accounts == nil {
			return Fail(ClassInternal, "账号归属校验未装配", nil)
		}
		return accounts.RequireOwnership(ctx, identity.UserID, cookieID)
	}
	// accountArg 是商品工具通用的账号参数。
	accountArg := ArgSpec{Name: "account_id", Type: ArgString, Required: true, Description: "归属账号标识。"}
	registerItemCatalogReadTools(r, items, accountArg)
	registerItemCatalogWriteTools(r, items, accountArg, requireAccount)
	registerItemSyncTools(r, items, accountArg)
	registerItemPublishTools(r, items, accountArg, requireAccount)
	registerItemBatchTools(r, items)
}
```

把 `registerItemXxxTools` 的接收者 `(e *Endpoint)` 改为 `(r toolkit.Registrar)`，函数体内 `e.RegisterTools(` 改为 `r.RegisterTools(`。

- [ ] **Step 4: 运行测试确认通过**

Run: `go test ./internal/mcp -run 'TestItem|TestItemToolsRegisterIntoSharedRegistry' -count=1`

Expected: PASS。

- [ ] **Step 5: 提交**

```bash
git add internal/mcp/tools_items_register.go internal/mcp/registrar_test.go
git commit -m "refactor(mcp): 商品工具注册改为共享注册器"
```

---

### Task 5: 订单、分析与异常域注册函数改用 Registrar

**Files:**
- Modify: `internal/mcp/tools_orders.go`
- Test: `internal/mcp/registrar_test.go`

- [ ] **Step 1: 写失败测试**

在 `registrar_test.go` 新增：

```go
// TestOrderToolsRegisterIntoSharedRegistry 验证订单、分析与异常域工具可共享注册。
func TestOrderToolsRegisterIntoSharedRegistry(t *testing.T) {
	registry := toolkit.NewRegistry()
	RegisterOrderTools(registry, &fakeOrderPorts{}, &fakeAnalyticsPorts{}, &fakeIssuePorts{})
	required := []string{"order_list", "order_get", "order_refresh_single", "analytics_dashboard", "issue_list"}
	for _, name := range required {
		if _, ok := registry.Lookup(name); !ok {
			t.Fatalf("共享注册表缺少订单工具 %s，现有=%v", name, registry.Names())
		}
	}
}
```

假端口类型复用 `tools_orders_test.go`。

- [ ] **Step 2: 运行测试确认失败**

Run: `go test ./internal/mcp -run TestOrderToolsRegisterIntoSharedRegistry -v`

Expected: FAIL，`undefined: RegisterOrderTools`。

- [ ] **Step 3: 写最小实现**

`internal/mcp/tools_orders.go`：

```go
func (e *Endpoint) RegisterOrderTools(orders capability.OrderPorts, analytics capability.AnalyticsPorts, issues capability.IssuePorts) {
	RegisterOrderTools(e, orders, analytics, issues)
}

func RegisterOrderTools(r toolkit.Registrar, orders capability.OrderPorts, analytics capability.AnalyticsPorts, issues capability.IssuePorts) {
	if orders != nil {
		registerOrderTools(r, orders)
	}
	if analytics != nil {
		registerAnalyticsTools(r, analytics)
	}
	if issues != nil {
		registerIssueTools(r, issues)
	}
}
```

把所有 `registerOrderXxxTools`、`registerAnalyticsTools`、`registerIssueTools` 的接收者改为 `(r toolkit.Registrar)`，函数体内 `e.RegisterTools(` 改为 `r.RegisterTools(`。

- [ ] **Step 4: 运行测试确认通过**

Run: `go test ./internal/mcp -run 'TestOrder|TestAnalytics|TestIssue|TestOrderToolsRegisterIntoSharedRegistry' -count=1`

Expected: PASS。

- [ ] **Step 5: 提交**

```bash
git add internal/mcp/tools_orders.go internal/mcp/registrar_test.go
git commit -m "refactor(mcp): 订单与分析工具注册改为共享注册器"
```

---

### Task 6: AI 设置域注册函数改用 Registrar

**Files:**
- Modify: `internal/mcp/tools_ai.go`
- Test: `internal/mcp/registrar_test.go`

- [ ] **Step 1: 写失败测试**

在 `registrar_test.go` 新增：

```go
// TestAIToolsRegisterIntoSharedRegistry 验证 AI 回复设置工具可共享注册。
func TestAIToolsRegisterIntoSharedRegistry(t *testing.T) {
	registry := toolkit.NewRegistry()
	RegisterAITools(registry, &fakeSettingsPorts{})
	required := []string{"ai_reply_list", "ai_reply_get", "ai_reply_set"}
	for _, name := range required {
		if _, ok := registry.Lookup(name); !ok {
			t.Fatalf("共享注册表缺少 AI 工具 %s，现有=%v", name, registry.Names())
		}
	}
}
```

假端口类型复用 `tools_settings_test.go`。

- [ ] **Step 2: 运行测试确认失败**

Run: `go test ./internal/mcp -run TestAIToolsRegisterIntoSharedRegistry -v`

Expected: FAIL，`undefined: RegisterAITools`。

- [ ] **Step 3: 写最小实现**

`internal/mcp/tools_ai.go`：

```go
func (e *Endpoint) RegisterAITools(p capability.SettingsPorts) {
	RegisterAITools(e, p)
}

func RegisterAITools(r toolkit.Registrar, p capability.SettingsPorts) {
	if p == nil {
		return
	}
	r.RegisterTools(
		// 原有工具定义整体保留，仅把 e.RegisterTools 改为 r.RegisterTools。
	)
}
```

保留原有工具定义与处理器，只改注册入口与接收者。

- [ ] **Step 4: 运行测试确认通过**

Run: `go test ./internal/mcp -run 'TestAI|TestAIToolsRegisterIntoSharedRegistry' -count=1`

Expected: PASS。

- [ ] **Step 5: 提交**

```bash
git add internal/mcp/tools_ai.go internal/mcp/registrar_test.go
git commit -m "refactor(mcp): AI 设置工具注册改为共享注册器"
```

---

### Task 7: 新增按用户事件 Hub

**Files:**
- Create: `internal/realtime/hub.go`
- Test: `internal/realtime/hub_test.go`

- [ ] **Step 1: 写失败测试**

`internal/realtime/hub_test.go`：

```go
package realtime

import (
	"testing"
	"time"
)

// TestHubFiltersByUser 验证只向目标用户投递事件。
func TestHubFiltersByUser(t *testing.T) {
	hub := NewHub[string]()
	defer hub.Close()
	first, cancelFirst, err := hub.Subscribe(7)
	if err != nil {
		t.Fatalf("订阅失败: %v", err)
	}
	defer cancelFirst()
	second, cancelSecond, err := hub.Subscribe(8)
	if err != nil {
		t.Fatalf("订阅失败: %v", err)
	}
	defer cancelSecond()
	hub.Publish(7, "hello")
	select {
	case event := <-first:
		if event != "hello" {
			t.Fatalf("事件内容错误: %q", event)
		}
	case <-time.After(time.Second):
		t.Fatalf("目标用户未收到事件")
	}
	select {
	case event := <-second:
		t.Fatalf("非目标用户不应收到事件: %q", event)
	case <-time.After(50 * time.Millisecond):
	}
}

// TestHubSlowSubscriberDropped 验证慢消费者被移除而不阻塞发布者。
func TestHubSlowSubscriberDropped(t *testing.T) {
	hub := NewHub[int]()
	defer hub.Close()
	events, cancel, err := hub.Subscribe(1)
	if err != nil {
		t.Fatalf("订阅失败: %v", err)
	}
	defer cancel()
	for index := 0; index <= subscriberBuffer; index++ {
		hub.Publish(1, index)
	}
	select {
	case _, ok := <-events:
		if ok {
			// 通道已被关闭前可能先读到缓冲事件，继续读到关闭为止。
			for range events {
			}
		}
	case <-time.After(time.Second):
		t.Fatalf("慢消费者未被移除")
	}
}

// TestHubCancelIdempotent 验证重复取消不 panic。
func TestHubCancelIdempotent(t *testing.T) {
	hub := NewHub[int]()
	_, cancel, err := hub.Subscribe(1)
	if err != nil {
		t.Fatalf("订阅失败: %v", err)
	}
	cancel()
	cancel()
}
```

- [ ] **Step 2: 运行测试确认失败**

Run: `go test ./internal/realtime -run TestHub -v`

Expected: FAIL，`undefined: NewHub`。

- [ ] **Step 3: 写最小实现**

`internal/realtime/hub.go`：

```go
// Package realtime 提供按用户隔离的进程内事件 Hub。
// 消费方各自实例化 Hub[T]，避免不同领域的事件类型互相污染。
package realtime

import (
	"errors"
	"sync"
)

// ErrHubClosed 表示 Hub 已关闭，不能再订阅或发布。
var ErrHubClosed = errors.New("实时事件 Hub 已关闭")

// subscriberBuffer 是单个订阅者的有界队列长度；写满即判定为慢消费者并移除。
const subscriberBuffer = 128

// subscriber 是一个用户的订阅句柄。
type subscriber[T any] struct {
	// events 是向订阅者发送的有界事件队列。
	events chan T
}

// Hub 是按用户隔离的泛型事件 Hub；零值不可用，必须用 NewHub 构造。
// 并发约束：mu 只保护 subscribers 与 closed；发布时持锁仅做非阻塞入队。
type Hub[T any] struct {
	// mu 保护 subscribers 与 closed。
	mu sync.Mutex
	// subscribers 是用户标识到该用户全部订阅的映射。
	subscribers map[int64]map[uint64]*subscriber[T]
	// nextID 是订阅句柄的自增标识。
	nextID uint64
	// closed 表示 Hub 已关闭。
	closed bool
}

// NewHub 构造一个可用的 Hub。
func NewHub[T any]() *Hub[T] {
	return &Hub[T]{subscribers: make(map[int64]map[uint64]*subscriber[T])}
}

// Subscribe 为指定用户创建订阅，返回只读事件通道与幂等取消函数。
func (h *Hub[T]) Subscribe(userID int64) (<-chan T, func(), error) {
	if h == nil {
		return nil, nil, ErrHubClosed
	}
	if userID <= 0 {
		return nil, nil, errors.New("实时事件订阅缺少用户标识")
	}
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return nil, nil, ErrHubClosed
	}
	h.nextID++
	id := h.nextID
	sub := &subscriber[T]{events: make(chan T, subscriberBuffer)}
	if h.subscribers[userID] == nil {
		h.subscribers[userID] = make(map[uint64]*subscriber[T])
	}
	h.subscribers[userID][id] = sub
	h.mu.Unlock()
	var once sync.Once
	cancel := func() {
		once.Do(func() {
			h.mu.Lock()
			if group, ok := h.subscribers[userID]; ok {
				if current, ok := group[id]; ok {
					delete(group, id)
					close(current.events)
				}
				if len(group) == 0 {
					delete(h.subscribers, userID)
				}
			}
			h.mu.Unlock()
		})
	}
	return sub.events, cancel, nil
}

// Publish 向指定用户的全部订阅非阻塞投递事件；写满的订阅被移除并关闭。
func (h *Hub[T]) Publish(userID int64, event T) {
	if h == nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return
	}
	group, ok := h.subscribers[userID]
	if !ok {
		return
	}
	for id, sub := range group {
		select {
		case sub.events <- event:
		default:
			delete(group, id)
			close(sub.events)
		}
	}
	if len(group) == 0 {
		delete(h.subscribers, userID)
	}
}

// Close 关闭全部订阅并拒绝后续订阅与发布；可重复调用。
func (h *Hub[T]) Close() {
	if h == nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return
	}
	h.closed = true
	for userID, group := range h.subscribers {
		for id, sub := range group {
			delete(group, id)
			close(sub.events)
		}
		delete(h.subscribers, userID)
	}
}
```

- [ ] **Step 4: 运行测试确认通过**

Run: `go test ./internal/realtime -count=1`

Expected: PASS。

- [ ] **Step 5: 提交**

```bash
git add internal/realtime
git commit -m "feat(realtime): 新增按用户隔离的事件 Hub"
```

---

### Task 8: 服务端 WS 生命周期抽成多路复用

**Files:**
- Create: `internal/server/user_event_stream.go`
- Modify: `internal/server/chat_handlers.go:455-585`（`chatWebSocket`）
- Modify: `internal/server/versioned_chat_task_routes.go:23`
- Modify: `api/openapi.yaml`
- Modify: `frontend/shared/api-contract/generated/schema.ts`（生成文件）
- Test: `internal/server/user_event_stream_test.go`

- [ ] **Step 1: 写失败测试**

`internal/server/user_event_stream_test.go` 新增一个最小契约测试：使用现有 `newTestServerWithChat` / `testChatDomain` / `loginHelper`，登录后连接 `/api/v1/events`，收到 `ready` 帧；记录一条聊天入站消息后断言收到统一帧。

```go
package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"xianyu-go/internal/chat"
)

// TestUserEventStreamWritesChatFrames 验证统一 WS 端点复用聊天订阅并写出事件帧。
func TestUserEventStreamWritesChatFrames(t *testing.T) {
	// srv、cleanup 是带聊天域事件的测试服务器。
	srv, _, cleanup := newTestServerWithChat(t)
	defer cleanup()
	// service 是测试聊天域服务，用于投递实时事件。
	service := testChatDomain(srv)
	// handler 是完整路由。
	handler := srv.Router()
	// cookie 是管理员登录凭证。
	cookie := loginHelper(t, handler)
	// httpServer 是测试 HTTP 服务。
	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()
	// header 携带登录 Cookie。
	header := make(http.Header)
	header.Set("Cookie", cookie.String())
	// ctx、cancel 限制本次连接测试的总时长。
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	// conn 是连接统一事件流的 WebSocket。
	conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(httpServer.URL, "http")+"/api/v1/events", &websocket.DialOptions{HTTPHeader: header})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(websocket.StatusNormalClosure, "") }()
	// ready 是握手后的首帧。
	var ready map[string]any
	if err := wsjson.Read(ctx, conn, &ready); err != nil || ready["type"] != "ready" {
		t.Fatalf("ready=%+v err=%v", ready, err)
	}
	if _, _, err := service.RecordIncoming(ctx, chat.Incoming{
		AccountID: "acc1", ChatID: "chat-live", BuyerID: "buyer", BuyerName: "实时买家",
		Text: "实时消息", Raw: map[string]any{"messageId": "live-1"},
	}); err != nil {
		t.Fatal(err)
	}
	// event 是统一端点写出的聊天事件帧。
	var event map[string]any
	if err := wsjson.Read(ctx, conn, &event); err != nil || event["type"] != "message.created" {
		t.Fatalf("event=%+v err=%v", event, err)
	}
}
```

- [ ] **Step 2: 运行测试确认失败**

Run: `go test ./internal/server -run TestUserEventStreamWritesChatFrames -v`

Expected: FAIL，`/api/v1/events` 404。

- [ ] **Step 3: 写最小实现**

`internal/server/user_event_stream.go`：

```go
// user_event_stream.go 提供登录用户 WebSocket 的统一生命周期：
// 会话校验、读循环、空闲授权检查、provider 帧合并与清理。
// 聊天与运营 Agent 只实现自己的 userEventProvider，不复制连接管理逻辑。
package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	accountapp "xianyu-go/internal/application/account"
	"xianyu-go/internal/auth"
)

// userEventProvider 是统一 WS 的事件来源；实现方负责把领域事件编码为原始 JSON 帧。
type userEventProvider interface {
	// Subscribe 按用户订阅并返回帧通道与幂等取消函数。
	Subscribe(ctx context.Context, userID int64) (<-chan json.RawMessage, func(), error)
}

// serveUserEventStream 处理一个已登录用户的 WebSocket，合并多个 provider 的帧。
func (s *Server) serveUserEventStream(w http.ResponseWriter, r *http.Request, providers ...userEventProvider) {
	sess := auth.SessionFromContext(r.Context())
	sessionCookie, cookieErr := r.Cookie(auth.CookieName)
	if cookieErr != nil || strings.TrimSpace(sessionCookie.Value) == "" {
		writeErr(w, http.StatusUnauthorized, "管理会话已失效")
		return
	}
	sessionID := sessionCookie.Value
	validateSession := func(parent context.Context) error {
		checkCtx, checkCancel := context.WithTimeout(parent, 3*time.Second)
		defer checkCancel()
		return s.authenticationApplication().ValidateSession(checkCtx, sessionID, sess.UserID)
	}
	if validationErr := validateSession(r.Context()); validationErr != nil {
		writeErr(w, http.StatusUnauthorized, "管理会话已失效")
		return
	}
	// subscriptions 保存全部 provider 的帧通道与取消函数。
	subscriptions := make([]<-chan json.RawMessage, 0, len(providers))
	unsubscribes := make([]func(), 0, len(providers))
	for _, provider := range providers {
		if provider == nil {
			continue
		}
		frames, unsubscribe, err := provider.Subscribe(r.Context(), sess.UserID)
		if err != nil {
			for _, stop := range unsubscribes {
				stop()
			}
			writeErr(w, http.StatusServiceUnavailable, "实时事件服务未启用")
			return
		}
		subscriptions = append(subscriptions, frames)
		unsubscribes = append(unsubscribes, unsubscribe)
	}
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{CompressionMode: websocket.CompressionContextTakeover})
	if err != nil {
		for _, stop := range unsubscribes {
			stop()
		}
		return
	}
	ctx, cancel := context.WithCancel(r.Context())
	conn.SetReadLimit(8 << 10)
	// readerWG 等待读取协程退出。
	var readerWG sync.WaitGroup
	readerWG.Add(1)
	go func() {
		defer readerWG.Done()
		for {
			if _, _, readErr := conn.Read(ctx); readErr != nil {
				cancel()
				return
			}
		}
	}()
	// merged 是全部 provider 帧的单一消费通道；forwardWG 等待全部转发协程退出。
	merged := make(chan json.RawMessage, 128)
	var forwardWG sync.WaitGroup
	for _, frames := range subscriptions {
		forwardWG.Add(1)
		go func(frames <-chan json.RawMessage) {
			defer forwardWG.Done()
			for {
				select {
				case <-ctx.Done():
					return
				case frame, ok := <-frames:
					if !ok {
						return
					}
					select {
					case merged <- frame:
					case <-ctx.Done():
						return
					}
				}
			}
		}(frames)
	}
	// mergedDone 在全部转发协程退出且 merged 关闭后关闭。
	mergedDone := make(chan struct{})
	go func() {
		defer close(mergedDone)
		forwardWG.Wait()
		close(merged)
	}()
	cleanup := func() {
		cancel()
		_ = conn.Close(websocket.StatusNormalClosure, "")
		readerWG.Wait()
		forwardWG.Wait()
		<-mergedDone
		for _, stop := range unsubscribes {
			stop()
		}
	}
	defer cleanup()
	if validationErr := validateSession(ctx); validationErr != nil {
		closeInvalidSession(conn, validationErr)
		return
	}
	if err := wsjson.Write(ctx, conn, map[string]any{"type": "ready", "at": time.Now().UTC().UnixMilli()}); err != nil {
		return
	}
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if validationErr := validateSession(ctx); validationErr != nil {
				closeInvalidSession(conn, validationErr)
				return
			}
		case frame, ok := <-merged:
			if !ok {
				return
			}
			if validationErr := validateSession(ctx); validationErr != nil {
				closeInvalidSession(conn, validationErr)
				return
			}
			if err := conn.Write(ctx, websocket.MessageText, frame); err != nil {
				return
			}
		}
	}
}

// closeInvalidSession 按会话失效类型关闭 WebSocket。
func closeInvalidSession(conn *websocket.Conn, err error) {
	if errors.Is(err, accountapp.ErrSessionInvalid) {
		_ = conn.Close(websocket.StatusPolicyViolation, "session_invalid")
		return
	}
	_ = conn.Close(websocket.StatusInternalError, "session_validation_failed")
}
```

`internal/server/chat_handlers.go` 的 `chatWebSocket` 改为：

```go
func (s *Server) chatWebSocket(w http.ResponseWriter, r *http.Request) {
	s.serveUserEventStream(w, r, s.chatEventProvider())
}
```

并将原有 ~130 行连接管理代码删除。

`internal/server/versioned_chat_task_routes.go` 新增：

```go
r.Get("/api/v1/events", s.userEventStream)
```

并实现：

```go
func (s *Server) userEventStream(w http.ResponseWriter, r *http.Request) {
	s.serveUserEventStream(w, r, s.chatEventProvider())
}
```

`chatEventProvider` 是 `userEventProvider` 的聊天实现，放在 `user_event_stream.go` 末尾：

```go
// chatEventProvider 把聊天应用事件编码为统一 WS 帧，并保留账号归属过滤。
type chatEventProvider struct {
	// server 是聊天应用服务与归属校验能力的持有者。
	server *Server
}

// Subscribe 订阅当前用户的聊天事件并逐帧编码；取消函数等待转发协程退出。
func (p chatEventProvider) Subscribe(ctx context.Context, userID int64) (<-chan json.RawMessage, func(), error) {
	events, unsubscribe, err := p.server.chatApplication().Subscribe(ctx, userID)
	if err != nil {
		return nil, nil, err
	}
	forwardCtx, cancelForward := context.WithCancel(ctx)
	output := make(chan json.RawMessage, 128)
	done := make(chan struct{})
	var once sync.Once
	stop := func() {
		once.Do(func() {
			cancelForward()
			unsubscribe()
		})
		<-done
	}
	go func() {
		defer close(done)
		defer close(output)
		for {
			select {
			case <-forwardCtx.Done():
				return
			case event, ok := <-events:
				if !ok {
					return
				}
				// accountID、consistent 保存事件关联账号与消息/会话一致性。
				accountID, consistent := chatEventAccountID(event)
				if !consistent {
					continue
				}
				if accountID != "" {
					owned, ownershipErr := p.server.chatApplication().OwnsAccount(forwardCtx, userID, accountID)
					if ownershipErr != nil || !owned {
						continue
					}
				}
				encoded, marshalErr := json.Marshal(newChatEventDTOFromApplication(event))
				if marshalErr != nil {
					continue
				}
				select {
				case output <- encoded:
				case <-forwardCtx.Done():
					return
				}
			}
		}
	}()
	return output, stop, nil
}

// chatEventAccountID 提取事件关联账号；消息与会话账号不一致时返回 consistent=false。
func chatEventAccountID(event chatapp.Event) (string, bool) {
	accountID := ""
	if event.Message != nil {
		accountID = event.Message.AccountID
	}
	if event.Session != nil {
		if accountID != "" && event.Session.AccountID != "" && accountID != event.Session.AccountID {
			return "", false
		}
		if accountID == "" {
			accountID = event.Session.AccountID
		}
	}
	return accountID, true
}
```

- [ ] **Step 3b: 登记 OpenAPI 并重生成前端类型**

在 `api/openapi.yaml` 的 `"/api/v1/chat/ws"` 之前新增：

```yaml
  "/api/v1/events":
    get:
      operationId: getApiV1Events
      summary: getApiV1Events
      security: [{cookieAuth: []}]
      x-contract-success-exception:
        kind: websocket
      x-websocket-message-schema:
        $ref: '#/components/schemas/ChatWebSocketEvent'
      responses:
        '101':
          description: WebSocket 握手成功
        '401':
          description: 统一错误响应
          content:
            application/json:
              schema:
                $ref: '#/components/schemas/ErrorResponse'
        '503':
          description: 实时事件服务未启用
          content:
            application/json:
              schema:
                $ref: '#/components/schemas/ErrorResponse'
```

Run:

```bash
npm --prefix frontend run api:generate
npm --prefix frontend run api:check
go test ./internal/server -run TestOpenAPIRoutesMatchRouter -count=1
```

Expected: 生成类型更新、契约检查通过、路由双向覆盖通过。

- [ ] **Step 4: 运行服务端测试确认通过**

Run:

```bash
go test ./internal/server -run 'TestChat|TestUserEventStream' -count=1
```

Expected: PASS；现有聊天 WS 契约测试与新增统一端点测试都通过。

- [ ] **Step 5: 提交**

```bash
git add internal/server/user_event_stream.go internal/server/chat_handlers.go internal/server/versioned_chat_task_routes.go internal/server/user_event_stream_test.go
git commit -m "refactor(server): 统一用户 WebSocket 事件流"
```

---

### Task 9: 全量门禁与文档登记

**Files:**
- Modify: `docs/architecture/dependency-rules.md`
- Modify: `docs/SDD.md`（索引新增本计划）

- [ ] **Step 1: 更新架构依赖规则**

在 `docs/architecture/dependency-rules.md` 的 `3.7 internal/mcp` 允许列表中加入 `internal/toolkit`，并新增两节：

```markdown
### 3.10 `internal/toolkit`（协议无关工具目录）

`internal/toolkit` 定义工具声明、入参视图与注册表，供 `internal/mcp` 与运营 Agent 共用。

允许：

- 依赖标准库；
- 依赖 `internal/capability` 的危险等级类型与能力声明。

禁止：

- 导入任何传输层、`internal/db`、`internal/xianyu`、`internal/browser`、`internal/automation`、`internal/engine`、`internal/adapter`、`internal/composition`；
- 在包内执行工具或直接触达业务数据。

### 3.11 `internal/realtime`（按用户事件 Hub）

`internal/realtime` 只提供进程内按用户隔离的事件订阅与发布，不定义业务事件。

允许：

- 依赖标准库。

禁止：

- 导入任何业务、传输、存储或装配包；
- 持有领域模型或决定事件语义。
```

- [ ] **Step 2: 运行本机门禁**

```bash
bash scripts/guard-local-dev-env.sh
go vet ./...
go test ./... -count=1
go run ./tools/architecturecheck
go run ./tools/commentlint -mode check -root .
```

Expected: 全部成功；若 `architecturecheck` 报新包依赖问题，按错误提示调整 import，不得加白名单。

- [ ] **Step 3: 确认计划文档已登记**

Run:

```bash
grep -n "2026-12-06-ops-agent-chat-backend-foundation-plan" docs/SDD.md
```

Expected: 命中一行；本计划提交时已登记，无需重复添加。若未命中，按表中现有格式补登记。

- [ ] **Step 4: 提交**

```bash
git add docs/architecture/dependency-rules.md docs/SDD.md
git commit -m "docs(sdd): 登记运营 Agent 后端共享接缝计划"
```

---

## 自审清单

- [ ] 规格第 4 节「工具目录」「实时推送」在本计划有对应任务：Task 1-6、Task 7-8。
- [ ] 规格第 7.1 节「Handler 不依赖 mcp-go」由 Task 1-2 保证：`ToolDef.Handler` 在 toolkit 中只依赖 `context` 与 `capability`。
- [ ] 规格第 6.5 节「一个 WebSocket、多路 provider」由 Task 8 保证。
- [ ] 无 TBD/TODO；每个代码步骤都有可执行代码或明确的机械替换规则。
- [ ] 类型一致性：Task 1 定义的 `Registrar`、`Registry`、`Arguments`、`CallIdentity` 在 Task 2-8 中名称与签名一致。
- [ ] 未提前实现 Plan 2/Plan 3 的会话表、运营 API、前端页面。

## 后续计划

- **Plan 2**：00071 迁移、按日线程与消息、运营 Agent 回合、确认卡片、免授权、运营 API 与 WS provider。
- **Plan 3**：`frontend/shared/chat`、`frontend/shared/realtime`、`features/ops-agent`、e2e 与 UI 门禁。
