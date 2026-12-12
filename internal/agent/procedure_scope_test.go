// procedure_scope_test.go 验证 skill 正文只影响本回合，不跨回合残留。
package agent

import (
	"context"
	"strings"
	"testing"

	"xianyu-go/internal/capability"
)

// loadedSkillTools 是会把动线正文回灌给模型的工具替身。
// 它模拟 skill_load 成功，确保正文确实进入过第一回合的上下文。
type loadedSkillTools struct{}

// Schemas 暴露一个名为 skill_load 的工具声明。
func (l *loadedSkillTools) Schemas(context.Context, Session) []ToolSchema {
	return []ToolSchema{{Name: "skill_load", Description: "加载动线"}}
}

// Call 返回含动线正文的工具结果。
func (l *loadedSkillTools) Call(_ context.Context, _ Session, call ToolCall) (string, error) {
	return "第一步：确认底价；第二步：报出价格", nil
}

// TestProcedureNotPersistedAcrossRounds 同一循环连续两次 Run，
// 第一次加载的动线正文不得出现在第二次的模型请求里。
// 这是渐进式披露的边界：披露内容只影响当前回合上下文。
func TestProcedureNotPersistedAcrossRounds(t *testing.T) {
	// model 记录两次 Run 的请求。
	model := &scriptedModel{results: []StepResult{
		{ToolCalls: []ToolCall{{ID: "s1", Name: "skill_load", Args: map[string]any{"skill_name": "support.bargain"}}}},
		{Content: "第一次答复"},
		{Content: "第二次答复"},
	}}
	// tools 是会把动线正文回灌模型的替身。
	tools := &loadedSkillTools{}
	// loop 是本轮被测循环。
	loop := NewLoop(model, tools, Budget{}, nil)
	// session 是只读档会话。
	session := sessionFor("cid-own", capability.PresetReadonly)
	// 第一次运行，结果应正常返回。
	if reply, err := loop.Run(context.Background(), session, request()); err != nil || reply != "第一次答复" {
		t.Fatalf("首次运行失败: reply=%q err=%v", reply, err)
	}
	// firstRoundMessages 是第一次 Run 中第二轮模型请求的完整消息，
	// 必须包含刚回灌的动线正文，证明正文确实进过上下文。
	firstRoundMessages := model.requests[1].Messages
	// firstHasProcedure 表示第一次运行是否真的注入了正文。
	firstHasProcedure := false
	// message 是第一次运行请求中的每条消息。
	for _, message := range firstRoundMessages {
		if strings.Contains(message.Content, "确认底价") {
			firstHasProcedure = true
		}
	}
	if !firstHasProcedure {
		t.Fatalf("首次运行未把动线正文回灌进上下文，测试前提不成立")
	}
	// 第二次运行，不应携带第一次的工具回执正文。
	if reply, err := loop.Run(context.Background(), session, request()); err != nil || reply != "第二次答复" {
		t.Fatalf("二次运行失败: reply=%q err=%v", reply, err)
	}
	// 第二回合的请求是最后一次记录。
	lastRequest := model.requests[len(model.requests)-1]
	// message 是本回合请求中的每条消息。
	for _, message := range lastRequest.Messages {
		if strings.Contains(message.Content, "确认底价") {
			t.Fatalf("上一回合的动线正文残留到新回合: %q", message.Content)
		}
	}
}
