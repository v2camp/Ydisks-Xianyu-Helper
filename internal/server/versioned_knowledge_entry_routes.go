package server

import (
	"github.com/go-chi/chi/v5"

	"xianyu-go/internal/auth"
)

// mountVersionedKnowledgeEntries 挂载知识库条目的 `/api/v1` 入口。
func (s *Server) mountVersionedKnowledgeEntries(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(s.Auth.Middleware)
		r.Use(auth.RequireAuth)
		r.Get("/api/v1/knowledge-entries", s.listKnowledgeEntries)
		r.Post("/api/v1/knowledge-entries", s.createKnowledgeEntry)
		r.Put("/api/v1/knowledge-entries/{entry_id}", s.updateKnowledgeEntry)
		r.Delete("/api/v1/knowledge-entries/{entry_id}", s.deleteKnowledgeEntry)
		r.Post("/api/v1/knowledge-entries/rebuild", s.rebuildKnowledgeIndex)
	})
}
