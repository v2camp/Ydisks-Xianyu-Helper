// ops_action_handlers.go 提供运营待确认动作的确认、取消与列表接口。
package server

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	opschatapp "xianyu-go/internal/application/opschat"
	"xianyu-go/internal/auth"
)

// opsPendingActionDTO 是待确认动作响应 DTO。
type opsPendingActionDTO struct {
	// ID 是动作主键。
	ID int64 `json:"id"`
	// ThreadID 是所属线程。
	ThreadID int64 `json:"thread_id"`
	// ToolName 是工具名。
	ToolName string `json:"tool_name"`
	// Summary 是参数摘要。
	Summary string `json:"summary"`
	// Risk 是危险等级。
	Risk string `json:"risk"`
	// Status 是动作状态。
	Status string `json:"status"`
	// ResultSummary 是结果摘要。
	ResultSummary string `json:"result_summary"`
	// CreatedAt 是创建时间（Unix 毫秒）。
	CreatedAt int64 `json:"created_at"`
	// ExpiresAt 是过期时间（Unix 毫秒）。
	ExpiresAt int64 `json:"expires_at"`
	// ResolvedAt 是处理时间（Unix 毫秒）。
	ResolvedAt int64 `json:"resolved_at"`
}

// opsPendingActionResponse 是单个动作响应。
type opsPendingActionResponse struct {
	// Action 是动作详情。
	Action opsPendingActionDTO `json:"action"`
}

// opsPendingActionListResponse 是动作列表响应。
type opsPendingActionListResponse struct {
	// Actions 是动作列表。
	Actions []opsPendingActionDTO `json:"actions"`
}

// confirmOpsPendingAction 确认并执行一个动作。
func (s *Server) confirmOpsPendingAction(w http.ResponseWriter, r *http.Request) {
	// sess 是当前管理员会话。
	sess := auth.SessionFromContext(r.Context())
	// actionID 是路径中的动作主键。
	actionID, parseErr := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if parseErr != nil || actionID <= 0 {
		writeErr(w, http.StatusBadRequest, "待确认动作标识无效")
		return
	}
	// action、err 是确认结果与错误。
	action, err := s.opsThreadApplication().ConfirmPendingAction(r.Context(), sess.UserID, actionID)
	if err != nil {
		writeOpsThreadError(w, err, "确认动作失败")
		return
	}
	writeJSON(w, http.StatusOK, opsPendingActionResponse{Action: newOpsPendingActionDTO(action)})
}

// cancelOpsPendingAction 取消一个动作。
func (s *Server) cancelOpsPendingAction(w http.ResponseWriter, r *http.Request) {
	// sess 是当前管理员会话。
	sess := auth.SessionFromContext(r.Context())
	// actionID 是路径中的动作主键。
	actionID, parseErr := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if parseErr != nil || actionID <= 0 {
		writeErr(w, http.StatusBadRequest, "待确认动作标识无效")
		return
	}
	// action、err 是取消结果与错误。
	action, err := s.opsThreadApplication().CancelPendingAction(r.Context(), sess.UserID, actionID)
	if err != nil {
		writeOpsThreadError(w, err, "取消动作失败")
		return
	}
	writeJSON(w, http.StatusOK, opsPendingActionResponse{Action: newOpsPendingActionDTO(action)})
}

// opsPendingActions 返回指定线程的动作列表。
func (s *Server) opsPendingActions(w http.ResponseWriter, r *http.Request) {
	// sess 是当前管理员会话。
	sess := auth.SessionFromContext(r.Context())
	// threadID 是路径中的线程主键。
	threadID, parseErr := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if parseErr != nil || threadID <= 0 {
		writeErr(w, http.StatusBadRequest, "运营线程标识无效")
		return
	}
	// limit 是本次请求的条数上限。
	limit := parsePositiveInt(r.URL.Query().Get("limit"), 50)
	// actions、err 是动作列表与错误。
	actions, err := s.opsThreadApplication().PendingActions(r.Context(), sess.UserID, threadID, limit)
	if err != nil {
		writeOpsThreadError(w, err, "读取待确认动作失败")
		return
	}
	// response 是动作列表响应。
	response := opsPendingActionListResponse{Actions: make([]opsPendingActionDTO, 0, len(actions))}
	// action 是当前待转换的动作。
	for _, action := range actions {
		response.Actions = append(response.Actions, newOpsPendingActionDTO(action))
	}
	writeJSON(w, http.StatusOK, response)
}

// newOpsPendingActionDTO 把应用动作转换为 DTO。
func newOpsPendingActionDTO(action opschatapp.PendingAction) opsPendingActionDTO {
	return opsPendingActionDTO{
		ID: action.ID, ThreadID: action.ThreadID, ToolName: action.ToolName, Summary: action.Summary,
		Risk: string(action.Risk), Status: action.Status, ResultSummary: action.ResultSummary,
		CreatedAt: action.CreatedAt, ExpiresAt: action.ExpiresAt, ResolvedAt: action.ResolvedAt,
	}
}
