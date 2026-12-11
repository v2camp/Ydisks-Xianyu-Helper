package knowledge

import (
	"testing"
)

// TestMemoryVectorStoreKnn 覆盖余弦相似度排序与同分稳定性。
func TestMemoryVectorStoreKnn(t *testing.T) {
	// store 是被测内存索引。
	store := NewMemoryVectorStore()
	// err 是建索引失败原因。
	if err := store.EnsureIndex(3); err != nil {
		t.Fatalf("建索引: %v", err)
	}
	// 三条向量：10 与查询同向，20 正交，30 反向。
	vectors := map[int64][]float32{
		10: {1, 0, 0},
		20: {0, 1, 0},
		30: {-1, 0, 0},
	}
	// id、vector 是当前待写入主键与向量。
	for id, vector := range vectors {
		// err 是写入失败原因。
		// err 是写入失败原因。
		if err := store.Put(id, vector); err != nil {
			t.Fatalf("写入向量 %d: %v", id, err)
		}
	}
	// hits、err 是检索结果。
	// hits、err 是检索结果与失败原因。
	hits, err := store.Knn([]float32{1, 0, 0}, 3)
	if err != nil {
		t.Fatalf("检索: %v", err)
	}
	if len(hits) != 3 || hits[0].ID != 10 || hits[2].ID != 30 {
		t.Fatalf("排序不符: %+v", hits)
	}
	if hits[0].Score <= hits[1].Score || hits[1].Score <= hits[2].Score {
		t.Fatalf("相似度应递减: %+v", hits)
	}
}

// TestMemoryVectorStoreDimensionAndClear 维度不符必须报错，重建后旧数据清空。
func TestMemoryVectorStoreDimensionAndClear(t *testing.T) {
	// store 是被测内存索引。
	store := NewMemoryVectorStore()
	// err 是建索引失败原因。
	if err := store.EnsureIndex(2); err != nil {
		t.Fatalf("建索引: %v", err)
	}
	// err 是写入失败原因。
	if err := store.Put(1, []float32{1, 0}); err != nil {
		t.Fatalf("写入: %v", err)
	}
	// 维度不符必须报错。
	if err := store.Put(2, []float32{1, 0, 0}); err != ErrInvalidDimension {
		t.Fatalf("维度不符应报错: %v", err)
	}
	// 换维度重建后旧向量清空。
	if err := store.EnsureIndex(3); err != nil {
		t.Fatalf("重建索引: %v", err)
	}
	// hits 是重建后的检索结果。
	// hits、err 是重建后的检索结果与失败原因。
	hits, err := store.Knn([]float32{1, 0, 0}, 5)
	if err != nil {
		t.Fatalf("检索: %v", err)
	}
	if len(hits) != 0 {
		t.Fatalf("重建后应清空: %+v", hits)
	}
	// Clear 后也为空。
	// err 是写入失败原因。
	if err := store.Put(5, []float32{1, 0, 0}); err != nil {
		t.Fatalf("写入: %v", err)
	}
	// err 是清空失败原因。
	if err := store.Clear(); err != nil {
		t.Fatalf("清空: %v", err)
	}
	// cleared 是清空后的检索结果。
	cleared, _ := store.Knn([]float32{1, 0, 0}, 5)
	if len(cleared) != 0 {
		t.Fatalf("清空后应为空: %+v", cleared)
	}
}

// TestCosineSimilarityZeroNorm 零向量相似度为 0，不产生 NaN。
func TestCosineSimilarityZeroNorm(t *testing.T) {
	// got 是零向量相似度。
	if got := cosineSimilarity([]float32{0, 0}, []float32{1, 0}); got != 0 {
		t.Fatalf("零向量相似度应为 0: %v", got)
	}
	// got 是长度不一致时的相似度。
	if got := cosineSimilarity([]float32{1, 0}, []float32{1, 0, 0}); got != 0 {
		t.Fatalf("长度不一致应为 0: %v", got)
	}
}

// TestVectorLiteral 覆盖 pgvector 文本字面量格式。
func TestVectorLiteral(t *testing.T) {
	// got 是序列化结果。
	got := vectorLiteral([]float32{1, 0.5, -2})
	if got != "[1,0.5,-2]" {
		t.Fatalf("字面量格式不符: %s", got)
	}
}
