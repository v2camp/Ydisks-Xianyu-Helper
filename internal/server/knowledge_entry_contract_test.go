package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

// TestOpenAPIKnowledgeEntryResponses 覆盖知识条目五个 operation 的真实成功响应。
// 场景串起创建 → 列表 → 更新 → 重建 → 删除。
func TestOpenAPIKnowledgeEntryResponses(t *testing.T) {
	// srv、_、cleanup 提供独立 HTTP 服务与资源释放责任。
	srv, _, cleanup := newTestServer(t)
	defer cleanup()
	// handler 是全量 chi Router。
	handler := srv.Router()
	// sessionCookie 是管理员会话。
	sessionCookie := loginHelper(t, handler)

	// createRecorder 保存新建成功响应。
	createRecorder := serveOpenAPISuccess(t, handler, sessionCookie, http.MethodPost, "/api/v1/knowledge-entries",
		`{"scope":"global","kind":"policy","title":"发货时效","content":"48 小时内发出","enabled":true,"source":"human"}`)
	if createRecorder.Code != http.StatusOK {
		t.Fatalf("创建条目 status=%d body=%s", createRecorder.Code, createRecorder.Body.String())
	}
	// created 是创建响应。
	var created struct {
		// ID 是新条目主键。
		ID int64 `json:"id"`
	}
	// err 是创建响应解析失败原因。
	if err := json.Unmarshal(createRecorder.Body.Bytes(), &created); err != nil || created.ID <= 0 {
		t.Fatalf("解析创建响应失败: err=%v body=%s", err, createRecorder.Body.String())
	}
	// entryPath 是该条目的路径。
	entryPath := "/api/v1/knowledge-entries/" + itoaTest(created.ID)

	// listRecorder 保存列表成功响应。
	listRecorder := serveOpenAPISuccess(t, handler, sessionCookie, http.MethodGet, "/api/v1/knowledge-entries", "")
	if listRecorder.Code != http.StatusOK || !strings.Contains(listRecorder.Body.String(), "48 小时内发出") {
		t.Fatalf("列表 status=%d body=%s", listRecorder.Code, listRecorder.Body.String())
	}
	// updateRecorder 保存更新成功响应。
	updateRecorder := serveOpenAPISuccess(t, handler, sessionCookie, http.MethodPut, entryPath,
		`{"scope":"global","kind":"policy","title":"发货时效","content":"24 小时内发出","enabled":true,"source":"human"}`)
	if updateRecorder.Code != http.StatusOK {
		t.Fatalf("更新 status=%d body=%s", updateRecorder.Code, updateRecorder.Body.String())
	}
	// rebuildRecorder 保存重建成功响应。
	rebuildRecorder := serveOpenAPISuccess(t, handler, sessionCookie, http.MethodPost, "/api/v1/knowledge-entries/rebuild", "")
	if rebuildRecorder.Code != http.StatusOK {
		t.Fatalf("重建 status=%d body=%s", rebuildRecorder.Code, rebuildRecorder.Body.String())
	}
	// deleteRecorder 保存删除成功响应。
	deleteRecorder := serveOpenAPISuccess(t, handler, sessionCookie, http.MethodDelete, entryPath, "")
	if deleteRecorder.Code != http.StatusOK {
		t.Fatalf("删除 status=%d body=%s", deleteRecorder.Code, deleteRecorder.Body.String())
	}
}
