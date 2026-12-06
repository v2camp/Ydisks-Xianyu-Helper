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
	// srv、cleanup 是带聊天域事件的测试服务器及其资源释放函数。
	srv, _, cleanup := newTestServerWithChat(t)
	defer cleanup()
	// service 是测试聊天域服务，用于投递实时事件。
	service := testChatDomain(srv)
	// handler 是完整路由，统一事件流入口挂在认证组内。
	handler := srv.Router()
	// cookie 是管理员登录凭证。
	cookie := loginHelper(t, handler)
	// httpServer 是提供真实 WebSocket 握手的测试 HTTP 服务。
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
	// ready 是握手后的首帧，证明连接通过会话校验并进入统一事件流。
	var ready map[string]any
	if err := wsjson.Read(ctx, conn, &ready); err != nil || ready["type"] != "ready" { // err 是 ready 帧读取结果。
		t.Fatalf("ready=%+v err=%v", ready, err)
	}
	if _, _, err := service.RecordIncoming(ctx, chat.Incoming{ // err 是实时入站消息记录结果。
		AccountID: "acc1", ChatID: "chat-live", BuyerID: "buyer", BuyerName: "实时买家",
		Text: "实时消息", Raw: map[string]any{"messageId": "live-1"},
	}); err != nil {
		t.Fatal(err)
	}
	// event 是统一端点写出的聊天事件帧，沿用既有 snake_case 事件 DTO。
	var event map[string]any
	if err := wsjson.Read(ctx, conn, &event); err != nil || event["type"] != "message.created" { // err 是事件帧读取结果。
		t.Fatalf("event=%+v err=%v", event, err)
	}
}
