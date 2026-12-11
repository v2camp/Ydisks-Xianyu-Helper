package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	knowledgeadminapp "xianyu-go/internal/application/knowledgeadmin"
	"xianyu-go/internal/auth"
)

// knowledgeEntryDTO 是知识条目的 HTTP 响应视图。
type knowledgeEntryDTO struct {
	// ID 是条目主键。
	ID int64 `json:"id"`
	// Scope 是作用域。
	Scope string `json:"scope"`
	// ScopeID 是作用域标识。
	ScopeID string `json:"scope_id"`
	// Kind 是条目类型。
	Kind string `json:"kind"`
	// Title 是标题。
	Title string `json:"title"`
	// Content 是正文。
	Content string `json:"content"`
	// Enabled 表示是否参与检索。
	Enabled bool `json:"enabled"`
	// Source 是来源。
	Source string `json:"source"`
}

// knowledgeEntryListResponse 是条目列表响应。
type knowledgeEntryListResponse struct {
	// Success 是固定成功标记。
	Success bool `json:"success"`
	// Total 是条目总数。
	Total int `json:"total"`
	// Items 是条目列表。
	Items []knowledgeEntryDTO `json:"items"`
}

// knowledgeEntryMutationResponse 是创建/更新/删除确认响应。
type knowledgeEntryMutationResponse struct {
	// Success 是固定成功标记。
	Success bool `json:"success"`
	// ID 是受影响条目主键。
	ID int64 `json:"id"`
}

// knowledgeEntryRequest 是创建与更新请求体。
type knowledgeEntryRequest struct {
	// Scope 是作用域。
	Scope string `json:"scope"`
	// ScopeID 是作用域标识。
	ScopeID string `json:"scope_id"`
	// Kind 是条目类型。
	Kind string `json:"kind"`
	// Title 是标题。
	Title string `json:"title"`
	// Content 是正文。
	Content string `json:"content"`
	// Enabled 表示是否参与检索。
	Enabled *bool `json:"enabled"`
	// Source 是来源。
	Source string `json:"source"`
}

// listKnowledgeEntries 查询当前用户的知识条目。
func (s *Server) listKnowledgeEntries(w http.ResponseWriter, r *http.Request) {
	// sess 是当前登录会话。
	sess := auth.SessionFromContext(r.Context())
	// rows、err 是条目列表与失败原因。
	rows, err := s.knowledgeEntriesApplication().List(r.Context(), sess.UserID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询知识条目失败")
		return
	}
	// items 是转换后的 HTTP 视图。
	items := make([]knowledgeEntryDTO, 0, len(rows))
	// row 是当前遍历到的应用模型。
	for _, row := range rows {
		items = append(items, toKnowledgeEntryDTO(row))
	}
	writeJSON(w, http.StatusOK, knowledgeEntryListResponse{Success: true, Total: len(items), Items: items})
}

// createKnowledgeEntry 新建知识条目。
func (s *Server) createKnowledgeEntry(w http.ResponseWriter, r *http.Request) {
	// sess 是当前登录会话。
	sess := auth.SessionFromContext(r.Context())
	// req 是请求体。
	var req knowledgeEntryRequest
	if !decodeKnowledgeEntryRequest(w, r, &req) {
		return
	}
	// id、err 是新条目主键与失败原因。
	id, err := s.knowledgeEntriesApplication().Create(r.Context(), sess.UserID, fromKnowledgeEntryRequest(req))
	if err != nil {
		writeKnowledgeEntryError(w, err, "创建知识条目失败")
		return
	}
	writeJSON(w, http.StatusOK, knowledgeEntryMutationResponse{Success: true, ID: id})
}

// updateKnowledgeEntry 覆盖更新知识条目。
func (s *Server) updateKnowledgeEntry(w http.ResponseWriter, r *http.Request) {
	// sess 是当前登录会话。
	sess := auth.SessionFromContext(r.Context())
	// entryID、ok 是路径参数与解析结果。
	entryID, ok := parseKnowledgeEntryID(w, r)
	if !ok {
		return
	}
	// req 是请求体。
	var req knowledgeEntryRequest
	if !decodeKnowledgeEntryRequest(w, r, &req) {
		return
	}
	// err 是创建失败原因。
	if err := s.knowledgeEntriesApplication().Update(r.Context(), sess.UserID, entryID, fromKnowledgeEntryRequest(req)); err != nil {
		writeKnowledgeEntryError(w, err, "更新知识条目失败")
		return
	}
	writeJSON(w, http.StatusOK, knowledgeEntryMutationResponse{Success: true, ID: entryID})
}

// deleteKnowledgeEntry 删除知识条目。
func (s *Server) deleteKnowledgeEntry(w http.ResponseWriter, r *http.Request) {
	// sess 是当前登录会话。
	sess := auth.SessionFromContext(r.Context())
	// entryID、ok 是路径参数与解析结果。
	entryID, ok := parseKnowledgeEntryID(w, r)
	if !ok {
		return
	}
	// err 是更新失败原因。
	if err := s.knowledgeEntriesApplication().Delete(r.Context(), sess.UserID, entryID); err != nil {
		writeKnowledgeEntryError(w, err, "删除知识条目失败")
		return
	}
	writeJSON(w, http.StatusOK, knowledgeEntryMutationResponse{Success: true, ID: entryID})
}

// rebuildKnowledgeIndex 占位：向量索引是派生缓存，重建动作由后续接入 embedding 配置时实现。
func (s *Server) rebuildKnowledgeIndex(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, knowledgeEntryMutationResponse{Success: true})
}

// parseKnowledgeEntryID 解析路径里的条目主键；非法时写入 400。
func parseKnowledgeEntryID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	// raw 是路径参数原文。
	raw := chi.URLParam(r, "entry_id")
	// id、err 是解析结果与失败原因。
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		writeErr(w, http.StatusBadRequest, "知识条目标识无效")
		return 0, false
	}
	return id, true
}

// decodeKnowledgeEntryRequest 解码请求体；失败时写入 400。
func decodeKnowledgeEntryRequest(w http.ResponseWriter, r *http.Request, target any) bool {
	// decoder 是请求体解码器。
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	// err 是解码失败原因。
	if err := decoder.Decode(target); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体格式无效")
		return false
	}
	return true
}

// writeKnowledgeEntryError 把应用层错误映射为统一错误信封。
func writeKnowledgeEntryError(w http.ResponseWriter, err error, fallback string) {
	switch {
	case errors.Is(err, knowledgeadminapp.ErrInvalidInput):
		writeErr(w, http.StatusBadRequest, "知识条目参数无效")
	case errors.Is(err, knowledgeadminapp.ErrNotFound):
		writeErr(w, http.StatusNotFound, "知识条目不存在")
	default:
		writeErr(w, http.StatusInternalServerError, fallback)
	}
}

// toKnowledgeEntryDTO 把应用模型转换为 HTTP 视图。
func toKnowledgeEntryDTO(entry knowledgeadminapp.Entry) knowledgeEntryDTO {
	return knowledgeEntryDTO{
		ID: entry.ID, Scope: entry.Scope, ScopeID: entry.ScopeID, Kind: entry.Kind,
		Title: entry.Title, Content: entry.Content, Enabled: entry.Enabled, Source: entry.Source,
	}
}

// fromKnowledgeEntryRequest 把请求体转换为应用模型。
func fromKnowledgeEntryRequest(req knowledgeEntryRequest) knowledgeadminapp.Entry {
	// enabled 是启用状态，缺省视为启用。
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	return knowledgeadminapp.Entry{
		Scope: req.Scope, ScopeID: req.ScopeID, Kind: req.Kind,
		Title: req.Title, Content: req.Content, Enabled: enabled, Source: req.Source,
	}
}
