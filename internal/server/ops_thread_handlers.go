// ops_thread_handlers.go 提供运营 Agent 后台线程的管理员 HTTP 接口。
//
// 处理器只做参数解析、应用用例调用与错误映射；线程归属、内容校验与实时推送在下层。
package server

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	opschatapp "xianyu-go/internal/application/opschat"
	"xianyu-go/internal/auth"
)

// opsThreadDTO 是运营线程响应 DTO。
type opsThreadDTO struct {
	// ID 是线程主键。
	ID int64 `json:"id"`
	// ThreadDate 是线程日期。
	ThreadDate string `json:"thread_date"`
	// Title 是线程标题。
	Title string `json:"title"`
	// LastMessageAt 是最近消息 Unix 毫秒时间。
	LastMessageAt int64 `json:"last_message_at"`
	// LastMessagePreview 是最近消息预览。
	LastMessagePreview string `json:"last_message_preview"`
}

// opsThreadMessageDTO 是线程消息响应 DTO。
type opsThreadMessageDTO struct {
	// ID 是消息主键。
	ID int64 `json:"id"`
	// ThreadID 是所属线程主键。
	ThreadID int64 `json:"thread_id"`
	// Actor 是发言方。
	Actor string `json:"actor"`
	// SourceChannel 是来源通道。
	SourceChannel string `json:"source_channel"`
	// Direction 是消息方向。
	Direction string `json:"direction"`
	// Content 是消息正文。
	Content string `json:"content"`
	// Status 是消息状态。
	Status string `json:"status"`
	// PendingActionID 是关联待确认动作主键。
	PendingActionID int64 `json:"pending_action_id"`
	// CreatedAt 是消息时间 Unix 毫秒。
	CreatedAt int64 `json:"created_at"`
}

// opsThreadListResponse 是线程列表响应。
type opsThreadListResponse struct {
	// Threads 是线程列表。
	Threads []opsThreadDTO `json:"threads"`
}

// opsThreadMessageListResponse 是线程消息分页响应。
type opsThreadMessageListResponse struct {
	// Messages 是按时间正序的消息。
	Messages []opsThreadMessageDTO `json:"messages"`
	// HasMore 表示是否还有更早消息。
	HasMore bool `json:"has_more"`
}

// opsThreadSendRequest 是发送请求。
type opsThreadSendRequest struct {
	// Content 是纯文本正文。
	Content string `json:"content"`
}

// opsThreadSendResponse 是发送成功响应。
type opsThreadSendResponse struct {
	// Message 是已落库消息。
	Message opsThreadMessageDTO `json:"message"`
	// Thread 是更新后的线程。
	Thread opsThreadDTO `json:"thread"`
}

// opsChannelDTO 是通道状态响应。
type opsChannelDTO struct {
	// Channel 是通道标识。
	Channel string `json:"channel"`
	// Label 是展示名称。
	Label string `json:"label"`
	// Available 表示是否可用。
	Available bool `json:"available"`
	// Status 是 ready、unconfigured 或 error。
	Status string `json:"status"`
}

// opsCancelTurnResponse 是取消回合的响应。
type opsCancelTurnResponse struct {
	// Cancelled 表示回合已被取消。
	Cancelled bool `json:"cancelled"`
}

// opsChannelListResponse 是通道列表响应。
type opsChannelListResponse struct {
	// Channels 是通道状态列表。
	Channels []opsChannelDTO `json:"channels"`
}

// mountVersionedOpsThreadRoutes 挂载管理员线程接口；与旧 QQ 会话接口分开，后者保持兼容。
func (s *Server) mountVersionedOpsThreadRoutes(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(s.Auth.Middleware)
		r.Use(auth.RequireAuth)
		r.Use(auth.RequireAdmin)
		r.Get("/api/v1/agent/ops/threads", s.opsThreads)
		r.Get("/api/v1/agent/ops/threads/{id}/messages", s.opsThreadMessages)
		r.Post("/api/v1/agent/ops/threads/today/messages", s.sendOpsThreadMessage)
		r.Get("/api/v1/agent/ops/channels", s.opsChannels)
		r.Post("/api/v1/agent/ops/pending-actions/{id}/confirm", s.confirmOpsPendingAction)
		r.Post("/api/v1/agent/ops/pending-actions/{id}/cancel", s.cancelOpsPendingAction)
		r.Get("/api/v1/agent/ops/threads/{id}/pending-actions", s.opsPendingActions)
		r.Post("/api/v1/agent/ops/threads/{id}/cancel", s.cancelOpsTurn)
	})
}

// opsThreads 返回当前管理员最近线程。
func (s *Server) opsThreads(w http.ResponseWriter, r *http.Request) {
	// sess 是当前请求的认证会话，用于按用户隔离运营线程。
	sess := auth.SessionFromContext(r.Context())
	// limit 是本次请求的线程条数上限；非法或缺失时使用默认值。
	limit := parsePositiveInt(r.URL.Query().Get("limit"), 30)
	// threads、err 是线程列表及查询错误。
	threads, err := s.opsThreadApplication().Threads(r.Context(), sess.UserID, limit)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "读取运营线程失败")
		return
	}
	// response 是按 DTO 转换后的线程列表。
	response := opsThreadListResponse{Threads: make([]opsThreadDTO, 0, len(threads))}
	// thread 是当前待转换的线程。
	for _, thread := range threads {
		response.Threads = append(response.Threads, newOpsThreadDTO(thread))
	}
	writeJSON(w, http.StatusOK, response)
}

// opsThreadMessages 返回指定线程消息页。
func (s *Server) opsThreadMessages(w http.ResponseWriter, r *http.Request) {
	// sess 是当前请求的认证会话，用于按用户隔离运营线程消息。
	sess := auth.SessionFromContext(r.Context())
	// threadID 是路径中的线程主键；非法值属于请求错误。
	threadID, parseErr := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if parseErr != nil || threadID <= 0 {
		writeErr(w, http.StatusBadRequest, "运营线程标识无效")
		return
	}
	// beforeID 是更早消息的游标；缺失时读取最新一页。
	beforeID, _ := strconv.ParseInt(r.URL.Query().Get("before_id"), 10, 64)
	// limit 是本次请求的条数上限；非法或缺失时使用默认值。
	limit := parsePositiveInt(r.URL.Query().Get("limit"), 50)
	// page、err 是应用层消息页及查询错误。
	page, err := s.opsThreadApplication().Messages(r.Context(), sess.UserID, threadID, beforeID, limit)
	if err != nil {
		writeOpsThreadError(w, err, "读取运营线程消息失败")
		return
	}
	// response 是按 DTO 转换后的消息页。
	response := opsThreadMessageListResponse{Messages: make([]opsThreadMessageDTO, 0, len(page.Messages)), HasMore: page.HasMore}
	// message 是当前待转换的线程消息。
	for _, message := range page.Messages {
		response.Messages = append(response.Messages, newOpsThreadMessageDTO(message))
	}
	writeJSON(w, http.StatusOK, response)
}

// sendOpsThreadMessage 向今日线程发送一条管理员消息。
func (s *Server) sendOpsThreadMessage(w http.ResponseWriter, r *http.Request) {
	// sess 是当前请求的认证会话，用于按用户隔离运营线程消息。
	sess := auth.SessionFromContext(r.Context())
	// payload 是本次发送请求 DTO。
	var payload opsThreadSendRequest
	// decodeErr 是请求体 JSON 解析失败原因。
	if decodeErr := decodeJSON(r, &payload); decodeErr != nil {
		writeErr(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	// message、thread、err 是发送结果及失败原因。
	message, thread, err := s.opsThreadApplication().SendAdminMessage(r.Context(), sess.UserID, payload.Content)
	if err != nil {
		writeOpsThreadError(w, err, "运营消息发送失败")
		return
	}
	writeJSON(w, http.StatusCreated, opsThreadSendResponse{Message: newOpsThreadMessageDTO(message), Thread: newOpsThreadDTO(thread)})
}

// opsChannels 返回通道选择器状态。
func (s *Server) opsChannels(w http.ResponseWriter, r *http.Request) {
	// sess 是当前请求的认证会话，用于按用户隔离运营通道状态。
	sess := auth.SessionFromContext(r.Context())
	// channels、err 是通道状态列表及查询错误。
	channels, err := s.opsThreadApplication().Channels(r.Context(), sess.UserID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "读取运营通道失败")
		return
	}
	// response 是按 DTO 转换后的通道列表。
	response := opsChannelListResponse{Channels: make([]opsChannelDTO, 0, len(channels))}
	// channel 是当前待转换的通道状态。
	for _, channel := range channels {
		response.Channels = append(response.Channels, opsChannelDTO{
			Channel: channel.Channel, Label: channel.Label, Available: channel.Available, Status: channel.Status,
		})
	}
	writeJSON(w, http.StatusOK, response)
}

// cancelOpsTurn 取消指定线程的在途回合；成功时无响应体。
func (s *Server) cancelOpsTurn(w http.ResponseWriter, r *http.Request) {
	// sess 是当前请求的认证会话，用于按用户隔离运营线程。
	sess := auth.SessionFromContext(r.Context())
	// threadID 是路径中的线程主键；非法值属于请求错误。
	threadID, parseErr := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if parseErr != nil || threadID <= 0 {
		writeErr(w, http.StatusBadRequest, "运营线程标识无效")
		return
	}
	// err 是本次调用的失败原因。
	if err := s.opsThreadApplication().CancelTurn(r.Context(), sess.UserID, threadID); err != nil {
		writeOpsThreadError(w, err, "取消运营回合失败")
		return
	}
	writeJSON(w, http.StatusOK, opsCancelTurnResponse{Cancelled: true})
}

// writeOpsThreadError 把线程应用错误映射为统一 HTTP 响应。
func writeOpsThreadError(w http.ResponseWriter, err error, fallback string) {
	switch {
	case errors.Is(err, opschatapp.ErrInvalidThreadContent):
		writeErr(w, http.StatusBadRequest, "消息内容为空或超过 4000 字符")
	case errors.Is(err, opschatapp.ErrThreadNotFound):
		writeErr(w, http.StatusNotFound, "运营线程不存在")
	case errors.Is(err, opschatapp.ErrTurnInProgress):
		writeErr(w, http.StatusConflict, "运营 Agent 正在处理上一条消息")
	case errors.Is(err, opschatapp.ErrTurnNotRunning):
		writeErr(w, http.StatusConflict, "当前线程没有在途回合")
	case errors.Is(err, opschatapp.ErrPendingActionNotFound):
		writeErr(w, http.StatusNotFound, "待确认动作不存在")
	case errors.Is(err, opschatapp.ErrPendingActionExpired):
		writeErr(w, http.StatusConflict, "待确认动作已过期，请重新发起")
	case errors.Is(err, opschatapp.ErrPendingActionResolved):
		writeErr(w, http.StatusConflict, "待确认动作已处理")
	case errors.Is(err, opschatapp.ErrActionNotAllowed), errors.Is(err, opschatapp.ErrInvalidActionArguments):
		writeErr(w, http.StatusBadRequest, "待确认动作参数无效")
	case errors.Is(err, opschatapp.ErrActionUnavailable):
		writeErr(w, http.StatusServiceUnavailable, "动作执行未装配")
	default:
		writeErr(w, http.StatusInternalServerError, fallback)
	}
}

// newOpsThreadDTO 把应用线程转换为 DTO。
func newOpsThreadDTO(thread opschatapp.Thread) opsThreadDTO {
	return opsThreadDTO{ID: thread.ID, ThreadDate: thread.ThreadDate, Title: thread.Title,
		LastMessageAt: thread.LastMessageAt, LastMessagePreview: thread.LastMessagePreview}
}

// newOpsThreadMessageDTO 把应用消息转换为 DTO。
func newOpsThreadMessageDTO(message opschatapp.ThreadMessage) opsThreadMessageDTO {
	return opsThreadMessageDTO{ID: message.ID, ThreadID: message.ThreadID, Actor: message.Actor,
		SourceChannel: message.SourceChannel, Direction: message.Direction, Content: message.Content,
		Status: message.Status, PendingActionID: message.PendingActionID, CreatedAt: message.CreatedAt}
}

// opsThreadApplication 返回运营后台线程用例。
func (server *Server) opsThreadApplication() OpsThreadPort {
	return server.applicationServiceSet().opsThreads
}
