package knowledgeindex

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"xianyu-go/internal/db"
	"xianyu-go/internal/knowledge"
)

// fakeEmbedder 是固定维度的向量化替身，按文本长度生成可区分向量。
type fakeEmbedder struct {
	// dim 是返回维度。
	dim int
	// err 是强制返回的错误。
	err error
	// calls 记录收到的文本批次数量，用于断言分批。
	calls int
}

// Dim 返回向量维度。
func (f *fakeEmbedder) Dim() int { return f.dim }

// Embed 生成与输入等长的向量列表。
func (f *fakeEmbedder) Embed(_ context.Context, texts []string) ([][]float32, error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	// vectors 是按文本长度生成的向量。
	vectors := make([][]float32, 0, len(texts))
	// text 是当前待向量化文本。
	for _, text := range texts {
		// vec 是当前文本的向量；首维取长度，保证不同长度可分。
		vec := make([]float32, f.dim)
		vec[0] = float32(len(text))
		vec[1] = 1
		vectors = append(vectors, vec)
	}
	return vectors, nil
}

// newTestStore 打开临时 SQLite 库并创建用户与账号夹具。
func newTestStore(t *testing.T) (*db.Store, int64) {
	t.Helper()
	// d、err 是临时数据库与打开失败原因。
	d, _, err := db.Open(context.Background(), filepath.Join(t.TempDir(), "indexer.db"))
	if err != nil {
		t.Fatalf("打开数据库: %v", err)
	}
	t.Cleanup(func() { d.Close() })
	// store 是测试仓储。
	store := db.NewStore(d, db.DialectSQLite)
	// ctx 是夹具写入上下文。
	ctx := context.Background()
	// err 是创建管理员失败原因。
	if _, err := store.Users.Create(ctx, "admin", "a@e.com", "pw"); err != nil {
		t.Fatalf("创建管理员: %v", err)
	}
	// admin 是管理员用户。
	admin, err := store.Users.GetByUsername(ctx, "admin")
	if err != nil {
		t.Fatalf("读取管理员: %v", err)
	}
	return store, admin.ID
}

// TestEmbedderDisabledWithoutModel 未配置模型时返回 nil，表示按设计降级。
func TestEmbedderDisabledWithoutModel(t *testing.T) {
	// store、userID 是测试仓储与用户。
	store, userID := newTestStore(t)
	// embedder、err 是解析结果与失败原因。
	embedder, err := New(store).Embedder(context.Background(), userID)
	if err != nil {
		t.Fatalf("未配置不应报错: %v", err)
	}
	if embedder != nil {
		t.Fatalf("未配置模型时应返回 nil: %+v", embedder)
	}
}

// TestEmbedderDisabledWithoutEndpoint 有模型但无端点时同样降级，不猜测默认端点。
func TestEmbedderDisabledWithoutEndpoint(t *testing.T) {
	// store、userID 是测试仓储与用户。
	store, userID := newTestStore(t)
	// ctx 是写入与解析上下文。
	ctx := context.Background()
	// err 是写入模型配置失败原因。
	if err := store.UserSettings.SetForUser(ctx, userID, settingEmbeddingModel, "text-embedding-v3"); err != nil {
		t.Fatalf("写入模型配置: %v", err)
	}
	// embedder 是解析结果。
	embedder, err := New(store).Embedder(ctx, userID)
	if err != nil || embedder != nil {
		t.Fatalf("无端点时应降级: embedder=%+v err=%v", embedder, err)
	}
}

// TestEmbedderResolvesConfiguredModel 配置完整时返回 embedder，维度按配置。
func TestEmbedderResolvesConfiguredModel(t *testing.T) {
	// store、userID 是测试仓储与用户。
	store, userID := newTestStore(t)
	// ctx 是写入与解析上下文。
	ctx := context.Background()
	// 端点用 httptest 替身，避免访问真实服务。
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"data": []any{map[string]any{"embedding": []float32{1, 0}}}})
	}))
	defer server.Close()
	// key、value 是当前配置键与值。
	for key, value := range map[string]string{
		settingEmbeddingModel:     "text-embedding-v3",
		settingEmbeddingDimension: "2",
		settingAPIURL:             server.URL,
	} {
		// err 是写入当前配置失败原因。
		if err := store.UserSettings.SetForUser(ctx, userID, key, value); err != nil {
			t.Fatalf("写入设置 %s: %v", key, err)
		}
	}
	// 密钥必须经敏感值通道加密写入，普通设置通道读不到。
	if err := store.UserSettings.ApplyChangesForUser(ctx, userID, nil,
		map[string]db.SensitiveSettingChange{settingAPIKey: {Action: "replace", Value: "k"}}); err != nil {
		t.Fatalf("写入密钥: %v", err)
	}
	// embedder、err 是解析结果与失败原因。
	embedder, err := New(store).Embedder(ctx, userID)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if embedder == nil || embedder.Dim() != 2 {
		t.Fatalf("应按配置解析维度: %+v", embedder)
	}
}

// TestDimensionFallsBackToDefault 非法维度回落默认值。
func TestDimensionFallsBackToDefault(t *testing.T) {
	// store、userID 是测试仓储与用户。
	store, userID := newTestStore(t)
	// ctx 是写入与读取上下文。
	ctx := context.Background()
	// err 是写入维度失败原因。
	if err := store.UserSettings.SetForUser(ctx, userID, settingEmbeddingDimension, "abc"); err != nil {
		t.Fatalf("写入维度: %v", err)
	}
	// got 是解析出的维度。
	if got := New(store).dimension(ctx, userID); got != defaultDimension {
		t.Fatalf("非法维度应回落默认值: %d", got)
	}
}

// TestIndexEntriesSkipsDisabledAndEmpty 断言停用与空正文条目不索引，且分批调用。
func TestIndexEntriesSkipsDisabledAndEmpty(t *testing.T) {
	// store 是共享内存索引；测试后重置避免污染其它用例。
	store := knowledge.SharedStore("sqlite", nil)
	// err 是清空索引失败原因。
	if err := store.Clear(); err != nil {
		t.Fatalf("清空索引: %v", err)
	}
	// entries 含一条启用、一条停用、一条空正文。
	entries := []*db.KnowledgeEntry{
		{ID: 1, Content: "48 小时内发出", Enabled: true},
		{ID: 2, Content: "停用条目", Enabled: false},
		{ID: 3, Content: "   ", Enabled: true},
	}
	// embedder 是两维替身。
	embedder := &fakeEmbedder{dim: 2}
	// indexed、err 是索引结果与失败原因。
	indexed, err := indexEntries(context.Background(), store, embedder, entries)
	if err != nil || indexed != 1 {
		t.Fatalf("只应索引一条: indexed=%d err=%v", indexed, err)
	}
	if embedder.calls != 1 {
		t.Fatalf("应只发起一次批量请求: %d", embedder.calls)
	}
	// hits 是检索结果，必须能命中被索引的条目。
	hits, err := store.Knn([]float32{1, 1}, 5)
	if err != nil || len(hits) != 1 || hits[0].ID != 1 {
		t.Fatalf("索引内容不符: %+v err=%v", hits, err)
	}
}

// TestIndexEntriesPropagatesEmbedError 向量化失败必须上抛，不得静默索引空数据。
func TestIndexEntriesPropagatesEmbedError(t *testing.T) {
	// store 是共享内存索引。
	store := knowledge.SharedStore("sqlite", nil)
	// embedder 固定返回错误。
	embedder := &fakeEmbedder{dim: 2, err: context.DeadlineExceeded}
	// indexed、err 是索引结果与失败原因。
	indexed, err := indexEntries(context.Background(), store, embedder, []*db.KnowledgeEntry{{ID: 1, Content: "x", Enabled: true}})
	if err == nil || indexed != 0 {
		t.Fatalf("失败应上抛且索引数为 0: indexed=%d err=%v", indexed, err)
	}
}

// TestEmbedderPrefersDedicatedKey 断言配置专用 embedding 密钥后走专用键，不与 chat 密钥混用。
func TestEmbedderPrefersDedicatedKey(t *testing.T) {
	// store、userID 是测试仓储与用户。
	store, userID := newTestStore(t)
	// ctx 是写入与解析上下文。
	ctx := context.Background()
	// server 记录收到的 Authorization 头，用于断言用了哪把密钥。
	// authorization 记录服务端收到的授权头，用于断言用了哪把密钥。
	var authorization string
	// server 是记录授权头的 embedding 替身。
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authorization = r.Header.Get("Authorization")
		_ = json.NewEncoder(w).Encode(map[string]any{"data": []any{map[string]any{"embedding": []float32{1, 0}}}})
	}))
	defer server.Close()
	// key、value 是当前配置键与值。
	for key, value := range map[string]string{
		settingEmbeddingModel:     "BAAI/bge-m3",
		settingEmbeddingDimension: "2",
		settingAPIURL:             server.URL,
	} {
		// err 是写入当前配置失败原因。
		if err := store.UserSettings.SetForUser(ctx, userID, key, value); err != nil {
			t.Fatalf("写入设置 %s: %v", key, err)
		}
	}
	// 写入两把不同密钥，专用键必须优先；两者都必须走敏感值加密通道。
	// err 是写入两把密钥失败原因。
	if err := store.UserSettings.ApplyChangesForUser(ctx, userID, nil, map[string]db.SensitiveSettingChange{
		settingAPIKey:          {Action: "replace", Value: "chat-key"},
		settingEmbeddingAPIKey: {Action: "replace", Value: "embedding-key"},
	}); err != nil {
		t.Fatalf("写入密钥: %v", err)
	}
	// embedder、err 是解析结果与失败原因。
	embedder, err := New(store).Embedder(ctx, userID)
	if err != nil || embedder == nil {
		t.Fatalf("应解析成功: embedder=%+v err=%v", embedder, err)
	}
	// err 是调用替身端点失败原因。
	if _, err := embedder.Embed(ctx, []string{"x"}); err != nil {
		t.Fatalf("调用失败: %v", err)
	}
	if authorization != "Bearer embedding-key" {
		t.Fatalf("应使用专用密钥，实际 %q", authorization)
	}
}

// TestEmbedderFallsBackToChatKey 未配置专用键时回落 chat 密钥，同厂商可共用。
func TestEmbedderFallsBackToChatKey(t *testing.T) {
	// store、userID 是测试仓储与用户。
	store, userID := newTestStore(t)
	// ctx 是写入与解析上下文。
	ctx := context.Background()
	// server 记录收到的 Authorization 头。
	// authorization 记录服务端收到的授权头，用于断言用了哪把密钥。
	var authorization string
	// server 是记录授权头的 embedding 替身。
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authorization = r.Header.Get("Authorization")
		_ = json.NewEncoder(w).Encode(map[string]any{"data": []any{map[string]any{"embedding": []float32{1, 0}}}})
	}))
	defer server.Close()
	// key、value 是当前配置键与值。
	for key, value := range map[string]string{
		settingEmbeddingModel: "BAAI/bge-m3",
		settingAPIURL:         server.URL,
	} {
		// err 是写入当前配置失败原因。
		if err := store.UserSettings.SetForUser(ctx, userID, key, value); err != nil {
			t.Fatalf("写入设置 %s: %v", key, err)
		}
	}
	// 只写 chat 密钥，专用键留空以验证回落。
	// err 是写入 chat 密钥失败原因。
	if err := store.UserSettings.ApplyChangesForUser(ctx, userID, nil,
		map[string]db.SensitiveSettingChange{settingAPIKey: {Action: "replace", Value: "chat-key"}}); err != nil {
		t.Fatalf("写入 chat 密钥: %v", err)
	}
	// embedder 是解析结果；chat 密钥在用户级集成键内，但测试仓储直接写入。
	embedder, err := New(store).Embedder(ctx, userID)
	if err != nil {
		t.Fatalf("回落解析失败: %v", err)
	}
	if embedder == nil {
		t.Fatal("应回落 chat 密钥并返回可用 embedder")
	}
	// err 是调用替身端点失败原因。
	if _, err := embedder.Embed(ctx, []string{"x"}); err != nil {
		t.Fatalf("调用失败: %v", err)
	}
	if authorization != "Bearer chat-key" {
		t.Fatalf("应回落 chat 密钥，实际 %q", authorization)
	}
}

// TestEndpointPrefersDedicatedKey 配置专用端点后不再回落 chat 端点，避免打到不支持 embeddings 的服务。
func TestEndpointPrefersDedicatedKey(t *testing.T) {
	// store、userID 是测试仓储与用户。
	store, userID := newTestStore(t)
	// ctx 是写入与读取上下文。
	ctx := context.Background()
	// key、value 是当前配置键与值。
	for key, value := range map[string]string{
		settingEmbeddingAPIURL: "https://embed.example.com/v1",
		settingAPIURL:          "https://chat.example.com/v1",
	} {
		// err 是写入当前配置失败原因。
		if err := store.UserSettings.SetForUser(ctx, userID, key, value); err != nil {
			t.Fatalf("写入设置 %s: %v", key, err)
		}
	}
	// endpoint、err 是解析出的端点与失败原因。
	endpoint, err := New(store).readEndpoint(ctx, userID)
	if err != nil || endpoint != "https://embed.example.com/v1" {
		t.Fatalf("应优先使用专用端点: %q err=%v", endpoint, err)
	}
}

// TestEndpointFallsBackToChatKey 未配置专用端点时回落 chat 端点，同厂商可共用。
func TestEndpointFallsBackToChatKey(t *testing.T) {
	// store、userID 是测试仓储与用户。
	store, userID := newTestStore(t)
	// ctx 是写入与读取上下文。
	ctx := context.Background()
	// err 是写入 chat 端点失败原因。
	if err := store.UserSettings.SetForUser(ctx, userID, settingAPIURL, "https://chat.example.com/v1"); err != nil {
		t.Fatalf("写入 chat 端点: %v", err)
	}
	// endpoint、err 是解析出的端点与失败原因。
	endpoint, err := New(store).readEndpoint(ctx, userID)
	if err != nil || endpoint != "https://chat.example.com/v1" {
		t.Fatalf("应回落 chat 端点: %q err=%v", endpoint, err)
	}
}
