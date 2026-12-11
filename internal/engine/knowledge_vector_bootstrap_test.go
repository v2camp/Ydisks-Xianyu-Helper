package engine

import (
	"context"
	"testing"

	"xianyu-go/internal/knowledge"
)

// TestResetKnowledgeVectorIndexBumpsEpoch 断言重建会清空缓存并推进代数，使回复器重新解析配置。
func TestResetKnowledgeVectorIndexBumpsEpoch(t *testing.T) {
	// store 是共享索引。
	store := knowledge.SharedStore("sqlite", nil)
	// err 是建立索引失败原因。
	if err := store.EnsureIndex(2); err != nil {
		t.Fatalf("建索引: %v", err)
	}
	// err 是写入向量失败原因。
	if err := store.Put(1, []float32{1, 0}); err != nil {
		t.Fatalf("写入向量: %v", err)
	}
	knowledgeVectorCache.Store(vectorCacheKey(1, "x"), []float32{1, 0})
	// before 是重置前的代数。
	before := KnowledgeVectorEpoch()
	// err 是重置失败原因。
	if err := ResetKnowledgeVectorIndex(); err != nil {
		t.Fatalf("重置失败: %v", err)
	}
	if KnowledgeVectorEpoch() != before+1 {
		t.Fatalf("代数应自增: before=%d after=%d", before, KnowledgeVectorEpoch())
	}
	// 条目向量缓存必须被清空，否则清空索引后旧向量不会再写入。
	if _, ok := knowledgeVectorCache.Load(vectorCacheKey(1, "x")); ok {
		t.Fatal("条目向量缓存应被清空")
	}
}

// TestEnsureKnowledgeVectorDisabledWithoutConfig 未配置 embedding 时保持关键词-only。
func TestEnsureKnowledgeVectorDisabledWithoutConfig(t *testing.T) {
	// s、cleanup 是带账号的测试 store。
	s, cleanup := newAIStore(t)
	defer cleanup()
	// a 是未显式注入向量能力的回复器。
	a := NewAIReplier("cid", s, nil)
	a.ensureKnowledgeVector(context.Background())
	if a.knowledgeEmbedder != nil || a.knowledgeVectors != nil {
		t.Fatalf("未配置时不应注入向量能力: %+v", a)
	}
}

// TestEnsureKnowledgeVectorKeepsInjected 已显式注入时不得被覆盖。
func TestEnsureKnowledgeVectorKeepsInjected(t *testing.T) {
	// s、cleanup 是带账号的测试 store。
	s, cleanup := newAIStore(t)
	defer cleanup()
	// store 是显式注入的索引。
	store := knowledge.SharedStore("sqlite", nil)
	// a 是已注入向量能力的回复器。
	a := NewAIReplier("cid", s, nil).WithKnowledgeVector(&fakeEmbedder{}, store)
	a.ensureKnowledgeVector(context.Background())
	if a.knowledgeEmbedder == nil || a.knowledgeVectors != store {
		t.Fatalf("显式注入不应被覆盖: %+v", a)
	}
}
