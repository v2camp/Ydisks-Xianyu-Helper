// Package knowledgeindex 把知识条目向量化并维护进程级向量索引。
//
// 分工：配置解析与批量索引编排在本包；向量算法在 internal/knowledge；
// 条目事实源在 internal/db。本包不写业务表，索引随时可丢弃重建。
package knowledgeindex

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"xianyu-go/internal/db"
	"xianyu-go/internal/knowledge"
)

const (
	// settingEmbeddingModel 是 embedding 模型名；空值表示未启用向量检索。
	settingEmbeddingModel = "ai_embedding_model"
	// settingEmbeddingDimension 是向量维度；缺省按 defaultDimension 处理。
	settingEmbeddingDimension = "ai_embedding_dimension"
	// settingEmbeddingAPIURL 是 embedding 专用端点；未配置时回落 chat 端点。
	// 独立键位的意义：chat 与 embedding 常来自不同厂商，复用 chat 端点会把请求打到不支持 embeddings 的服务上。
	settingEmbeddingAPIURL = "ai_embedding_api_url"
	// settingAPIURL 是 OpenAI 兼容端点的主地址。
	settingAPIURL = "ai_api_url"
	// settingBaseURL 是端点主地址的兼容键。
	settingBaseURL = "ai_base_url"
	// settingAPIKey 是敏感键名，读取必须走带审计的 fail-closed 通道。
	settingAPIKey = "ai_api_key"
	// settingEmbeddingAPIKey 是 embedding 专用密钥；未配置时回落 chat 密钥。
	// 独立键位的意义：chat 与 embedding 常来自不同厂商，共用一键会互相覆盖。
	settingEmbeddingAPIKey = "ai_embedding_api_key"
	// embedAction 是读取 embedding 密钥时写入审计的动作名。
	embedAction = "settings.use"
	// embedResource 是读取 embedding 密钥时写入审计的资源名。
	embedResource = "ai_embedding"
	// defaultDimension 是未配置维度时的默认值，与主流 embedding 模型输出一致。
	defaultDimension = 1024
	// embedBatchSize 是单次 embedding 请求的条数上限。
	embedBatchSize = 16
)

// ErrEmbedderDisabled 表示该账号未配置 embedding，调用方应降级为关键词检索。
var ErrEmbedderDisabled = errors.New("embedding 配置缺失，向量检索未启用")

// Indexer 是知识索引的装配与重建入口。
type Indexer struct {
	// store 提供设置读取、敏感值读取与知识条目读取。
	store *db.Store
}

// New 构造索引器；store 为 nil 时全部方法返回 nil 或错误，不做隐式降级。
func New(store *db.Store) *Indexer {
	return &Indexer{store: store}
}

// Store 返回进程级共享索引；store 缺失时返回 nil。
func (i *Indexer) Store() knowledge.VectorStore {
	if i == nil || i.store == nil {
		return nil
	}
	// kind 是后端标识：生产 PG 用数据库实现，SQLite 用内存实现。
	kind := "sqlite"
	if i.store.Dialect == db.DialectPostgres {
		kind = "postgres"
	}
	return knowledge.SharedStore(kind, i.store.DB)
}

// Embedder 按用户解析 embedding 配置。
// 未配置模型或端点时返回 (nil, nil)，表示按设计降级为关键词检索；
// 读取失败返回错误，由调用方记日志后降级。
func (i *Indexer) Embedder(ctx context.Context, userID int64) (knowledge.Embedder, error) {
	if i == nil || i.store == nil || userID <= 0 {
		return nil, nil
	}
	// model 是 embedding 模型名；空值表示未启用。
	model, err := i.userSetting(ctx, userID, settingEmbeddingModel)
	if err != nil {
		return nil, err
	}
	model = strings.TrimSpace(model)
	if model == "" {
		return nil, nil
	}
	// baseURL 是接口基地址；两个兼容键都为空时不猜测端点，按未配置处理。
	baseURL, err := i.readEndpoint(ctx, userID)
	if err != nil {
		return nil, err
	}
	if baseURL == "" {
		return nil, nil
	}
	// apiKey 是解密后的密钥；读取带审计且在审计失败时 fail-closed。
	apiKey, err := i.store.ReadSensitiveUserSetting(ctx, userID, settingEmbeddingAPIKey, embedAction, embedResource)
	if err != nil {
		return nil, err
	}
	// 专用键未配置时回落 chat 密钥：同一厂商可共用，跨厂商则必须配专用键。
	// 未配置的敏感键读回空串而不是错误，因此必须判空，否则回落分支永不触发。
	if strings.TrimSpace(apiKey) == "" {
		apiKey, err = i.store.ReadSensitiveUserSetting(ctx, userID, settingAPIKey, embedAction, embedResource)
		if err != nil {
			return nil, err
		}
	}
	if strings.TrimSpace(apiKey) == "" {
		return nil, nil
	}
	return knowledge.NewOpenAIEmbedder(baseURL, apiKey, model, i.dimension(ctx, userID)), nil
}

// Rebuild 全量重建该用户的知识索引，返回已向量化的条目数。
// 先确保索引维度，再清空，然后分批嵌入启用条目；单条正文为空时跳过。
func (i *Indexer) Rebuild(ctx context.Context, userID int64) (int, error) {
	if i == nil || i.store == nil || userID <= 0 {
		return 0, ErrEmbedderDisabled
	}
	// embedder 是本次重建使用的向量化能力。
	embedder, err := i.Embedder(ctx, userID)
	if err != nil {
		return 0, err
	}
	if embedder == nil {
		return 0, ErrEmbedderDisabled
	}
	// entries 是该用户的全部条目，含停用项；停用项不参与检索因而不索引。
	entries, err := i.store.KnowledgeEntries.List(ctx, userID)
	if err != nil {
		return 0, err
	}
	// store 是共享索引实例。
	store := i.Store()
	if store == nil {
		return 0, ErrEmbedderDisabled
	}
	return indexEntries(ctx, store, embedder, entries)
}

// indexEntries 用给定 embedder 把启用条目写入索引，返回已索引条数。
// 独立成函数是为了让索引编排可被测试替换 embedder，而不必访问真实 embedding 端点。
func indexEntries(ctx context.Context, store knowledge.VectorStore, embedder knowledge.Embedder, entries []*db.KnowledgeEntry) (int, error) {
	// err 是建立索引与清空旧数据的失败原因。
	if err := store.EnsureIndex(embedder.Dim()); err != nil {
		return 0, err
	}
	// err 是清空旧数据失败原因。
	if err := store.Clear(); err != nil {
		return 0, err
	}
	// active 是可索引的启用条目。
	active := make([]*db.KnowledgeEntry, 0, len(entries))
	// entry 是当前待判定条目。
	for _, entry := range entries {
		if entry.Enabled && strings.TrimSpace(entry.Content) != "" {
			active = append(active, entry)
		}
	}
	// indexed 是已写入索引的条数。
	indexed := 0
	// start 是本批起始下标。
	for start := 0; start < len(active); start += embedBatchSize {
		// end 是本批结束下标。
		end := start + embedBatchSize
		if end > len(active) {
			end = len(active)
		}
		// batch 是本批条目。
		batch := active[start:end]
		// texts 是本批待向量化文本。
		texts := make([]string, 0, len(batch))
		// entry 是本批当前条目。
		for _, entry := range batch {
			texts = append(texts, entry.Title+"\n"+entry.Content)
		}
		// vectors、embedErr 是本批向量与失败原因。
		vectors, embedErr := embedder.Embed(ctx, texts)
		if embedErr != nil {
			return indexed, embedErr
		}
		if len(vectors) != len(batch) {
			return indexed, errors.New("embedding 返回数量与请求不一致")
		}
		// offset、entry 是本批下标与条目。
		for offset, entry := range batch {
			// putErr 是写入索引失败原因。
			if putErr := store.Put(entry.ID, vectors[offset]); putErr != nil {
				return indexed, putErr
			}
			indexed++
		}
	}
	return indexed, nil
}

// readEndpoint 读取 OpenAI 兼容端点：优先 embedding 专用键，其次 chat 主地址与兼容键。
func (i *Indexer) readEndpoint(ctx context.Context, userID int64) (string, error) {
	// dedicated 是 embedding 专用端点；配置了就不再回落，避免悄悄打到 chat 端点。
	dedicated, err := i.userSetting(ctx, userID, settingEmbeddingAPIURL)
	if err != nil {
		return "", err
	}
	dedicated = strings.TrimRight(strings.TrimSpace(dedicated), "/")
	if dedicated != "" {
		return dedicated, nil
	}
	// value 是主地址值。
	value, err := i.userSetting(ctx, userID, settingAPIURL)
	if err != nil {
		return "", err
	}
	value = strings.TrimRight(strings.TrimSpace(value), "/")
	if value != "" {
		return value, nil
	}
	// fallback 是兼容键取值。
	fallback, err := i.userSetting(ctx, userID, settingBaseURL)
	if err != nil {
		return "", err
	}
	return strings.TrimRight(strings.TrimSpace(fallback), "/"), nil
}

// userSetting 读取非敏感的用户级设置；缺失时返回空串。
func (i *Indexer) userSetting(ctx context.Context, userID int64, key string) (string, error) {
	return i.store.UserSettings.GetForUser(ctx, userID, key)
}

// dimension 读取配置的向量维度；非正整数回落默认值。
func (i *Indexer) dimension(ctx context.Context, userID int64) int {
	// raw 是配置的原始维度文本。
	raw, err := i.userSetting(ctx, userID, settingEmbeddingDimension)
	if err != nil {
		return defaultDimension
	}
	// parsed、convErr 是解析结果与失败原因。
	parsed, convErr := strconv.Atoi(strings.TrimSpace(raw))
	if convErr != nil || parsed <= 0 {
		return defaultDimension
	}
	return parsed
}
