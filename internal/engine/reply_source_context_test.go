package engine

import (
	"context"
	"testing"
)

// TestReplySourceContextRoundTrip 断言写入的来源能被读回。
func TestReplySourceContextRoundTrip(t *testing.T) {
	// ctx 保存写入来源后的上下文。
	ctx := WithReplySource(context.Background(), "AI")
	// got 是读回的来源。
	if got := ReplySourceFromContext(ctx); got != "AI" {
		t.Fatalf("读回来源 %q，期望 AI", got)
	}
}

// TestReplySourceContextMissingReturnsEmpty 断言缺失来源时返回空串，调用方不得据此猜测来源。
func TestReplySourceContextMissingReturnsEmpty(t *testing.T) {
	// got 是缺失来源时读回的值。
	if got := ReplySourceFromContext(context.Background()); got != "" {
		t.Fatalf("缺失来源时读回 %q，期望空串", got)
	}
}

// TestSendTextCarriesReplySource 断言回复链路注入的来源随出站旁路传出，未注入时为空串。
func TestSendTextCarriesReplySource(t *testing.T) {
	// handler 是接收本地出站旁路的测试处理器。
	handler := &outgoingObserverHandler{}
	// account 是绑定该处理器的账号运行时。
	account := New(Config{CookieID: "source-account", CookieStr: "unb=me", Handler: handler})
	// conn 是只记录发送参数的 WebSocket 替身。
	conn := &fakeWSConn{}
	account.mu.Lock()
	account.conn = conn
	account.mu.Unlock()
	// 两次发送分别覆盖「声明来源」与「未声明来源」。
	// err 是带来源的发送结果。
	if err := account.SendText(WithReplySource(context.Background(), "AI"), "chat-1", "buyer-1", "在的"); err != nil {
		t.Fatal(err)
	}
	// err 是不带来源的发送结果。
	if err := account.SendText(context.Background(), "chat-1", "buyer-1", "人工"); err != nil {
		t.Fatal(err)
	}
	if len(handler.messages) != 2 {
		t.Fatalf("messages=%+v", handler.messages)
	}
	if handler.messages[0].Source != "AI" || handler.messages[1].Source != "" {
		t.Fatalf("来源透传错误: %+v", handler.messages)
	}
}
