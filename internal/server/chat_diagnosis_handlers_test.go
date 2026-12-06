package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	chatapp "xianyu-go/internal/application/chat"
	"xianyu-go/internal/auth"
	"xianyu-go/internal/db"
)

// diagnosisHandlerPort 是诊断 handler 测试用的最小聊天端口替身。
type diagnosisHandlerPort struct {
	ChatPort
	// owned 表示账号是否归属当前用户。
	owned bool
	// diagnosis 是预置的诊断结论。
	diagnosis chatapp.AIDiagnosis
	// diagnosisErr 是预置的诊断查询错误。
	diagnosisErr error
}

// OwnsAccount 返回预置的归属结论。
func (p *diagnosisHandlerPort) OwnsAccount(context.Context, int64, string) (bool, error) {
	return p.owned, nil
}

// ListAIDiagnosis 返回预置的诊断结论。
func (p *diagnosisHandlerPort) ListAIDiagnosis(context.Context, int64, string, string, int) (chatapp.AIDiagnosis, error) {
	return p.diagnosis, p.diagnosisErr
}

// diagnosisRequest 构造带认证会话的诊断请求。
func diagnosisRequest(path string) *http.Request {
	return diagnosisRequestWithBody(http.MethodGet, path, "")
}

// diagnosisRequestWithBody 构造带认证会话与指定请求体的请求。
func diagnosisRequestWithBody(method, path, body string) *http.Request {
	// request 是本次 handler 测试使用的 HTTP 请求。
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	// ctx 是注入认证会话后的请求上下文。
	ctx := context.WithValue(request.Context(), chi.RouteCtxKey, chi.NewRouteContext())
	ctx = auth.WithSession(ctx, &db.Session{UserID: 7, IsAdmin: true})
	return request.WithContext(ctx)
}

// TestGetChatAIDiagnosisHandler 覆盖归属、缺少会话、查询失败与成功四种分支。
func TestGetChatAIDiagnosisHandler(t *testing.T) {
	// cases 是诊断 handler 的状态码分支。
	cases := []struct {
		name     string
		path     string
		port     *diagnosisHandlerPort
		wantCode int
	}{
		{"缺少会话", "/api/v1/chat/ai-diagnosis?account_id=acc", &diagnosisHandlerPort{owned: true}, http.StatusBadRequest},
		{"无权访问", "/api/v1/chat/ai-diagnosis?account_id=acc&chat_id=chat", &diagnosisHandlerPort{owned: false}, http.StatusForbidden},
		{"查询失败", "/api/v1/chat/ai-diagnosis?account_id=acc&chat_id=chat",
			&diagnosisHandlerPort{owned: true, diagnosisErr: chatapp.ErrInvalidInput}, http.StatusBadRequest},
		{"正常", "/api/v1/chat/ai-diagnosis?account_id=acc&chat_id=chat",
			&diagnosisHandlerPort{owned: true, diagnosis: chatapp.AIDiagnosis{State: chatapp.DiagnosisRejected, Reason: "no-intent", RetentionDays: 30}}, http.StatusOK},
	}
	// c 是当前待校验的分支。
	for _, c := range cases {
		// c 是当前待校验的分支。
		t.Run(c.name, func(t *testing.T) {
			// server 注入当前分支的聊天端口替身。
			server := &Server{applications: &ApplicationPorts{chat: c.port}}
			// request 是带认证会话的诊断请求。
			request := diagnosisRequest(c.path)
			// recorder 保存 handler 写入的响应。
			recorder := httptest.NewRecorder()
			server.getChatAIDiagnosis(recorder, request)
			if c.wantCode != http.StatusOK {
				if recorder.Code != c.wantCode {
					t.Fatalf("status=%d want %d body=%s", recorder.Code, c.wantCode, recorder.Body.String())
				}
				return
			}
			// 成功分支同时登记 OpenAPI 成功响应覆盖，避免契约场景缺失。
			assertOpenAPISuccessResponse(t, request, recorder)
			// payload 是成功响应的诊断结论。
			var payload aiDiagnosisResponse
			// err 是响应解析错误。
			if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
				t.Fatalf("解析响应失败: %v", err)
			}
			if payload.State != "rejected" || payload.Reason != "no-intent" || payload.RetentionDays != 30 {
				t.Fatalf("响应内容不匹配: %+v", payload)
			}
		})
	}
}
