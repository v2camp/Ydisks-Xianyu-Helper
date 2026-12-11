package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	productprofileapp "xianyu-go/internal/application/productprofile"
	"xianyu-go/internal/auth"
)

// productProfileDTO 是货品档案的 HTTP 响应视图，避免直接序列化应用模型。
type productProfileDTO struct {
	// ID 是档案主键。
	ID int64 `json:"id"`
	// Code 是稳定货品编码。
	Code string `json:"code"`
	// Name 是货品名称。
	Name string `json:"name"`
	// CardID 是关联卡券主键；未关联时为 nil。
	CardID *int64 `json:"card_id"`
	// SpecsJSON 是构成与属性的 JSON 文本。
	SpecsJSON string `json:"specs_json"`
	// DeliveryJSON 是发货与售后的 JSON 文本。
	DeliveryJSON string `json:"delivery_json"`
	// AfterSales 是售后口径自由文本。
	AfterSales string `json:"after_sales"`
	// MinPriceMode 是底价策略模式。
	MinPriceMode string `json:"min_price_mode"`
	// MinPriceValue 是策略取值。
	MinPriceValue int `json:"min_price_value"`
	// Enabled 表示档案是否参与注入。
	Enabled bool `json:"enabled"`
}

// productProfileListResponse 是档案列表响应。
type productProfileListResponse struct {
	// Success 是固定成功标记。
	Success bool `json:"success"`
	// Total 是档案总数。
	Total int `json:"total"`
	// Items 是档案列表。
	Items []productProfileDTO `json:"items"`
}

// productProfileMutationResponse 是创建/更新/删除的确认响应。
type productProfileMutationResponse struct {
	// Success 是固定成功标记。
	Success bool `json:"success"`
	// ID 是受影响档案主键；删除成功时可能为 0。
	ID int64 `json:"id"`
}

// productProfileRequest 是创建与更新的请求体。
type productProfileRequest struct {
	// Code 是稳定货品编码。
	Code string `json:"code"`
	// Name 是货品名称。
	Name string `json:"name"`
	// CardID 是关联卡券主键；缺省表示不关联。
	CardID *int64 `json:"card_id"`
	// SpecsJSON 是构成与属性 JSON。
	SpecsJSON string `json:"specs_json"`
	// DeliveryJSON 是发货与售后 JSON。
	DeliveryJSON string `json:"delivery_json"`
	// AfterSales 是售后口径文本。
	AfterSales string `json:"after_sales"`
	// MinPriceMode 是底价策略模式。
	MinPriceMode string `json:"min_price_mode"`
	// MinPriceValue 是策略取值。
	MinPriceValue int `json:"min_price_value"`
	// Enabled 表示是否启用。
	Enabled *bool `json:"enabled"`
}

// productProfileBindingRequest 是绑定请求体。
type productProfileBindingRequest struct {
	// CookieID 是账号标识。
	CookieID string `json:"cookie_id"`
	// ItemID 是货架商品标识。
	ItemID string `json:"item_id"`
	// Enabled 表示绑定是否生效；缺省为 true。
	Enabled *bool `json:"enabled"`
}

// listProductProfiles 查询当前用户的货品档案列表。
func (s *Server) listProductProfiles(w http.ResponseWriter, r *http.Request) {
	// sess 是当前登录会话，提供归属用户。
	sess := auth.SessionFromContext(r.Context())
	// rows、err 是档案列表与失败原因。
	rows, err := s.productProfilesApplication().List(r.Context(), sess.UserID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询货品档案失败")
		return
	}
	// items 是转换后的 HTTP 视图。
	items := make([]productProfileDTO, 0, len(rows))
	// row 是当前遍历到的应用模型。
	for _, row := range rows {
		items = append(items, toProductProfileDTO(row))
	}
	writeJSON(w, http.StatusOK, productProfileListResponse{Success: true, Total: len(items), Items: items})
}

// getProductProfile 查询单个货品档案。
func (s *Server) getProductProfile(w http.ResponseWriter, r *http.Request) {
	// sess 是当前登录会话。
	sess := auth.SessionFromContext(r.Context())
	// profileID、ok 是路径参数与解析结果。
	profileID, ok := parseProductProfileID(w, r)
	if !ok {
		return
	}
	// profile、err 是档案与失败原因。
	profile, err := s.productProfilesApplication().Get(r.Context(), sess.UserID, profileID)
	if err != nil {
		writeProductProfileError(w, err, "查询货品档案失败")
		return
	}
	writeJSON(w, http.StatusOK, toProductProfileDTO(profile))
}

// createProductProfile 新建货品档案。
func (s *Server) createProductProfile(w http.ResponseWriter, r *http.Request) {
	// sess 是当前登录会话。
	sess := auth.SessionFromContext(r.Context())
	// req 是请求体。
	var req productProfileRequest
	if !decodeProductProfileRequest(w, r, &req) {
		return
	}
	// id、err 是新档案主键与失败原因。
	id, err := s.productProfilesApplication().Create(r.Context(), sess.UserID, fromProductProfileRequest(req))
	if err != nil {
		writeProductProfileError(w, err, "创建货品档案失败")
		return
	}
	writeJSON(w, http.StatusOK, productProfileMutationResponse{Success: true, ID: id})
}

// updateProductProfile 覆盖更新货品档案。
func (s *Server) updateProductProfile(w http.ResponseWriter, r *http.Request) {
	// sess 是当前登录会话。
	sess := auth.SessionFromContext(r.Context())
	// profileID、ok 是路径参数与解析结果。
	profileID, ok := parseProductProfileID(w, r)
	if !ok {
		return
	}
	// req 是请求体。
	var req productProfileRequest
	if !decodeProductProfileRequest(w, r, &req) {
		return
	}
	// err 是更新失败原因。
	if err := s.productProfilesApplication().Update(r.Context(), sess.UserID, profileID, fromProductProfileRequest(req)); err != nil {
		writeProductProfileError(w, err, "更新货品档案失败")
		return
	}
	writeJSON(w, http.StatusOK, productProfileMutationResponse{Success: true, ID: profileID})
}

// deleteProductProfile 删除货品档案。
func (s *Server) deleteProductProfile(w http.ResponseWriter, r *http.Request) {
	// sess 是当前登录会话。
	sess := auth.SessionFromContext(r.Context())
	// profileID、ok 是路径参数与解析结果。
	profileID, ok := parseProductProfileID(w, r)
	if !ok {
		return
	}
	// err 是删除失败原因。
	if err := s.productProfilesApplication().Delete(r.Context(), sess.UserID, profileID); err != nil {
		writeProductProfileError(w, err, "删除货品档案失败")
		return
	}
	writeJSON(w, http.StatusOK, productProfileMutationResponse{Success: true, ID: profileID})
}

// bindProductProfile 把货架商品绑定到档案。
func (s *Server) bindProductProfile(w http.ResponseWriter, r *http.Request) {
	// sess 是当前登录会话。
	sess := auth.SessionFromContext(r.Context())
	// profileID、ok 是路径参数与解析结果。
	profileID, ok := parseProductProfileID(w, r)
	if !ok {
		return
	}
	// req 是绑定请求体。
	var req productProfileBindingRequest
	if !decodeProductProfileRequest(w, r, &req) {
		return
	}
	// enabled 是绑定启用状态，缺省视为启用。
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	// err 是绑定失败原因。
	if err := s.productProfilesApplication().Bind(r.Context(), sess.UserID, profileID, productprofileapp.Binding{
		CookieID: req.CookieID, ItemID: req.ItemID, Enabled: enabled,
	}); err != nil {
		writeProductProfileError(w, err, "绑定商品失败")
		return
	}
	writeJSON(w, http.StatusOK, productProfileMutationResponse{Success: true, ID: profileID})
}

// unbindProductProfile 解绑货架商品。
func (s *Server) unbindProductProfile(w http.ResponseWriter, r *http.Request) {
	// sess 是当前登录会话。
	sess := auth.SessionFromContext(r.Context())
	// profileID、ok 是路径参数与解析结果。
	profileID, ok := parseProductProfileID(w, r)
	if !ok {
		return
	}
	// cookieID、itemID 是解绑的账号与商品标识。
	cookieID := chi.URLParam(r, "cookie_id")
	// itemID 是解绑的商品标识。
	itemID := chi.URLParam(r, "item_id")
	// err 是解绑失败原因。
	if err := s.productProfilesApplication().Unbind(r.Context(), sess.UserID, profileID, cookieID, itemID); err != nil {
		writeProductProfileError(w, err, "解绑商品失败")
		return
	}
	writeJSON(w, http.StatusOK, productProfileMutationResponse{Success: true, ID: profileID})
}

// parseProductProfileID 解析路径里的档案主键；非法时写入 400 并返回 false。
func parseProductProfileID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	// raw 是路径参数原文。
	raw := chi.URLParam(r, "profile_id")
	// id、err 是解析结果与失败原因。
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		writeErr(w, http.StatusBadRequest, "货品档案标识无效")
		return 0, false
	}
	return id, true
}

// decodeProductProfileRequest 解码请求体；失败时写入 400 并返回 false。
func decodeProductProfileRequest(w http.ResponseWriter, r *http.Request, target any) bool {
	// decoder 是请求体解码器。
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	// err 是请求体解码失败原因。
	if err := decoder.Decode(target); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体格式无效")
		return false
	}
	return true
}

// writeProductProfileError 把应用层错误映射为统一错误信封。
func writeProductProfileError(w http.ResponseWriter, err error, fallback string) {
	switch {
	case errors.Is(err, productprofileapp.ErrInvalidInput):
		writeErr(w, http.StatusBadRequest, "货品档案参数无效")
	case errors.Is(err, productprofileapp.ErrNotFound):
		writeErr(w, http.StatusNotFound, "货品档案不存在")
	default:
		writeErr(w, http.StatusInternalServerError, fallback)
	}
}

// toProductProfileDTO 把应用模型转换为 HTTP 视图。
func toProductProfileDTO(profile productprofileapp.Profile) productProfileDTO {
	// cardID 是可选关联卡券主键。
	var cardID *int64
	if profile.CardID > 0 {
		// value 是关联卡券主键的副本，供取地址。
		value := profile.CardID
		cardID = &value
	}
	return productProfileDTO{
		ID: profile.ID, Code: profile.Code, Name: profile.Name, CardID: cardID,
		SpecsJSON: profile.SpecsJSON, DeliveryJSON: profile.DeliveryJSON, AfterSales: profile.AfterSales,
		MinPriceMode: profile.MinPriceMode, MinPriceValue: profile.MinPriceValue, Enabled: profile.Enabled,
	}
}

// fromProductProfileRequest 把请求体转换为应用模型。
func fromProductProfileRequest(req productProfileRequest) productprofileapp.Profile {
	// cardID 是可选关联卡券主键。
	var cardID int64
	if req.CardID != nil {
		cardID = *req.CardID
	}
	// enabled 是启用状态，缺省视为启用。
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	return productprofileapp.Profile{
		Code: req.Code, Name: req.Name, CardID: cardID,
		SpecsJSON: req.SpecsJSON, DeliveryJSON: req.DeliveryJSON, AfterSales: req.AfterSales,
		MinPriceMode: req.MinPriceMode, MinPriceValue: req.MinPriceValue, Enabled: enabled,
	}
}
