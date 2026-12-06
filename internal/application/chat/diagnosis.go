// diagnosis.go 提供聊天内 AI 诊断用例：回答「为什么接管 / 为什么没接管」。
package chat

import (
	"context"
	"strings"
)

// DiagnosisState 是「为什么没回」的结论，避免把「查不到」说成「没发生」。
type DiagnosisState string

const (
	// DiagnosisTaken 表示最近一轮 AI 已接管。
	DiagnosisTaken DiagnosisState = "taken"
	// DiagnosisRejected 表示最近一轮有决策记录但被拦下。
	DiagnosisRejected DiagnosisState = "rejected"
	// DiagnosisNoDecisionTrace 表示有会话痕迹但没有决策记录，准入层直接跳过。
	DiagnosisNoDecisionTrace DiagnosisState = "no-decision-trace"
	// DiagnosisNoItem 表示会话未关联商品，AI 在准入层即被跳过且不产生任何记录。
	DiagnosisNoItem DiagnosisState = "no-item"
)

// DiagnosisRecord 是一条只读归因记录，decision 与 generation 共用结构。
type DiagnosisRecord struct {
	// Kind 是记录类别，取 decision 或 generation。
	Kind string
	// Reason 是决策原因码，仅 decision 记录有值。
	Reason string
	// Takeover 表示该轮是否由 AI 接管，仅 decision 记录有值。
	Takeover bool
	// MessagePreview 是买家消息的截断预览。
	MessagePreview string
	// ReplyPreview 是 AI 回复的截断预览，仅 generation 记录有值。
	ReplyPreview string
	// AnswerSource 是答案来源，仅 generation 记录有值。
	AnswerSource string
	// Guarded 表示回复被生成后守卫改写，仅 generation 记录有值。
	Guarded bool
	// GuardReason 是守卫改写原因。
	GuardReason string
	// GroundingSource 是事实来源维度。
	GroundingSource string
	// Model 是实际调用的模型名。
	Model string
	// LatencyMS 是生成耗时毫秒。
	LatencyMS int64
	// CreatedAt 是记录创建时间的 Unix 秒。
	CreatedAt int64
}

// AIDiagnosis 是一次会话级诊断结论。
type AIDiagnosis struct {
	// State 是三态结论。
	State DiagnosisState
	// Reason 是结论对应的原因码：决策原因、platform_unresolved，或空串表示无任何归因。
	Reason string
	// ItemID 是会话关联商品标识，空值即 DiagnosisNoItem。
	ItemID string
	// RoleSource 是会话角色结论的证据来源，用于区分「商品未同步」与「无任何记录」。
	RoleSource string
	// Decisions 是最近的接管决策记录，最新的排在最前。
	Decisions []DiagnosisRecord
	// Generations 是最近的生成记录，最新的排在最前。
	Generations []DiagnosisRecord
	// RetentionDays 是归因表保留天数，供界面标注「仅展示近 N 天」。
	RetentionDays int
}

// retentionDays 是归因表的保留天数，与 internal/db 的清理策略一致，用于界面免责声明。
const retentionDays = 30

// ListAIDiagnosis 读取指定会话的 AI 诊断结论；userID 用于归属过滤。
func (s *Service) ListAIDiagnosis(ctx context.Context, userID int64, accountID, chatID string, limit int) (AIDiagnosis, error) {
	accountID, chatID = strings.TrimSpace(accountID), strings.TrimSpace(chatID)
	if s == nil || s.repository == nil || userID <= 0 || accountID == "" || chatID == "" {
		return AIDiagnosis{}, ErrInvalidInput
	}
	// decisions 和 generationRecords 保存两类归因记录。
	decisions, decisionErr := s.repository.ListAIDecisions(ctx, userID, accountID, chatID, limit)
	if decisionErr != nil {
		return AIDiagnosis{}, decisionErr
	}
	// generations 与 decisionErr 之外的第二类查询结果。
	generations, generationErr := s.repository.ListAIGenerations(ctx, userID, accountID, chatID, limit)
	if generationErr != nil {
		return AIDiagnosis{}, generationErr
	}
	// session 是当前会话摘要；查询失败时保持零值，结论退化为无商品。
	var session Session
	// sessions 和 sessionErr 保存会话摘要列表及查询错误。
	if sessions, sessionErr := s.repository.ListSessions(ctx, userID, accountID, 500); sessionErr == nil {
		// candidate 是当前遍历到的会话摘要。
		for _, candidate := range sessions {
			if candidate.ChatID == chatID {
				session = candidate
				break
			}
		}
	}
	return AIDiagnosis{
		State:         classifyDiagnosis(session.ItemID, session.RoleSource, decisions),
		Reason:        diagnosisReason(session.RoleSource, decisions),
		ItemID:        session.ItemID,
		RoleSource:    session.RoleSource,
		Decisions:     decisions,
		Generations:   generations,
		RetentionDays: retentionDays,
	}, nil
}

// classifyDiagnosis 按会话商品与最近一条决策给出三态结论；decisions 已按时间倒序。
func classifyDiagnosis(itemID, roleSource string, decisions []DiagnosisRecord) DiagnosisState {
	if strings.TrimSpace(itemID) == "" {
		return DiagnosisNoItem
	}
	if len(decisions) == 0 {
		return DiagnosisNoDecisionTrace
	}
	if decisions[0].Takeover {
		return DiagnosisTaken
	}
	return DiagnosisRejected
}

// diagnosisReason 给出结论对应的原因码；无决策记录时回落到会话角色证据来源。
func diagnosisReason(roleSource string, decisions []DiagnosisRecord) string {
	if len(decisions) > 0 {
		return decisions[0].Reason
	}
	if strings.TrimSpace(roleSource) == "platform_unresolved" {
		return "platform_unresolved"
	}
	return ""
}
