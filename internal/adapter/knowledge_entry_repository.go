package adapter

import (
	"context"
	"errors"

	knowledgeadminapp "xianyu-go/internal/application/knowledgeadmin"
	"xianyu-go/internal/db"
)

// KnowledgeEntryRepository 把知识条目持久化模型转换为应用模型，隔离 db 类型。
type KnowledgeEntryRepository struct {
	// store 是知识条目仓储入口。
	store *db.KnowledgeEntries
}

// NewKnowledgeEntryRepository 构造知识条目适配器。
func NewKnowledgeEntryRepository(store *db.KnowledgeEntries) *KnowledgeEntryRepository {
	return &KnowledgeEntryRepository{store: store}
}

// List 列出某用户全部条目。
func (r *KnowledgeEntryRepository) List(ctx context.Context, userID int64) ([]knowledgeadminapp.Entry, error) {
	// rows、err 是持久化条目与失败原因。
	rows, err := r.store.List(ctx, userID)
	if err != nil {
		return nil, err
	}
	// result 是转换后的应用模型列表。
	result := make([]knowledgeadminapp.Entry, 0, len(rows))
	// row 是当前遍历到的持久化条目。
	for _, row := range rows {
		result = append(result, toKnowledgeEntryApp(row))
	}
	return result, nil
}

// Create 写入条目并回填主键。
func (r *KnowledgeEntryRepository) Create(ctx context.Context, entry *knowledgeadminapp.Entry) error {
	// row 是待写入的持久化模型。
	row := fromKnowledgeEntryApp(entry)
	// err 是仓储写入失败原因。
	if err := r.store.Create(ctx, row); err != nil {
		return err
	}
	entry.ID = row.ID
	return nil
}

// Update 覆盖写入条目可变字段。
func (r *KnowledgeEntryRepository) Update(ctx context.Context, entry *knowledgeadminapp.Entry) error {
	// row 是待写入的持久化模型。
	row := fromKnowledgeEntryApp(entry)
	// err 是仓储更新失败原因。
	if err := r.store.Update(ctx, row); err != nil {
		if errors.Is(err, db.ErrNotFound) {
			return knowledgeadminapp.ErrNotFound
		}
		return err
	}
	return nil
}

// Delete 按主键与归属删除条目。
func (r *KnowledgeEntryRepository) Delete(ctx context.Context, userID, entryID int64) error {
	// err 是仓储删除失败原因。
	if err := r.store.Delete(ctx, userID, entryID); err != nil {
		if errors.Is(err, db.ErrNotFound) {
			return knowledgeadminapp.ErrNotFound
		}
		return err
	}
	return nil
}

// toKnowledgeEntryApp 把持久化模型转换为应用模型。
func toKnowledgeEntryApp(row *db.KnowledgeEntry) knowledgeadminapp.Entry {
	return knowledgeadminapp.Entry{
		ID: row.ID, UserID: row.UserID, Scope: row.Scope, ScopeID: row.ScopeID, Kind: row.Kind,
		Title: row.Title, Content: row.Content, Enabled: row.Enabled, Source: row.Source,
	}
}

// fromKnowledgeEntryApp 把应用模型转换为持久化模型。
func fromKnowledgeEntryApp(entry *knowledgeadminapp.Entry) *db.KnowledgeEntry {
	return &db.KnowledgeEntry{
		ID: entry.ID, UserID: entry.UserID, Scope: entry.Scope, ScopeID: entry.ScopeID, Kind: entry.Kind,
		Title: entry.Title, Content: entry.Content, Enabled: entry.Enabled, Source: entry.Source,
	}
}
