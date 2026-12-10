package server

import (
	"github.com/go-chi/chi/v5"

	"xianyu-go/internal/auth"
)

// mountVersionedProductProfiles 挂载货品档案的 `/api/v1` 入口。
func (s *Server) mountVersionedProductProfiles(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(s.Auth.Middleware)
		r.Use(auth.RequireAuth)
		r.Get("/api/v1/product-profiles", s.listProductProfiles)
		r.Post("/api/v1/product-profiles", s.createProductProfile)
		r.Get("/api/v1/product-profiles/{profile_id}", s.getProductProfile)
		r.Put("/api/v1/product-profiles/{profile_id}", s.updateProductProfile)
		r.Delete("/api/v1/product-profiles/{profile_id}", s.deleteProductProfile)
		r.Post("/api/v1/product-profiles/{profile_id}/bindings", s.bindProductProfile)
		r.Delete("/api/v1/product-profiles/{profile_id}/bindings/{cookie_id}/{item_id}", s.unbindProductProfile)
	})
}
