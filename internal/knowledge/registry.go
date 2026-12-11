// registry.go 提供进程级共享的向量索引实例。
//
// 为什么共享：索引是「条目的派生缓存」，不是账号级状态。每个回复器各建一份会让
// 同一批条目在多个实例里重复嵌入，且重建索引时只清到其中一份。
// 共享后，一次重建对所有回复器同时生效。
package knowledge

import (
	"database/sql"
	"sync"
)

// sharedStoreState 是共享索引的内部状态；mu 保护 store 与 kind 的一致性。
var sharedStoreState struct {
	// mu 保护 store 与 kind 的读写。
	mu sync.Mutex
	// store 是当前共享索引；nil 表示尚未构造或已被重置。
	store VectorStore
	// kind 是构造该实例时使用的后端标识。
	kind string
}

// SharedStore 返回进程级共享的向量索引。
// kind 取 "postgres" 且 db 非空时使用数据库实现，其余后端使用纯 Go 内存实现。
// 后端标识变化时会丢弃旧实例，避免内存与数据库两种索引混用。
func SharedStore(kind string, db *sql.DB) VectorStore {
	sharedStoreState.mu.Lock()
	defer sharedStoreState.mu.Unlock()
	if sharedStoreState.store != nil && sharedStoreState.kind == kind {
		return sharedStoreState.store
	}
	if kind == "postgres" && db != nil {
		sharedStoreState.store = NewPgVectorStore(db)
	} else {
		sharedStoreState.store = NewMemoryVectorStore()
	}
	sharedStoreState.kind = kind
	return sharedStoreState.store
}

// ResetSharedStore 清空并丢弃共享索引，下次 SharedStore 调用会构造空实例。
// 返回清空失败原因；实例丢弃仍会执行，避免一次清空失败让索引永久卡在旧数据上。
func ResetSharedStore() error {
	sharedStoreState.mu.Lock()
	defer sharedStoreState.mu.Unlock()
	// err 是清空旧索引的失败原因。
	var err error
	if sharedStoreState.store != nil {
		err = sharedStoreState.store.Clear()
	}
	sharedStoreState.store = nil
	sharedStoreState.kind = ""
	return err
}
