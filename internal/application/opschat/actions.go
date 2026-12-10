// actions.go 定义运营写动作的模型、端口、错误与展示摘要。
package opschat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"xianyu-go/internal/capability"
)

// AutoApproveSettingKey 是运营 Agent 免授权开关的用户设置键。
const AutoApproveSettingKey = "ops.auto_approve"

const (
	// pendingActionTTL 是待确认动作的有效期。
	pendingActionTTL = 10 * time.Minute
	// actionExecutionTimeout 是单次动作执行上限。
	actionExecutionTimeout = 60 * time.Second
	// maxActionArgumentsBytes 是动作参数 JSON 上限。
	maxActionArgumentsBytes = 16 * 1024
	// maxActionSummaryRunes 是动作摘要字符上限。
	maxActionSummaryRunes = 200
	// maxActionResultRunes 是结果摘要字符上限。
	maxActionResultRunes = 500
)

// 动作状态取值。
const (
	// PendingActionPending 表示等待管理员确认。
	PendingActionPending = "pending"
	// PendingActionConfirmed 表示已抢占并准备执行。
	PendingActionConfirmed = "confirmed"
	// PendingActionCancelled 表示管理员已取消。
	PendingActionCancelled = "cancelled"
	// PendingActionExpired 表示已过期。
	PendingActionExpired = "expired"
	// PendingActionSucceeded 表示执行成功。
	PendingActionSucceeded = "succeeded"
	// PendingActionFailed 表示执行失败或未获授权。
	PendingActionFailed = "failed"
)

// 审计决策取值。
const (
	// ActionDecisionAutoApproved 表示免授权自动批准。
	ActionDecisionAutoApproved = "auto_approved"
	// ActionDecisionConfirmed 表示管理员手动确认。
	ActionDecisionConfirmed = "confirmed"
	// ActionDecisionDenied 表示拒绝、取消或过期。
	ActionDecisionDenied = "denied"
)

var (
	// ErrPendingActionNotFound 表示动作不存在或不属于当前用户。
	ErrPendingActionNotFound = errors.New("待确认动作不存在")
	// ErrPendingActionExpired 表示动作已过期。
	ErrPendingActionExpired = errors.New("待确认动作已过期")
	// ErrPendingActionResolved 表示动作已处理。
	ErrPendingActionResolved = errors.New("待确认动作已处理")
	// ErrActionNotAllowed 表示工具不在运营写白名单。
	ErrActionNotAllowed = errors.New("动作不在运营 Agent 允许范围")
	// ErrActionDenied 表示策略拒绝。
	ErrActionDenied = errors.New("动作未获授权")
	// ErrInvalidActionArguments 表示动作参数无法保存或超过上限。
	ErrInvalidActionArguments = errors.New("动作参数无效")
	// ErrActionUnavailable 表示动作执行未装配。
	ErrActionUnavailable = errors.New("动作执行未装配")
)

// WriteToolNames 是运营 Agent 可通过提议执行的写工具白名单。
// 自动化规则只开放创建与更新；删除仍由管理员在 Web 端完成，避免模型一步毁掉规则。
var WriteToolNames = []string{
	"item_publish_single", "item_update", "item_delete",
	"ai_reply_set",
	"account_set_status", "account_set_pause",
	"account_restart", "account_refresh_profile",
	"rule_create", "rule_update",
}

// WriteToolAllowed 报告工具是否在运营写白名单内。
func WriteToolAllowed(name string) bool {
	// tool 是当前遍历的白名单工具名。
	for _, tool := range WriteToolNames {
		if tool == name {
			return true
		}
	}
	return false
}

// PendingAction 是待确认动作应用模型。
type PendingAction struct {
	// ID 是动作主键。
	ID int64
	// UserID 是动作所属管理员。
	UserID int64
	// ThreadID 是动作所属线程。
	ThreadID int64
	// ToolName 是待执行工具名。
	ToolName string
	// ArgumentsJSON 是严格校验后的参数 JSON。
	ArgumentsJSON string
	// Summary 是可展示的参数摘要。
	Summary string
	// Risk 是危险等级。
	Risk capability.Risk
	// Status 是动作状态。
	Status string
	// ResultSummary 是执行结果摘要。
	ResultSummary string
	// CreatedAt 是创建时间（Unix 毫秒）。
	CreatedAt int64
	// ExpiresAt 是过期时间（Unix 毫秒）。
	ExpiresAt int64
	// ResolvedAt 是处理时间（Unix 毫秒）。
	ResolvedAt int64
}

// ActionAudit 是一条动作审计。
type ActionAudit struct {
	// UserID 是动作所属管理员。
	UserID int64
	// ThreadID 是动作所属线程。
	ThreadID int64
	// PendingActionID 是关联动作主键。
	PendingActionID int64
	// ToolName 是工具名。
	ToolName string
	// ArgumentsJSON 是脱敏后的参数 JSON。
	ArgumentsJSON string
	// Risk 是危险等级。
	Risk capability.Risk
	// Decision 是 allow、auto_approved、confirmed 或 denied。
	Decision string
	// Result 是 succeeded 或 failed。
	Result string
	// ErrorKind 是稳定错误标签。
	ErrorKind string
}

// ActionRepository 定义动作持久化端口。
type ActionRepository interface {
	// CreatePendingAction 创建动作。
	CreatePendingAction(ctx context.Context, action PendingAction, at int64) (PendingAction, error)
	// GetPendingAction 读取动作。
	GetPendingAction(ctx context.Context, userID, id int64) (PendingAction, error)
	// ListPendingActions 返回线程动作。
	ListPendingActions(ctx context.Context, userID, threadID int64, limit int) ([]PendingAction, error)
	// ClaimPendingAction 原子抢占动作。
	ClaimPendingAction(ctx context.Context, userID, id, at int64) (PendingAction, error)
	// FinishPendingAction 写入动作终态。
	FinishPendingAction(ctx context.Context, id int64, status, resultSummary string, at int64) error
	// CancelPendingAction 原子取消动作。
	CancelPendingAction(ctx context.Context, userID, id, at int64) (PendingAction, error)
	// AppendActionAudit 写入审计。
	AppendActionAudit(ctx context.Context, audit ActionAudit, at int64) error
}

// ActionPolicy 求值运营写动作授权。
type ActionPolicy interface {
	// Evaluate 返回决策与危险等级；confirmed 表示管理员已确认或免授权。
	Evaluate(ctx context.Context, userID int64, toolName string, confirmed bool) (capability.Decision, capability.Risk, error)
}

// AutoApproveReader 读取用户免授权开关。
type AutoApproveReader interface {
	// AutoApprove 返回开关是否开启；实现必须 fail-closed。
	AutoApprove(ctx context.Context, userID int64) (bool, error)
}

// ToolExecutor 执行一个已批准的真实写工具。
type ToolExecutor interface {
	// ExecuteTool 以用户身份执行工具并返回可序列化结果。
	ExecuteTool(ctx context.Context, userID int64, toolName string, args map[string]any) (any, error)
}

// ProposalInput 是一次动作提议。
type ProposalInput struct {
	// UserID 是管理员。
	UserID int64
	// ThreadID 是目标线程。
	ThreadID int64
	// ToolName 是写工具名。
	ToolName string
	// Arguments 是严格校验后的参数。
	Arguments map[string]any
}

// ProposalResult 是提议结果。
type ProposalResult struct {
	// Action 是创建后的动作快照。
	Action PendingAction
	// AutoApproved 表示是否走了免授权自动批准。
	AutoApproved bool
}

// ProposalPort 是 Agent 运行时调用动作提议的端口。
type ProposalPort interface {
	// Propose 创建待确认动作；免授权开启时自动批准。
	Propose(ctx context.Context, input ProposalInput) (ProposalResult, error)
}

// actionArgLabels 是动作摘要使用的中文字段名。
var actionArgLabels = map[string]string{
	"account_id": "账号", "item_id": "商品", "title": "标题", "enabled": "启用",
	"pause_minutes": "暂停分钟", "price_cents": "售价（分）", "ai_enabled": "AI 回复",
	"auto_adjust_price": "自动改价", "max_discount_percent": "最大折扣比例",
}

// summarizeAction 生成不含敏感值的动作摘要。
func summarizeAction(toolName string, args map[string]any) string {
	// keys 是稳定排序后的参数名。
	keys := make([]string, 0, len(args))
	// name 是当前遍历到的参数名。
	for name := range args {
		keys = append(keys, name)
	}
	sort.Strings(keys)
	// parts 是工具名与逐项参数摘要。
	parts := []string{toolName}
	// name 是当前待展示的参数名。
	for _, name := range keys {
		// label 是参数的中文名；未登记的参数保留原名。
		label := name
		// translated、ok 是登记表中的中文名与是否命中。
		translated, ok := actionArgLabels[name]
		if ok {
			label = translated
		}
		parts = append(parts, fmt.Sprintf("%s=%v", label, args[name]))
	}
	return truncateActionText(strings.Join(parts, "；"), maxActionSummaryRunes)
}

// summarizeToolResult 把工具结果压缩为可展示摘要。
func summarizeToolResult(payload any) string {
	if payload == nil {
		return "已完成"
	}
	// encoded 是工具结果的 JSON 文本。
	encoded, err := json.Marshal(payload)
	if err != nil {
		return "已完成"
	}
	return truncateActionText(string(encoded), maxActionResultRunes)
}

// truncateActionText 按字符截断动作文本。
func truncateActionText(text string, limit int) string {
	// runes 是按字符切分的文本。
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit]) + "…"
}
