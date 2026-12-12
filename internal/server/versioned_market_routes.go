package server

import (
	"github.com/go-chi/chi/v5"

	"xianyu-go/internal/auth"
)

// mountVersionedMarket 挂载市场情报的 `/api/v1` 入口。
// M1 只提供人工导入、候选查询与设置读写，不含关键词扫描与交易动作。
func (s *Server) mountVersionedMarket(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(s.Auth.Middleware)
		r.Use(auth.RequireAuth)
		r.Get("/api/v1/market/candidates", s.listMarketCandidates)
		r.Get("/api/v1/market/candidates/{candidate_id}", s.getMarketCandidate)
		r.Patch("/api/v1/market/candidates/{candidate_id}", s.updateMarketCandidate)
		r.Get("/api/v1/market/settings", s.getMarketSettings)
		r.Put("/api/v1/market/settings", s.updateMarketSettings)
		r.Post("/api/v1/market/import", s.importMarketLinks)
		r.Post("/api/v1/market/scan", s.scanMarket)
		r.Get("/api/v1/market/scan-runs", s.listMarketScanRuns)
	})
}
