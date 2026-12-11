// Package knowledge 提供知识库条目的向量检索抽象与纯 Go 实现。
// 设计约束：向量是可重建的派生缓存，数据库仍是唯一事实源；未配置 embedding 时必须可降级。
package knowledge

import (
	"context"
	"errors"
	"math"
	"sort"
	"sync"
)

// ErrInvalidDimension 表示向量维度与索引不一致。
var ErrInvalidDimension = errors.New("向量维度不一致")

// ScoredID 是一条检索结果。
type ScoredID struct {
	// ID 是知识条目主键。
	ID int64
	// Score 是相似度得分，越大越相似。
	Score float32
}

// Embedder 把文本转换为向量。
type Embedder interface {
	// Embed 批量生成向量；返回顺序与输入一致。
	Embed(ctx context.Context, texts []string) ([][]float32, error)
	// Dim 返回向量维度。
	Dim() int
}

// VectorStore 是向量索引的最小能力；实现可以是内存或数据库。
type VectorStore interface {
	// EnsureIndex 确保索引按给定维度就绪；维度变化时清空旧数据。
	EnsureIndex(dim int) error
	// Put 写入或覆盖一条向量。
	Put(id int64, embedding []float32) error
	// Delete 删除一条向量。
	Delete(id int64) error
	// Knn 返回与查询向量最接近的 k 条结果。
	Knn(embedding []float32, k int) ([]ScoredID, error)
	// Clear 清空索引。
	Clear() error
}

// memoryVectorStore 是纯 Go 暴力的余弦相似度索引，用于未配置数据库向量扩展的场景。
type memoryVectorStore struct {
	// mu 保护 vectors 与 dim 的并发读写。
	mu sync.RWMutex
	// dim 是当前索引维度；0 表示尚未初始化。
	dim int
	// vectors 是主键到向量的映射。
	vectors map[int64][]float32
}

// NewMemoryVectorStore 构造内存向量索引。
func NewMemoryVectorStore() VectorStore {
	return &memoryVectorStore{vectors: make(map[int64][]float32)}
}

// EnsureIndex 确保索引按给定维度就绪；维度变化时清空旧数据。
func (s *memoryVectorStore) EnsureIndex(dim int) error {
	if dim <= 0 {
		return ErrInvalidDimension
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.dim != 0 && s.dim != dim {
		s.vectors = make(map[int64][]float32)
	}
	s.dim = dim
	return nil
}

// Put 写入或覆盖一条向量。
func (s *memoryVectorStore) Put(id int64, embedding []float32) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.dim != 0 && len(embedding) != s.dim {
		return ErrInvalidDimension
	}
	// 复制一份，避免调用方后续修改切片影响索引。
	copied := make([]float32, len(embedding))
	copy(copied, embedding)
	s.vectors[id] = copied
	return nil
}

// Delete 删除一条向量。
func (s *memoryVectorStore) Delete(id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.vectors, id)
	return nil
}

// Knn 返回与查询向量最接近的 k 条结果；同分按主键升序保证可复现。
func (s *memoryVectorStore) Knn(embedding []float32, k int) ([]ScoredID, error) {
	if k <= 0 {
		return nil, nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.dim != 0 && len(embedding) != s.dim {
		return nil, ErrInvalidDimension
	}
	// results 是全部候选的相似度。
	results := make([]ScoredID, 0, len(s.vectors))
	// id、vector 是当前候选主键与向量。
	for id, vector := range s.vectors {
		results = append(results, ScoredID{ID: id, Score: cosineSimilarity(embedding, vector)})
	}
	sort.Slice(results /* 按得分降序、同分按主键升序 */, func(i, j int) bool {
		if results[i].Score == results[j].Score {
			return results[i].ID < results[j].ID
		}
		return results[i].Score > results[j].Score
	})
	if len(results) > k {
		results = results[:k]
	}
	return results, nil
}

// Clear 清空索引。
func (s *memoryVectorStore) Clear() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.vectors = make(map[int64][]float32)
	return nil
}

// cosineSimilarity 计算两个向量的余弦相似度；任一范数为 0 时返回 0。
func cosineSimilarity(a, b []float32) float32 {
	if len(a) != len(b) || len(a) == 0 {
		return 0
	}
	// dot、normA、normB 是点积与两个范数。
	var dot, normA, normB float64
	// i 是当前向量分量下标。
	for i := range a {
		// av、bv 是两个向量在该分量的浮点值。
		av, bv := float64(a[i]), float64(b[i])
		dot += av * bv
		normA += av * av
		normB += bv * bv
	}
	if normA == 0 || normB == 0 {
		return 0
	}
	return float32(dot / (math.Sqrt(normA) * math.Sqrt(normB)))
}
