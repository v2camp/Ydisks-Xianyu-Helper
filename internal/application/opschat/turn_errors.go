// turn_errors.go 定义运营 Agent 回合的失败分类与面向管理员的文案。
//
// 分类的用途是让「为什么失败」可诊断：预算耗尽、模型超时、模型未配置、
// 工具未装配、被取消与未知错误必须给出不同指引，而不是共用一句「请稍后重试」。

package opschat

import (
	"context"
	"errors"
)

// 回合失败哨兵错误。由组合层的 Runner 在把 agent 错误上抛前转换，
// 应用层只按这些哨兵分类，不依赖 agent 包的内部错误类型。
var (
	// ErrTurnBudgetExhausted 表示回合用尽轮次或总预算仍未得到最终答复。
	ErrTurnBudgetExhausted = errors.New("运营 Agent 回合预算耗尽")
	// ErrTurnModelTimeout 表示模型接口在单次补全预算内未返回。
	ErrTurnModelTimeout = errors.New("运营 Agent 模型响应超时")
	// ErrTurnModelUnavailable 表示模型配置缺失或密钥不可用。
	ErrTurnModelUnavailable = errors.New("运营 Agent 模型不可用")
	// ErrTurnToolFailed 表示工具目录或工具装配不可用；单次工具调用失败不产生该错误。
	ErrTurnToolFailed = errors.New("运营 Agent 工具不可用")
	// ErrTurnCancelled 表示管理员取消了在途回合。
	ErrTurnCancelled = errors.New("运营 Agent 回合已取消")
)

// TurnErrorKind 是回合失败分类，用于埋点与文案选择。
type TurnErrorKind string

const (
	// TurnErrorBudgetExhausted 表示回合预算耗尽。
	TurnErrorBudgetExhausted TurnErrorKind = "budget_exhausted"
	// TurnErrorModelTimeout 表示模型响应超时。
	TurnErrorModelTimeout TurnErrorKind = "model_timeout"
	// TurnErrorModelUnavailable 表示模型未配置或密钥无效。
	TurnErrorModelUnavailable TurnErrorKind = "model_unavailable"
	// TurnErrorToolFailed 表示工具目录不可用。
	TurnErrorToolFailed TurnErrorKind = "tool_failed"
	// TurnErrorCancelled 表示管理员取消。
	TurnErrorCancelled TurnErrorKind = "cancelled"
	// TurnErrorUnknown 表示未归类的失败。
	TurnErrorUnknown TurnErrorKind = "unknown"
)

// turnErrorTexts 是分类到管理员可见文案的映射；文案要给出可执行的下一步。
var turnErrorTexts = map[TurnErrorKind]string{
	TurnErrorBudgetExhausted:  "任务超出单次处理上限（最多 4 轮工具调用），请拆分后重试。",
	TurnErrorModelTimeout:     "模型响应超时，请稍后重试或更换更快的模型。",
	TurnErrorModelUnavailable: "AI 模型未配置或密钥无效，请前往 AI 设置检查。",
	TurnErrorToolFailed:       "运营 Agent 工具未装配，请检查服务配置后重试。",
	TurnErrorCancelled:        "已取消本次处理。",
	TurnErrorUnknown:          "运营 Agent 处理失败，请稍后重试。",
}

// ClassifyTurnError 把回合错误归入分类。
// 取消优先于预算：被取消的回合即便同时耗尽了预算，也应按「已取消」告知管理员。
func ClassifyTurnError(err error) TurnErrorKind {
	switch {
	case err == nil:
		return TurnErrorUnknown
	case errors.Is(err, ErrTurnCancelled), errors.Is(err, context.Canceled):
		return TurnErrorCancelled
	case errors.Is(err, ErrTurnBudgetExhausted):
		return TurnErrorBudgetExhausted
	case errors.Is(err, ErrTurnModelTimeout), errors.Is(err, context.DeadlineExceeded):
		return TurnErrorModelTimeout
	case errors.Is(err, ErrTurnModelUnavailable):
		return TurnErrorModelUnavailable
	case errors.Is(err, ErrTurnToolFailed):
		return TurnErrorToolFailed
	default:
		return TurnErrorUnknown
	}
}

// TurnErrorText 返回分类对应的管理员可见文案；未知分类回落通用文案。
func TurnErrorText(kind TurnErrorKind) string {
	// ok 表示是否命中。
	if text, ok := turnErrorTexts[kind]; ok {
		return text
	}
	return turnErrorTexts[TurnErrorUnknown]
}

// TurnLogEntry 是一次回合的埋点记录；只用于统计与排查，不参与业务判定。
type TurnLogEntry struct {
	// UserID 是线程所属管理员。
	UserID int64
	// ThreadID 是所属线程主键。
	ThreadID int64
	// Status 是回合终态：completed、failed 或 cancelled。
	Status string
	// ErrorKind 是失败分类；成功时为空串。
	ErrorKind TurnErrorKind
	// RoundsUsed 是实际发生的模型补全轮次。
	RoundsUsed int
	// ToolCalls 是实际发起的工具调用次数。
	ToolCalls int
	// DurationMS 是回合耗时毫秒数。
	DurationMS int64
	// CreatedAt 是回合结束时刻 Unix 毫秒。
	CreatedAt int64
}

// TurnLogRepository 定义回合埋点的最小写入能力；nil 表示不记录。
type TurnLogRepository interface {
	// AppendTurnLog 追加一条回合埋点。
	AppendTurnLog(ctx context.Context, entry TurnLogEntry) error
}
