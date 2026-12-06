package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	chatapp "xianyu-go/internal/application/chat"
)

// aiControlHandlerPort 是暂停接口测试用的最小聊天端口替身。
type aiControlHandlerPort struct {
	ChatPort
	// owned 表示账号是否归属当前用户。
	owned bool
	// until 是本用例写入后应返回的截止时间。
	until int64
	// controlErr 是预置的写入错误。
	controlErr error
}

// OwnsAccount 返回预置的归属结论。
func (p *aiControlHandlerPort) OwnsAccount(context.Context, int64, string) (bool, error) {
	return p.owned, nil
}

// SetAIControl 返回预置的暂停截止时间与错误。
func (p *aiControlHandlerPort) SetAIControl(context.Context, int64, chatapp.AIControlInput) (int64, error) {
	return p.until, p.controlErr
}

// TestSetChatAIControlHandler 覆盖非法请求体、无权、会话不存在与成功四种分支。
func TestSetChatAIControlHandler(t *testing.T) {
	// cases 是暂停接口的状态码分支。
	cases := []struct {
		name     string
		body     string
		port     *aiControlHandlerPort
		wantCode int
	}{
		{"非法请求体", "{", &aiControlHandlerPort{owned: true}, http.StatusBadRequest},
		{"无权访问", `{"account_id":"acc","chat_id":"chat","paused":true}`, &aiControlHandlerPort{owned: false}, http.StatusForbidden},
		{"会话不存在", `{"account_id":"acc","chat_id":"chat","paused":true}`,
			&aiControlHandlerPort{owned: true, controlErr: chatapp.ErrChatSessionNotFound}, http.StatusNotFound},
		{"成功", `{"account_id":"acc","chat_id":"chat","paused":true,"duration_minutes":120}`,
			&aiControlHandlerPort{owned: true, until: 1_800_000_000}, http.StatusOK},
	}
	// c 是当前待校验的分支。
	for _, c := range cases {
		// c 是当前待校验的分支。
		t.Run(c.name, func(t *testing.T) {
			// server 注入当前分支的聊天端口替身。
			server := &Server{applications: &ApplicationPorts{chat: c.port}}
			// request 是带认证会话与请求体的暂停请求。
			request := diagnosisRequestWithBody(http.MethodPut, "/api/v1/chat/ai-control", c.body)
			// recorder 保存 handler 写入的响应。
			recorder := httptest.NewRecorder()
			server.setChatAIControl(recorder, request)
			if c.wantCode != http.StatusOK {
				if recorder.Code != c.wantCode {
					t.Fatalf("status=%d want %d body=%s", recorder.Code, c.wantCode, recorder.Body.String())
				}
				return
			}
			// 成功分支同时登记 OpenAPI 成功响应覆盖。
			assertOpenAPISuccessResponse(t, request, recorder)
			if !strings.Contains(recorder.Body.String(), `"ai_paused_until":1800000000`) {
				t.Fatalf("响应缺少暂停截止时间: %s", recorder.Body.String())
			}
		})
	}
}

// simulateHandlerPort 是试跑接口测试用的最小聊天端口替身。
type simulateHandlerPort struct {
	ChatPort
	// owned 表示账号是否归属当前用户。
	owned bool
	// outcome 是预置的试跑结果。
	outcome chatapp.SimulationOutcome
	// simulateErr 是预置的试跑错误。
	simulateErr error
}

// OwnsAccount 返回预置的归属结论。
func (p *simulateHandlerPort) OwnsAccount(context.Context, int64, string) (bool, error) {
	return p.owned, nil
}

// Simulate 返回预置的试跑结果与错误。
func (p *simulateHandlerPort) Simulate(context.Context, chatapp.SimulationInput) (chatapp.SimulationOutcome, error) {
	return p.outcome, p.simulateErr
}

// TestSimulateChatReplyHandler 覆盖空消息、无权与成功三种分支。
func TestSimulateChatReplyHandler(t *testing.T) {
	// cases 是试跑接口的状态码分支。
	cases := []struct {
		name     string
		body     string
		port     *simulateHandlerPort
		wantCode int
	}{
		{"参数无效", `{"account_id":"acc"}`, &simulateHandlerPort{owned: true, simulateErr: chatapp.ErrInvalidInput}, http.StatusBadRequest},
		{"无权访问", `{"account_id":"acc","message":"能便宜点吗"}`, &simulateHandlerPort{owned: false}, http.StatusForbidden},
		{"成功", `{"account_id":"acc","chat_id":"chat","item_id":"item-1","message":"能便宜点吗"}`,
			&simulateHandlerPort{owned: true, outcome: chatapp.SimulationOutcome{Takeover: true, Model: "gpt-test", Reply: "可以，给您让 10 元"}}, http.StatusOK},
	}
	// c 是当前待校验的分支。
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			// server 注入当前分支的聊天端口替身。
			server := &Server{applications: &ApplicationPorts{chat: c.port}}
			// request 是带认证会话与请求体的试跑请求。
			request := diagnosisRequestWithBody(http.MethodPost, "/api/v1/chat/ai-simulate", c.body)
			// recorder 保存 handler 写入的响应。
			recorder := httptest.NewRecorder()
			server.simulateChatReply(recorder, request)
			if c.wantCode != http.StatusOK {
				if recorder.Code != c.wantCode {
					t.Fatalf("status=%d want %d body=%s", recorder.Code, c.wantCode, recorder.Body.String())
				}
				return
			}
			// 成功分支同时登记 OpenAPI 成功响应覆盖。
			assertOpenAPISuccessResponse(t, request, recorder)
			if !strings.Contains(recorder.Body.String(), `"not_run"`) {
				t.Fatalf("响应缺少未跑环境提示: %s", recorder.Body.String())
			}
		})
	}
}
