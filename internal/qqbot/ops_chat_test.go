package qqbot

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/tencent-connect/botgo/dto"
)

// opsResponderFake 是远程运营对话处理器的替身，记录收到的入站消息。
type opsResponderFake struct {
	// inbound 是最近一次收到的入站消息。
	inbound OpsChatInbound
	// calls 是收到的消息条数。
	calls int
	// reply 是返回的回复文本。
	reply string
	// handled 表示是否声明已处理。
	handled bool
	// err 是固定错误。
	err error
}

// Respond 记录入站消息并返回预置结果。
func (f *opsResponderFake) Respond(_ context.Context, inbound OpsChatInbound) (string, bool, error) {
	f.inbound = inbound
	f.calls++
	return f.reply, f.handled, f.err
}

// c2cPayloadWithContent 构造指定正文的单聊消息事件体。
func c2cPayloadWithContent(content string) []byte {
	return []byte(fmt.Sprintf(`{"op":0,"s":3,"t":"C2C_MESSAGE_CREATE","id":"event-x","d":{"id":"msg-x","content":%q,"author":{"id":"user-openid-9","user_openid":"user-openid-9"}}}`, content))
}

// TestGatewayRoutesUnknownTextToOpsChat 验证非命令文本交给远程运营对话并回复其结果。
func TestGatewayRoutesUnknownTextToOpsChat(t *testing.T) {
	// service 是注入替身的命令服务，本用例不应被调用到执行路径。
	service, _, _, _ := newFixtureService()
	// responder 是运营对话替身。
	responder := &opsResponderFake{reply: "今天有 3 笔待发货", handled: true}
	// gateway 是手工装配的网关。
	gateway := NewGateway("id", "secret", service)
	gateway.lifecycleCtx = context.Background()
	// replier 是回复替身。
	replier := &replierFake{}
	gateway.replier = replier
	gateway.SetOpsChat(responder)
	// err 是本次调用的错误。
	if err := gateway.handleEvent(&dto.WSPayload{RawMessage: c2cPayloadWithContent("今天还有哪些待发货订单")}); err != nil {
		t.Fatalf("处理失败: %v", err)
	}
	if responder.calls != 1 || responder.inbound.SenderOpenID != "user-openid-9" {
		t.Fatalf("入站未交给运营对话: %+v", responder.inbound)
	}
	if replier.c2cContent != "今天有 3 笔待发货" {
		t.Fatalf("回复未使用运营对话结果: %q", replier.c2cContent)
	}
}

// TestGatewayKeepsCommandsAheadOfOpsChat 验证已识别命令仍走命令服务，不被 Agent 抢占。
func TestGatewayKeepsCommandsAheadOfOpsChat(t *testing.T) {
	// service 是注入替身的命令服务。
	service, _, _, _ := newFixtureService()
	// responder 是运营对话替身，本用例不应被调用。
	responder := &opsResponderFake{reply: "不应使用", handled: true}
	// gateway 是手工装配的网关。
	gateway := NewGateway("id", "secret", service)
	gateway.lifecycleCtx = context.Background()
	// replier 是回复替身。
	replier := &replierFake{}
	gateway.replier = replier
	gateway.SetOpsChat(responder)
	// err 是本次调用的错误。
	if err := gateway.handleEvent(&dto.WSPayload{RawMessage: c2cPayloadWithContent("销量")}); err != nil {
		t.Fatalf("处理失败: %v", err)
	}
	if responder.calls != 0 {
		t.Fatalf("命令不得交给运营对话")
	}
	if replier.c2cContent == "" || replier.c2cContent == "不应使用" {
		t.Fatalf("命令回复异常: %q", replier.c2cContent)
	}
}

// TestGatewayFallsBackWhenOpsChatDeclines 验证处理器声明不处理时回落到命令帮助。
func TestGatewayFallsBackWhenOpsChatDeclines(t *testing.T) {
	// service 是注入替身的命令服务。
	service, _, _, _ := newFixtureService()
	// responder 声明不处理，模拟开关关闭或发送者不在白名单。
	responder := &opsResponderFake{handled: false}
	// gateway 是手工装配的网关。
	gateway := NewGateway("id", "secret", service)
	gateway.lifecycleCtx = context.Background()
	// replier 是回复替身。
	replier := &replierFake{}
	gateway.replier = replier
	gateway.SetOpsChat(responder)
	// err 是本次调用的错误。
	if err := gateway.handleEvent(&dto.WSPayload{RawMessage: c2cPayloadWithContent("随便聊聊")}); err != nil {
		t.Fatalf("处理失败: %v", err)
	}
	if responder.calls != 1 {
		t.Fatalf("应尝试交给运营对话一次")
	}
	if !strings.Contains(replier.c2cContent, "可用命令") {
		t.Fatalf("回落回复应为帮助文案: %q", replier.c2cContent)
	}
}

// TestGatewayRepliesGenericFailureOnOpsChatError 验证处理器出错时给出通用失败提示。
func TestGatewayRepliesGenericFailureOnOpsChatError(t *testing.T) {
	// service 是注入替身的命令服务。
	service, _, _, _ := newFixtureService()
	// responder 返回固定错误。
	responder := &opsResponderFake{handled: true, err: errors.New("agent failed")}
	// gateway 是手工装配的网关。
	gateway := NewGateway("id", "secret", service)
	gateway.lifecycleCtx = context.Background()
	// replier 是回复替身。
	replier := &replierFake{}
	gateway.replier = replier
	gateway.SetOpsChat(responder)
	// err 是本次调用的错误。
	if err := gateway.handleEvent(&dto.WSPayload{RawMessage: c2cPayloadWithContent("今天怎么样")}); err != nil {
		t.Fatalf("处理失败: %v", err)
	}
	if replier.c2cContent != FormatFailure() {
		t.Fatalf("错误回复不符: %q", replier.c2cContent)
	}
}
