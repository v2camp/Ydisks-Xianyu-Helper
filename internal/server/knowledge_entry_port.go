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
}

// knowledgeEntriesApplication 返回知识库条目管理用例。
func (server *Server) knowledgeEntriesApplication() KnowledgeEntriesPort {
	return server.applicationServiceSet().knowledgeEntries
}
