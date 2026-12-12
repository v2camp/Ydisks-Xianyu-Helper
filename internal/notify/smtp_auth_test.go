package notify

import (
	"net/smtp"
	"testing"
)

// TestSMTPAuthLOGIN 验证仅支持 LOGIN 的服务可完成挑战，拒绝多余帧且重用时重置状态；t 为测试上下文。
func TestSMTPAuthLOGIN(t *testing.T) {
	// auth 使用无真实账号含义的凭据构造单次测试认证器。
	auth := newSMTPAuth("fixture-user", "fixture-password", "mail.example")
	// attempt 覆盖首次协商和状态重置后的第二次协商。
	for attempt := 0; attempt < 2; attempt++ {
		// mechanism、initial、err 分别记录选中机制、初始响应和协商错误。
		mechanism, initial, err := auth.Start(&smtp.ServerInfo{Name: "mail.example", TLS: true, Auth: []string{"login"}})
		if err != nil || mechanism != "LOGIN" || len(initial) != 0 {
			t.Fatal("LOGIN 协商失败")
		}
		// expected 按协议顺序验证用户名和密码挑战，断言失败不输出凭据。
		for _, expected := range []string{"fixture-user", "fixture-password"} {
			// response、nextErr 是本次挑战响应和状态机错误。
			response, nextErr := auth.Next([]byte("challenge"), true)
			if nextErr != nil || string(response) != expected {
				t.Fatal("LOGIN 挑战响应不符合预期")
			}
		}
		// response、nextErr 验证协议结束后不再发送任何凭据。
		response, nextErr := auth.Next(nil, false)
		if nextErr != nil || response != nil {
			t.Fatal("LOGIN 结束响应异常")
		}
		if response, nextErr = auth.Next([]byte("extra"), true); nextErr == nil || response != nil {
			t.Fatal("LOGIN 未拒绝额外挑战")
		}
	}
}

// TestSMTPAuthPLAIN 验证已有 PLAIN 服务和无机制声明服务保持原有行为；t 为测试上下文。
func TestSMTPAuthPLAIN(t *testing.T) {
	// advertised 遍历显式 PLAIN、双机制与旧服务器无声明场景。
	for _, advertised := range [][]string{{"PLAIN"}, {"LOGIN", "PLAIN"}, nil} {
		// auth 是此场景独立的认证器。
		auth := newSMTPAuth("fixture-user", "fixture-password", "mail.example")
		// mechanism、initial、err 保存协商结果，不在断言输出敏感帧。
		mechanism, initial, err := auth.Start(&smtp.ServerInfo{Name: "mail.example", TLS: true, Auth: advertised})
		if err != nil || mechanism != "PLAIN" || string(initial) != "\x00fixture-user\x00fixture-password" {
			t.Fatal("PLAIN 兼容行为改变")
		}
		// response、nextErr 验证 PLAIN 正常结束及意外挑战路径。
		response, nextErr := auth.Next(nil, false)
		if nextErr != nil || response != nil {
			t.Fatal("PLAIN 结束异常")
		}
		if response, nextErr = auth.Next([]byte("extra"), true); nextErr == nil || response != nil {
			t.Fatal("PLAIN 未拒绝额外挑战")
		}
	}
}

// TestSMTPAuthRejectsUnsafeConnection 确认新增 LOGIN 支持不削弱 TLS 与目标身份要求；t 为测试上下文。
func TestSMTPAuthRejectsUnsafeConnection(t *testing.T) {
	// server 分别模拟明文远端连接和服务器身份不匹配。
	for _, server := range []*smtp.ServerInfo{
		{Name: "mail.example", TLS: false, Auth: []string{"LOGIN"}},
		{Name: "other.example", TLS: true, Auth: []string{"LOGIN"}},
	} {
		// auth 是隔离的测试认证器；response、err 确认失败不会返回凭据。
		auth := newSMTPAuth("fixture-user", "fixture-password", "mail.example")
		// response、err 保存拒绝不安全连接的结果，禁止返回任何认证明文。
		_, response, err := auth.Start(server)
		if err == nil || len(response) != 0 {
			t.Fatal("不安全连接未被拒绝")
		}
	}
}
