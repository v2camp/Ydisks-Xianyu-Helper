// knowledge_vector_bootstrap.go 负责在首次回复时按账号配置装配向量检索能力。
//
// 为什么不放在构造期：构造发生在账号实例装配阶段，此时还没有请求 Context，
// 也不该为每个账号额外解密密钥。改为首条消息触发一次，未配置时保持关键词-only。
package engine

import (
	"context"
	"sync/atomic"

	"xianyu-go/internal/knowledge"
	"xianyu-go/internal/knowledgeindex"
)

// knowledgeVectorEpoch 是索引装配的代数；重建索引后自增，让各回复器重新解析配置。
var knowledgeVectorEpoch atomic.Int64

// ensureKnowledgeVector 按账号配置装配向量能力；已显式注入或未配置时保持原状。
// 并发安全：同一回复器的并发首条消息只会有一个真正读取配置并构造客户端。
func (a *AIReplierImpl) ensureKnowledgeVector(ctx context.Context) {
	if a == nil || a.store == nil || a.knowledgeVectors != nil {
		return
	}
	a.knowledgeMu.Lock()
	defer a.knowledgeMu.Unlock()
	// epoch 是当前索引代数；与上次尝试相同则不再重复读取配置。
	epoch := knowledgeVectorEpoch.Load()
	if a.knowledgeTried && a.knowledgeEpoch == epoch {
		return
	}
	a.knowledgeTried = true
	a.knowledgeEpoch = epoch
	// ownerID、ownerErr 是账号归属用户与读取失败原因；配置按用户维度存储。
	ownerID, ownerErr := a.store.Cookies.GetOwnerID(ctx, a.cookieID)
	if ownerErr != nil {
		a.logger.Debug("读取账号归属失败，降级为关键词检索", "err", ownerErr)
		return
	}
	// indexer 是配置解析与共享索引的装配入口。
	indexer := knowledgeindex.New(a.store)
	// embedder、err 是该用户的向量化能力与解析失败原因。
	embedder, err := indexer.Embedder(ctx, ownerID)
	if err != nil {
		a.logger.Debug("解析 embedding 配置失败，降级为关键词检索", "err", err)
		return
	}
	if embedder == nil {
		return
	}
	a.knowledgeEmbedder = embedder
	a.knowledgeVectors = indexer.Store()
}

// ResetKnowledgeVectorIndex 清空进程级向量索引与条目向量缓存，并让所有回复器重新解析配置。
// 索引是派生缓存：清空后下一次检索会按需重建，不影响知识条目本身。
func ResetKnowledgeVectorIndex() error {
	// knowledgeVectorCache 里保存的是条目正文到向量的映射，必须一并清掉，
	// 否则清空索引后旧向量仍会被当作缓存命中而不再写入。
	knowledgeVectorCache.Range(func(key, _ any) bool {
		knowledgeVectorCache.Delete(key)
		return true
	})
	// err 是清空共享索引失败的原因。
	err := knowledge.ResetSharedStore()
	knowledgeVectorEpoch.Add(1)
	return err
}

// KnowledgeVectorEpoch 返回当前索引装配代数，供测试断言重建后回复器会重新解析配置。
func KnowledgeVectorEpoch() int64 {
	return knowledgeVectorEpoch.Load()
}
