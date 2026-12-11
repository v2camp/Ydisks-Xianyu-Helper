package knowledge

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// ErrEmbedderDisabled 表示未配置 embedding 端点，调用方应降级为关键词检索。
var ErrEmbedderDisabled = errors.New("embedding 端点未配置")

// OpenAIEmbedder 调用 OpenAI 兼容的 /v1/embeddings 接口生成向量。
type OpenAIEmbedder struct {
	// BaseURL 是接口基地址，如 https://api.openai.com/v1。
	BaseURL string
	// APIKey 是访问密钥；只经请求头发送，不进入日志。
	APIKey string
	// Model 是 embedding 模型名。
	Model string
	// Dimension 是向量维度，供索引初始化使用。
	Dimension int
	// Client 是 HTTP 客户端；nil 时使用默认客户端。
	Client *http.Client
}

// NewOpenAIEmbedder 构造 OpenAI 兼容 embedding 客户端。
// baseURL 为空时返回的实例在 Embed 时返回 ErrEmbedderDisabled，调用方据此降级。
func NewOpenAIEmbedder(baseURL, apiKey, model string, dimension int) *OpenAIEmbedder {
	if dimension <= 0 {
		dimension = 1024
	}
	return &OpenAIEmbedder{
		BaseURL:   strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		APIKey:    apiKey,
		Model:     model,
		Dimension: dimension,
		Client:    &http.Client{Timeout: 20 * time.Second},
	}
}

// Dim 返回向量维度。
func (e *OpenAIEmbedder) Dim() int {
	if e == nil || e.Dimension <= 0 {
		return 1024
	}
	return e.Dimension
}

// embeddingRequest 是 /v1/embeddings 的请求体。
type embeddingRequest struct {
	// Model 是模型名。
	Model string `json:"model"`
	// Input 是待向量化文本。
	Input []string `json:"input"`
}

// embeddingResponse 是 /v1/embeddings 的响应体。
type embeddingResponse struct {
	// Data 是向量列表。
	Data []struct {
		// Embedding 是向量。
		Embedding []float32 `json:"embedding"`
	} `json:"data"`
	// Error 是服务端错误信息。
	Error *struct {
		// Message 是错误描述。
		Message string `json:"message"`
	} `json:"error"`
}

// Embed 批量生成向量；端点或密钥缺失时返回 ErrEmbedderDisabled。
func (e *OpenAIEmbedder) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	if e == nil || strings.TrimSpace(e.BaseURL) == "" {
		return nil, ErrEmbedderDisabled
	}
	if len(texts) == 0 {
		return nil, nil
	}
	// payload 是请求体。
	payload, err := json.Marshal(embeddingRequest{Model: e.Model, Input: texts})
	if err != nil {
		return nil, err
	}
	// req 是构造好的 HTTP 请求。
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, e.BaseURL+"/embeddings", bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if strings.TrimSpace(e.APIKey) != "" {
		req.Header.Set("Authorization", "Bearer "+e.APIKey)
	}
	// client 是本次请求使用的客户端。
	client := e.Client
	if client == nil {
		client = http.DefaultClient
	}
	// resp 是服务端响应；关闭错误不影响主流程。
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	// decoded 是解析后的响应体。
	var decoded embeddingResponse
	// decodeErr 是响应体解析失败原因。
	if decodeErr := json.NewDecoder(resp.Body).Decode(&decoded); decodeErr != nil {
		return nil, decodeErr
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		// message 是服务端错误描述；不含密钥。
		message := "embedding 请求失败"
		if decoded.Error != nil && decoded.Error.Message != "" {
			message = decoded.Error.Message
		}
		return nil, fmt.Errorf("%s: status=%d", message, resp.StatusCode)
	}
	// vectors 是提取出的向量；数量不符视为失败，避免错位。
	vectors := make([][]float32, 0, len(decoded.Data))
	// item 是当前向量条目。
	for _, item := range decoded.Data {
		vectors = append(vectors, item.Embedding)
	}
	if len(vectors) != len(texts) {
		return nil, fmt.Errorf("embedding 返回数量不符: got=%d want=%d", len(vectors), len(texts))
	}
	return vectors, nil
}
