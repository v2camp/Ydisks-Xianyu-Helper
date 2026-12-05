package ws

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// TestReceiveLoop_SilentConnectionTimesOut 验证对端保持连接但不再发送任何帧时，
// 读循环必须因空闲读超时退出，而不是永久阻塞。这是 2026-12-05 消息静默丢失的回归线：
// 当时账号会话过期后 WS 帧停止，连接对象仍显示正常，7 小时内没有触发任何重连。
func TestReceiveLoop_SilentConnectionTimesOut(t *testing.T) {
	// original 保存包级读空闲上限，测试结束后恢复，避免影响同包其它用例。
	original := readIdleTimeout
	readIdleTimeout = 200 * time.Millisecond
	t.Cleanup(func() { readIdleTimeout = original })

	// silent 用于让服务端 handler 保持连接打开但不写入任何帧。
	silent := make(chan struct{})
	// srv 是本用例的静默 WS 服务端；它只完成握手，随后阻塞到测试结束。
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// c、err 分别是握手后的服务端连接与握手错误。
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer c.Close(websocket.StatusNormalClosure, "")
		<-silent
	}))
	t.Cleanup(srv.Close)
	t.Cleanup(func() { close(silent) })

	// dialCtx、dialCancel 限定客户端握手时间。
	dialCtx, dialCancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer dialCancel()
	// dialed、err 分别是客户端连接与握手错误。
	dialed, _, err := websocket.Dial(dialCtx, wsURL(srv), nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer dialed.CloseNow()
	dialed.SetReadLimit(8 << 20)

	// conn 是被测连接包装。
	conn := newConn(dialed, Config{}, nilLogger())
	// loopCtx、loopCancel 的上限远大于读空闲上限，确保退出只可能来自读超时而非外层取消。
	loopCtx, loopCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer loopCancel()

	// started 标记发起时刻，用于断言退出时间接近读空闲上限。
	started := time.Now()
	// loopErr 是读循环的退出原因，必须体现读空闲超时而非外层取消。
	loopErr := conn.ReceiveLoop(loopCtx, func(map[string]any) {
		t.Error("静默连接不应分发任何消息")
	})
	// elapsed 是从发起到退出的耗时，用于区分空闲超时与外层 5 秒上限。
	elapsed := time.Since(started)

	if loopErr == nil {
		t.Fatal("静默连接应返回读超时错误，实际为 nil")
	}
	if !errors.Is(loopErr, context.DeadlineExceeded) {
		t.Fatalf("错误应包含 context.DeadlineExceeded，实际 %v", loopErr)
	}
	if elapsed > 3*time.Second {
		t.Fatalf("读循环退出耗时 %v，说明未在空闲超时后退出", elapsed)
	}
}
