// knowledge_index_adapter.go 把知识索引重建能力适配成应用层端口。
//
// 适配器负责「先清派生缓存、再全量索引」这一组合动作；
// 应用层只表达「重建该用户的索引」这一意图，不感知索引后端。
package adapter

import (
	"context"
	"errors"

	knowledgeadminapp "xianyu-go/internal/application/knowledgeadmin"
	"xianyu-go/internal/db"
	"xianyu-go/internal/engine"
	"xianyu-go/internal/knowledgeindex"
)

// KnowledgeIndexRebuilder 是向量索引重建适配器。
type KnowledgeIndexRebuilder struct {
	// store 提供设置读取与知识条目读取。
	store *db.Store
}

// NewKnowledgeIndexRebuilder 构造重建适配器；store 为 nil 时返回 nil。
func NewKnowledgeIndexRebuilder(store *db.Store) *KnowledgeIndexRebuilder {
	if store == nil {
		return nil
	}
	return &KnowledgeIndexRebuilder{store: store}
}

// Rebuild 先清空进程级索引与条目向量缓存，再按当前配置全量重建。
// 先清后建保证「条目删除后其向量不会残留」；重建失败时索引为空，检索自动回落关键词。
func (r *KnowledgeIndexRebuilder) Rebuild(ctx context.Context, userID int64) (int, error) {
	if r == nil || r.store == nil || userID <= 0 {
		return 0, knowledgeadminapp.ErrIndexDisabled
	}
	// err 是清空旧索引失败的原因；清空失败仍会继续重建，避免索引永久卡在旧数据。
	if err := engine.ResetKnowledgeVectorIndex(); err != nil {
		return 0, err
	}
	// indexed、err 是已向量化条目数与失败原因。
	indexed, err := knowledgeindex.New(r.store).Rebuild(ctx, userID)
	if errors.Is(err, knowledgeindex.ErrEmbedderDisabled) {
		return 0, knowledgeadminapp.ErrIndexDisabled
	}
	return indexed, err
}
