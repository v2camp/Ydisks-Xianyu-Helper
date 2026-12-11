package knowledge

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestOpenAIEmbedderRequest 覆盖请求路径、鉴权头与响应解析。
func TestOpenAIEmbedderRequest(t *testing.T) {
	// server 是模拟的 embedding 端点。
	server := httptest.NewServer(http.HandlerFunc( /* 处理 embedding 请求 */ func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/embeddings" {
			t.Errorf("路径不符: %s", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer key-1" {
			t.Errorf("鉴权头不符: %s", r.Header.Get("Authorization"))
		}
		// body 是请求体。
		var body embeddingRequest
		// err 是请求体解析失败原因。
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("解析请求: %v", err)
		}
		if body.Model != "text-embed" || len(body.Input) != 2 {
			t.Errorf("请求体不符: %+v", body)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"embedding":[1,0]},{"embedding":[0,1]}]}`))
	}))
	defer server.Close()

	// embedder 是被测客户端。
	embedder := NewOpenAIEmbedder(server.URL, "key-1", "text-embed", 2)
	// vectors、err 是生成结果。
	// vectors、err 是生成结果与失败原因。
	vectors, err := embedder.Embed(context.Background(), []string{"a", "b"})
	if err != nil {
		t.Fatalf("生成向量: %v", err)
	}
	if len(vectors) != 2 || len(vectors[0]) != 2 {
		t.Fatalf("向量数量不符: %+v", vectors)
	}
}

// TestOpenAIEmbedderDisabled 未配置端点时返回 ErrEmbedderDisabled，供调用方降级。
func TestOpenAIEmbedderDisabled(t *testing.T) {
	// embedder 是未配置端点的客户端。
	embedder := NewOpenAIEmbedder("", "key", "m", 2)
	// err 是返回错误，期望 ErrEmbedderDisabled。
	if _, err := embedder.Embed(context.Background(), []string{"a"}); err != ErrEmbedderDisabled {
		t.Fatalf("应返回 ErrEmbedderDisabled: %v", err)
	}
}

// TestOpenAIEmbedderError 非 2xx 返回错误且不含密钥。
func TestOpenAIEmbedderError(t *testing.T) {
	// server 是返回 500 的端点。
	server := httptest.NewServer(http.HandlerFunc( /* 返回失败响应 */ func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":{"message":"boom"}}`))
	}))
	defer server.Close()
	// embedder 是被测客户端。
	embedder := NewOpenAIEmbedder(server.URL, "secret-key", "m", 2)
	// err 是请求失败原因。
	// err 是请求失败原因。
	_, err := embedder.Embed(context.Background(), []string{"a"})
	if err == nil {
		t.Fatal("应返回错误")
	}
	if contains(err.Error(), "secret-key") {
		t.Fatalf("错误信息不得含密钥: %v", err)
	}
}

// contains 判断文本是否包含子串。
func contains(text, sub string) bool {
	// i 是遍历下标。
	for i := 0; i+len(sub) <= len(text); i++ {
		if text[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
