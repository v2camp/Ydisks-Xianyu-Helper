package server

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"xianyu-go/internal/auth"
)

// mountVersionedChatTaskRoutes 挂载聊天和账号任务的 `/api/v1` 兼容入口。
func (s *Server) mountVersionedChatTaskRoutes(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(s.Auth.Middleware)
		r.Use(auth.RequireAuth)

		r.Get("/api/v1/chat/sessions", s.listChatSessions)
		r.Delete("/api/v1/chat/sessions", s.deleteChatSession)
		r.Get("/api/v1/chat/messages", s.listChatMessages)
		r.Get("/api/v1/chat/ai-diagnosis", s.getChatAIDiagnosis)
		r.Put("/api/v1/chat/ai-control", s.setChatAIControl)
		r.Post("/api/v1/chat/ai-simulate", s.simulateChatReply)
		r.Post("/api/v1/chat/messages", s.sendChatMessage)
		r.Post("/api/v1/chat/images", s.sendChatImage)
		r.Get("/api/v1/chat/items", s.listChatItems)
		r.Post("/api/v1/chat/item-cards", s.sendChatItemCard)
		r.Post("/api/v1/chat/read", s.markChatRead)
		r.Get("/api/v1/chat/ws", s.chatWebSocket)
		r.Get("/api/v1/events", s.userEventStream)
		r.Get("/api/v1/chat/quick-replies", s.listChatQuickReplies)
		r.Post("/api/v1/chat/quick-replies", s.createChatQuickReply)
		r.Delete("/api/v1/chat/quick-replies/{quick_reply_id}", s.deleteChatQuickReply)
		r.Get("/api/v1/chat/buyer-notes/{buyer_id}", s.getChatBuyerNote)
		r.Put("/api/v1/chat/buyer-notes/{buyer_id}", s.saveChatBuyerNote)

		r.Get("/api/v1/account-tasks/{cid}", s.getAccountTaskSettings)
		r.Put("/api/v1/account-tasks/{cid}", s.updateAccountTaskSettings)
		r.Get("/api/v1/account-tasks/{cid}/runs", s.listAccountTaskRuns)
		r.Post("/api/v1/account-tasks/{cid}/run", s.runAccountTask)
	})
}

// userEventStream 把统一事件流挂载为版本化入口，聊天 provider 始终接入。
// 运营线程 Hub 未装配时只保留聊天 provider，不能让统一端点整体失败。
func (s *Server) userEventStream(w http.ResponseWriter, r *http.Request) {
	// providers 是本次连接启用的事件来源，首个固定为聊天 provider。
	providers := []userEventProvider{s.chatEventProvider()}
	// hub 是运营线程实时事件 Hub；nil 表示未装配，此时只接入聊天 provider。
	if hub := s.opsThreadEvents(); hub != nil {
		// 仅在运营线程 Hub 已装配时追加运营事件 provider，避免 nil Hub 阻断聊天事件。
		providers = append(providers, opsThreadEventProvider{hub: hub})
	}
	s.serveUserEventStream(w, r, providers...)
}
