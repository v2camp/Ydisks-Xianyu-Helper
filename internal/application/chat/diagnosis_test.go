package chat

import (
	"context"
	"testing"
)

// diagnosisFakeRepository 提供诊断用例所需的最小仓储替身。
type diagnosisFakeRepository struct {
	// decisions 是预置的决策记录。
	decisions []DiagnosisRecord
	// generations 是预置的生成记录。
	generations []DiagnosisRecord
	// sessions 是预置的会话摘要。
	sessions []Session
}

// ListMessages 返回空消息列表。
func (r *diagnosisFakeRepository) ListMessages(context.Context, int64, string, string, int64, int) ([]Message, error) {
	return nil, nil
}

// ListSessions 返回预置会话摘要。
func (r *diagnosisFakeRepository) ListSessions(context.Context, int64, string, int) ([]Session, error) {
	return r.sessions, nil
}

// ListSessionPage 返回空分页。
func (r *diagnosisFakeRepository) ListSessionPage(context.Context, int64, string, *SessionCursor, int) (SessionPage, error) {
	return SessionPage{}, nil
}

// ListTakeoverSessions 返回空接管分页。
func (r *diagnosisFakeRepository) ListTakeoverSessions(context.Context, int64, *SessionCursor, int) (TakeoverSessionPage, error) {
	return TakeoverSessionPage{}, nil
}

// ListAIDecisions 返回预置决策记录。
func (r *diagnosisFakeRepository) ListAIDecisions(context.Context, int64, string, string, int) ([]DiagnosisRecord, error) {
	return r.decisions, nil
}

// SimulateReply 返回空试跑结果，测试不触达模型。
func (r *diagnosisFakeRepository) SimulateReply(context.Context, string, string, string, string) (SimulationOutcome, error) {
	return SimulationOutcome{}, nil
}

// SetChatAIPause 返回未命中，诊断用例不写暂停状态。
func (r *diagnosisFakeRepository) SetChatAIPause(context.Context, int64, string, string, int64) (bool, error) {
	return false, nil
}

// ListAIGenerations 返回预置生成记录。
func (r *diagnosisFakeRepository) ListAIGenerations(context.Context, int64, string, string, int) ([]DiagnosisRecord, error) {
	return r.generations, nil
}

// TestListAIDiagnosisStates 覆盖三态结论与原因码回落。
func TestListAIDiagnosisStates(t *testing.T) {
	// cases 是会话商品、角色来源与决策记录到结论的全部组合。
	cases := []struct {
		name       string
		itemID     string
		roleSource string
		decisions  []DiagnosisRecord
		want       DiagnosisState
		wantReason string
	}{
		{"已接管", "item-1", "", []DiagnosisRecord{{Takeover: true, Reason: "taken"}}, DiagnosisTaken, "taken"},
		{"有记录被拦", "item-1", "", []DiagnosisRecord{{Takeover: false, Reason: "no-intent"}}, DiagnosisRejected, "no-intent"},
		{"商品未同步", "item-1", "platform_unresolved", nil, DiagnosisNoDecisionTrace, "platform_unresolved"},
		{"无任何记录", "item-1", "", nil, DiagnosisNoDecisionTrace, ""},
		{"会话未关联商品", "", "", nil, DiagnosisNoItem, ""},
	}
	// c 是当前待校验的用例。
	for _, c := range cases {
		// repo 是绑定本条用例数据的仓储替身。
		repo := &diagnosisFakeRepository{
			decisions: c.decisions,
			sessions:  []Session{{AccountID: "acc", ChatID: "chat", ItemID: c.itemID, RoleSource: c.roleSource}},
		}
		// diagnosis 和 err 保存用例结论与错误。
		diagnosis, err := New(repo).ListAIDiagnosis(context.Background(), 1, "acc", "chat", 50)
		if err != nil {
			t.Fatalf("%s: 读取诊断失败: %v", c.name, err)
		}
		if diagnosis.State != c.want || diagnosis.Reason != c.wantReason {
			t.Fatalf("%s: 得到 %s/%q，期望 %s/%q", c.name, diagnosis.State, diagnosis.Reason, c.want, c.wantReason)
		}
		if diagnosis.RetentionDays != 30 {
			t.Fatalf("%s: 保留天数 %d，期望 30", c.name, diagnosis.RetentionDays)
		}
	}
}
