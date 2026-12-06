// chat_diagnosis_contract.go 定义聊天内 AI 诊断的 HTTP 响应契约。
package server

import chatapp "xianyu-go/internal/application/chat"

// aiDiagnosisResponse 是会话级 AI 诊断的统一响应；只含归因摘要，不含提示全文与凭证。
type aiDiagnosisResponse struct {
	// State 是三态结论：taken/rejected/no-decision-trace/no-item。
	State string `json:"state"`
	// Reason 是结论对应的原因码；空串表示没有任何归因记录。
	Reason string `json:"reason"`
	// ItemID 是会话关联商品标识；空值即会话未关联商品。
	ItemID string `json:"item_id"`
	// RoleSource 是会话角色结论的证据来源。
	RoleSource string `json:"role_source"`
	// RetentionDays 是归因表保留天数，供界面标注查询窗口。
	RetentionDays int `json:"retention_days"`
	// Decisions 是最近的接管决策记录，最新的排在最前。
	Decisions []aiDiagnosisRecordDTO `json:"decisions"`
	// Generations 是最近的生成记录，最新的排在最前。
	Generations []aiDiagnosisRecordDTO `json:"generations"`
}

// aiDiagnosisRecordDTO 是一条归因记录；decision 与 generation 共用字段，未适用字段保持零值。
type aiDiagnosisRecordDTO struct {
	// Kind 是记录类别。
	Kind string `json:"kind"`
	// Reason 是决策原因码。
	Reason string `json:"reason"`
	// Takeover 表示该轮是否由 AI 接管。
	Takeover bool `json:"takeover"`
	// MessagePreview 是买家消息的截断预览。
	MessagePreview string `json:"message_preview"`
	// ReplyPreview 是 AI 回复的截断预览。
	ReplyPreview string `json:"reply_preview"`
	// AnswerSource 是答案来源。
	AnswerSource string `json:"answer_source"`
	// Guarded 表示回复被生成后守卫改写。
	Guarded bool `json:"guarded"`
	// GuardReason 是守卫改写原因。
	GuardReason string `json:"guard_reason"`
	// GroundingSource 是事实来源维度。
	GroundingSource string `json:"grounding_source"`
	// Model 是实际调用的模型名。
	Model string `json:"model"`
	// LatencyMS 是生成耗时毫秒。
	LatencyMS int64 `json:"latency_ms"`
	// CreatedAt 是记录创建时间的 Unix 秒。
	CreatedAt int64 `json:"created_at"`
}

// newAIDiagnosisResponse 把应用层诊断结果转换为 HTTP DTO。
func newAIDiagnosisResponse(diagnosis chatapp.AIDiagnosis) aiDiagnosisResponse {
	return aiDiagnosisResponse{
		State:         string(diagnosis.State),
		Reason:        diagnosis.Reason,
		ItemID:        diagnosis.ItemID,
		RoleSource:    diagnosis.RoleSource,
		RetentionDays: diagnosis.RetentionDays,
		Decisions:     newAIDiagnosisRecordDTOs(diagnosis.Decisions),
		Generations:   newAIDiagnosisRecordDTOs(diagnosis.Generations),
	}
}

// newAIDiagnosisRecordDTOs 把应用层归因记录转换为 HTTP DTO 列表。
func newAIDiagnosisRecordDTOs(records []chatapp.DiagnosisRecord) []aiDiagnosisRecordDTO {
	// result 是转换后的归因记录列表；空输入返回空切片而不是 null。
	result := make([]aiDiagnosisRecordDTO, 0, len(records))
	// record 是当前待转换的归因记录。
	for _, record := range records {
		result = append(result, aiDiagnosisRecordDTO{
			Kind: record.Kind, Reason: record.Reason, Takeover: record.Takeover,
			MessagePreview: record.MessagePreview, ReplyPreview: record.ReplyPreview,
			AnswerSource: record.AnswerSource, Guarded: record.Guarded, GuardReason: record.GuardReason,
			GroundingSource: record.GroundingSource, Model: record.Model,
			LatencyMS: record.LatencyMS, CreatedAt: record.CreatedAt,
		})
	}
	return result
}
