package knowledge

import (
	"testing"
)

// TestSharedStoreReusesSameBackend 断言同后端标识复用同一实例，避免重复嵌入与清空不彻底。
func TestSharedStoreReusesSameBackend(t *testing.T) {
	// first 是首次取得的实例。
	first := SharedStore("sqlite", nil)
	// second 是再次取得的实例。
	second := SharedStore("sqlite", nil)
	if first != second {
		t.Fatal("同后端标识应复用同一实例")
	}
}

// TestSharedStoreSwitchesBackend 断言后端标识变化时丢弃旧实例，防止内存与数据库索引混用。
func TestSharedStoreSwitchesBackend(t *testing.T) {
	// memory 是内存后端实例。
	memory := SharedStore("sqlite", nil)
	// switched 是切换后端标识后的实例。
	switched := SharedStore("memory", nil)
	if memory == switched {
		t.Fatal("后端标识变化应丢弃旧实例")
	}
}

// TestResetSharedStore 断言重置后数据被清空且下次取得的是新实例。
func TestResetSharedStore(t *testing.T) {
	// store 是当前实例。
	store := SharedStore("sqlite", nil)
	// err 是建立索引失败原因。
	if err := store.EnsureIndex(2); err != nil {
		t.Fatalf("建索引: %v", err)
	}
	// err 是写入向量失败原因。
	if err := store.Put(1, []float32{1, 0}); err != nil {
		t.Fatalf("写入向量: %v", err)
	}
	// err 是重置失败原因。
	if err := ResetSharedStore(); err != nil {
		t.Fatalf("重置失败: %v", err)
	}
	// fresh 是重置后取得的实例。
	fresh := SharedStore("sqlite", nil)
	if fresh == store {
		t.Fatal("重置后应返回新实例")
	}
	// hits 是空索引的检索结果。
	hits, err := fresh.Knn([]float32{1, 0}, 3)
	if err != nil || len(hits) != 0 {
		t.Fatalf("重置后索引应为空: %+v err=%v", hits, err)
	}
}
