package server

import (
	"context"

	knowledgeadminapp "xianyu-go/internal/application/knowledgeadmin"
)

// KnowledgeEntriesPort 定义知识库条目管理 HTTP transport 所需的最小用例能力。
type KnowledgeEntriesPort interface {
	List(context.Context, int64) ([]knowledgeadminapp.Entry, error)
	Create(context.Context, int64, knowledgeadminapp.Entry) (int64, error)
	Update(context.Context, int64, int64, knowledgeadminapp.Entry) error
	Delete(context.Context, int64, int64) error
	// Rebuild 全量重建向量索引，返回已向量化的条目数。
	Rebuild(context.Context, int64) (int, error)
}

// knowledgeEntriesApplication 返回知识库条目管理用例。
func (server *Server) knowledgeEntriesApplication() KnowledgeEntriesPort {
	return server.applicationServiceSet().knowledgeEntries
}
