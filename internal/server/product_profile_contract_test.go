package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

// TestOpenAPIProductProfileResponses 覆盖货品档案七个 operation 的真实成功响应。
// 场景串起创建 → 查询 → 更新 → 绑定 → 解绑 → 删除，形成完整资源生命周期。
func TestOpenAPIProductProfileResponses(t *testing.T) {
	// srv、_、cleanup 提供独立 HTTP 服务与资源释放责任。
	srv, _, cleanup := newTestServer(t)
	defer cleanup()
	// handler 是全量 chi Router，请求走正式版本化路由。
	handler := srv.Router()
	// sessionCookie 是管理员会话。
	sessionCookie := loginHelper(t, handler)

	// createRecorder 保存新建成功响应，需回读出主键供后续路径使用。
	createRecorder := serveOpenAPISuccess(t, handler, sessionCookie, http.MethodPost, "/api/v1/product-profiles",
		`{"code":"sku-contract","name":"契约货品","specs_json":"{\"构成\":\"全 12 集\"}","delivery_json":"{\"发货\":\"百度网盘\"}","after_sales":"7 天补发","min_price_mode":"percent","min_price_value":20,"enabled":true}`)
	if createRecorder.Code != http.StatusOK {
		t.Fatalf("创建档案 status=%d body=%s", createRecorder.Code, createRecorder.Body.String())
	}
	// created 是创建响应，用于取回主键。
	var created struct {
		// ID 是新档案主键。
		ID int64 `json:"id"`
	}
	// err 是创建响应解析失败原因。
	if err := json.Unmarshal(createRecorder.Body.Bytes(), &created); err != nil || created.ID <= 0 {
		t.Fatalf("解析创建响应失败: err=%v body=%s", err, createRecorder.Body.String())
	}
	// profilePath 是该档案的路径。
	profilePath := "/api/v1/product-profiles/" + itoaTest(created.ID)

	// listRecorder 保存列表成功响应。
	listRecorder := serveOpenAPISuccess(t, handler, sessionCookie, http.MethodGet, "/api/v1/product-profiles", "")
	if listRecorder.Code != http.StatusOK || !strings.Contains(listRecorder.Body.String(), "契约货品") {
		t.Fatalf("列表 status=%d body=%s", listRecorder.Code, listRecorder.Body.String())
	}
	// getRecorder 保存单档案查询成功响应。
	getRecorder := serveOpenAPISuccess(t, handler, sessionCookie, http.MethodGet, profilePath, "")
	if getRecorder.Code != http.StatusOK {
		t.Fatalf("查询 status=%d body=%s", getRecorder.Code, getRecorder.Body.String())
	}
	// updateRecorder 保存更新成功响应。
	updateRecorder := serveOpenAPISuccess(t, handler, sessionCookie, http.MethodPut, profilePath,
		`{"code":"sku-contract","name":"契约货品改名","specs_json":"{}","delivery_json":"{}","after_sales":"","min_price_mode":"amount","min_price_value":100,"enabled":true}`)
	if updateRecorder.Code != http.StatusOK {
		t.Fatalf("更新 status=%d body=%s", updateRecorder.Code, updateRecorder.Body.String())
	}
	// bindRecorder 保存绑定成功响应。
	bindRecorder := serveOpenAPISuccess(t, handler, sessionCookie, http.MethodPost, profilePath+"/bindings",
		`{"cookie_id":"acc1","item_id":"item-contract","enabled":true}`)
	if bindRecorder.Code != http.StatusOK {
		t.Fatalf("绑定 status=%d body=%s", bindRecorder.Code, bindRecorder.Body.String())
	}
	// unbindRecorder 保存解绑成功响应。
	unbindRecorder := serveOpenAPISuccess(t, handler, sessionCookie, http.MethodDelete,
		profilePath+"/bindings/acc1/item-contract", "")
	if unbindRecorder.Code != http.StatusOK {
		t.Fatalf("解绑 status=%d body=%s", unbindRecorder.Code, unbindRecorder.Body.String())
	}
	// deleteRecorder 保存删除成功响应。
	deleteRecorder := serveOpenAPISuccess(t, handler, sessionCookie, http.MethodDelete, profilePath, "")
	if deleteRecorder.Code != http.StatusOK {
		t.Fatalf("删除 status=%d body=%s", deleteRecorder.Code, deleteRecorder.Body.String())
	}
}

// itoaTest 把主键转成路径片段；仅在测试构造 URL 使用。
func itoaTest(value int64) string {
	// bytes 是十进制数字的字节缓冲。
	buf := make([]byte, 0, 20)
	if value == 0 {
		return "0"
	}
	// 逐位取余放入缓冲后再反转。
	for value > 0 {
		buf = append(buf, byte('0'+value%10))
		value /= 10
	}
	// 反转。
	for i, j := 0, len(buf)-1; i < j; i, j = i+1, j-1 {
		buf[i], buf[j] = buf[j], buf[i]
	}
	return string(buf)
}
