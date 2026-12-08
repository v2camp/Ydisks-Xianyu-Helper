// model_stream_test.go 覆盖流式补全的正文累积、工具调用分片累积与断连容错。

package agent

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// TestStepStreamAccumulatesTextAndToolCalls 验证正文增量拼成完整正文，
// 且分片的工具名与参数按 Index 累积成一个调用。
func TestStepStreamAccumulatesTextAndToolCalls(t *testing.T) {
	// srv 是按预设帧返回 SSE 的模型接口替身。
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		// frames 是按顺序下发的 SSE 数据帧；第三、四帧刻意把工具名与参数切成两半。
		frames := []string{
			`{"choices":[{"delta":{"content":"查"}}]}`,
			`{"choices":[{"delta":{"content":"询中"}}]}`,
			`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"c1","function":{"name":"order_","arguments":"{\"ac"}}]}}]}`,
			`{"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"name":"list","arguments":"count\":3}"}}]}}]}`,
		}
		// f 是当前下发的 SSE 帧。
		for _, f := range frames {
			fmt.Fprintf(w, "data: %s\n\n", f)
		}
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()

	// lastProgress 是最后一次进度回调收到的累积正文。
	var lastProgress string
	// err 是本次调用的失败原因。
	result, err := DefaultModelClient{}.StepStream(context.Background(), StepRequest{
		APIKey: "k", BaseURL: srv.URL, Model: "m", Timeout: 5 * time.Second,
	}, func(accumulated string) { lastProgress = accumulated })
	if err != nil {
		t.Fatalf("StepStream: %v", err)
	}
	if result.Content != "查询中" || lastProgress != "查询中" {
		t.Fatalf("content = %q, progress = %q, want 查询中", result.Content, lastProgress)
	}
	if len(result.ToolCalls) != 1 {
		t.Fatalf("tool calls = %+v, want 1", result.ToolCalls)
	}
	if result.ToolCalls[0].Name != "order_list" {
		t.Fatalf("工具名 = %q, want order_list（分片必须拼接）", result.ToolCalls[0].Name)
	}
	if result.ToolCalls[0].ID != "c1" {
		t.Fatalf("调用标识 = %q, want c1", result.ToolCalls[0].ID)
	}
	// JSON 数字解析到 map[string]any 时是 float64，与 fromOpenAIToolCalls 的既有行为一致。
	if result.ToolCalls[0].Args["account"] != float64(3) {
		t.Fatalf("args = %+v, want account=3", result.ToolCalls[0].Args)
	}
}

// TestStepStreamKeepsPartialContentOnDisconnect 验证 SSE 在未发 [DONE] 时断开，
// 已收到的正文仍作为结果返回，不把一段有效回复判成失败。
func TestStepStreamKeepsPartialContentOnDisconnect(t *testing.T) {
	// srv 只发一帧正文就结束响应，不写 [DONE]。
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, `data: {"choices":[{"delta":{"content":"部分"}}]}`+"\n\n")
	}))
	defer srv.Close()
	// err 是本次调用的失败原因。
	result, err := DefaultModelClient{}.StepStream(context.Background(), StepRequest{
		APIKey: "k", BaseURL: srv.URL, Model: "m", Timeout: 5 * time.Second,
	}, func(string) {})
	if err != nil {
		t.Fatalf("已收到正文时不应报错: %v", err)
	}
	if result.Content != "部分" {
		t.Fatalf("content = %q, want 部分", result.Content)
	}
}

// TestStepStreamReturnsErrorWithoutContent 验证一帧正文都没收到时仍返回错误，
// 避免把连接失败伪装成空回复。
func TestStepStreamReturnsErrorWithoutContent(t *testing.T) {
	// srv 直接返回 500，模拟接口不可用。
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()
	// err 是本次调用的失败原因。
	if _, err := (DefaultModelClient{}).StepStream(context.Background(), StepRequest{
		APIKey: "k", BaseURL: srv.URL, Model: "m", Timeout: 5 * time.Second,
	}, func(string) {}); err == nil {
		t.Fatal("无正文且接口失败时必须返回错误")
	}
}

// TestStepStreamDropsPartialToolCallsOnDisconnect 验证断连时不返回半截工具调用。
// 半截的工具名与参数会被当成真实调用执行，产生一次无意义的失败调用。
func TestStepStreamDropsPartialToolCallsOnDisconnect(t *testing.T) {
	// srv 先发一帧正文，再发一帧残缺工具调用就断开，不写 [DONE]。
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, `data: {"choices":[{"delta":{"content":"部分"}}]}`+"\n\n")
		fmt.Fprint(w, `data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"c1","function":{"name":"order_","arguments":"{\"ac"}}]}}]}`+"\n\n")
	}))
	defer srv.Close()
	// result、err 是流式补全结果与失败原因。
	result, err := DefaultModelClient{}.StepStream(context.Background(), StepRequest{
		APIKey: "k", BaseURL: srv.URL, Model: "m", Timeout: 5 * time.Second,
	}, func(string) {})
	if err != nil {
		t.Fatalf("已收到正文时不应报错: %v", err)
	}
	if result.Content != "部分" {
		t.Fatalf("content = %q, want 部分", result.Content)
	}
	if len(result.ToolCalls) != 0 {
		t.Fatalf("断连时的半截工具调用必须丢弃: %+v", result.ToolCalls)
	}
}
