package mtop

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"xianyu-go/internal/xianyu/protocol"
)

// RateCreateAPI 用于本次流程后续判断的RateCreateAPI
const (
	RateCreateAPI       = "https://h5api.m.goofish.com/h5/mtop.taobao.idle.rate.create/4.0/"
	PendingRateListAPI  = "https://h5api.m.goofish.com/h5/mtop.taobao.idle.merchant.rate.list/1.0/"
	PolishItemAPI       = "https://h5api.m.goofish.com/h5/mtop.taobao.idle.item.polish/2.0/"
	PolishItemBackupAPI = "https://h5api.m.goofish.com/h5/mtop.idle.item.polish/1.0/"
	// DownshelfItemAPI 是闲鱼 PC 商品详情页「下架」按钮触发的官方端点，版本固定为 2.0。
	DownshelfItemAPI = "https://h5api.m.goofish.com/h5/mtop.taobao.idle.item.downshelf/2.0/"
)

// PendingRateOrder 表示评价列表中的一笔订单。
type PendingRateOrder struct {
	// TradeID 是平台订单标识。
	TradeID string `json:"trade_id"`
	// ItemID 是关联商品标识。
	ItemID string `json:"item_id"`
	// BuyerReviewedAt 是买家评价卖家的时间原文，格式 YYYY-MM-DD HH:MM:SS；空值表示尚未评价。
	BuyerReviewedAt string `json:"buyer_reviewed_at"`
}

// PendingRateResult 用于本次流程后续判断的PendingRate结果
type PendingRateResult struct {
	Orders         []PendingRateOrder
	UpdatedCookies string
}

// AccountTaskResult 用于本次流程后续判断的账号任务结果
type AccountTaskResult struct {
	Success        bool
	Message        string
	UpdatedCookies string
}

// FetchPendingRateOrders 封装FetchPendingRate订单列表业务协调。
func (c *ClientImpl) FetchPendingRateOrders(ctx context.Context, cookiesStr string, page, pageSize int) (*PendingRateResult, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 50
	}
	// data 使用空筛选：实测 sellerRateStatus=5 返回 0 条，空筛选才返回含评价记录的订单。
	data := map[string]any{"pageNumber": page, "rowsPerPage": pageSize, "queryType": "ORDER",
		"rateSearchParam": map[string]any{}}
	// decoded、updated、err 用于本次流程后续判断的decoded、updated、err
	decoded, updated, err := c.accountTaskRequest(ctx, cookiesStr, firstNonEmptyURL(c.RateListURL, PendingRateListAPI),
		"mtop.taobao.idle.merchant.rate.list", "1.0", data, "https://seller.goofish.com/")
	if err != nil {
		return nil, err
	}
	// module 用于本次流程后续判断的module
	module, _ := decoded.Data["module"].(map[string]any)
	// items 用于本次流程后续判断的商品列表
	items, _ := module["items"].([]any)
	// orders 用于本次流程后续判断的订单列表
	orders := make([]PendingRateOrder, 0, len(items))
	// seen 用于本次流程后续判断的seen
	seen := make(map[string]struct{}, len(items))
	// item 表示当前遍历过程中的商品
	for _, item := range items {
		// tradeID 递归查找：抓包显示 orderId 在 merchantCommonData 层，旧扁平结构仍兼容。
		tradeID := findStringField(item, "orderId", "tradeId", "trade_id", "orderNo", "order_no")
		if tradeID == "" {
			continue
		}
		if // ok 用于本次流程后续判断的ok
		_, ok := seen[tradeID]; ok {
			continue
		}
		seen[tradeID] = struct{}{}
		// reviewedAt 只认 seller=false 的评价，即买家评价卖家。
		orders = append(orders, PendingRateOrder{TradeID: tradeID,
			ItemID:          findStringField(item, "itemId", "item_id"),
			BuyerReviewedAt: buyerReviewTime(item)})
	}
	return &PendingRateResult{Orders: orders, UpdatedCookies: updated}, nil
}

// RateBuyer 封装Rate买家业务协调。
func (c *ClientImpl) RateBuyer(ctx context.Context, cookiesStr, tradeID, feedback string) (*AccountTaskResult, error) {
	feedback = strings.TrimSpace(feedback)
	if feedback == "" {
		feedback = "不错的买家，交易愉快"
	}
	// decoded、updated、err 用于本次流程后续判断的decoded、updated、err
	decoded, updated, err := c.accountTaskRequest(ctx, cookiesStr, firstNonEmptyURL(c.RateCreateURL, RateCreateAPI),
		"mtop.taobao.idle.rate.create", "4.0", map[string]any{
			"tradeId": tradeID, "rate": 1, "feedback": feedback, "createOrAppend": 0,
		}, "https://www.goofish.com/")
	if err != nil {
		return nil, err
	}
	return &AccountTaskResult{Success: true, Message: firstRet(decoded.Ret), UpdatedCookies: updated}, nil
}

// rateBizRejected 判断评价接口错误是否同时包含平台业务错误码 FAIL_BIZ_BAD_REQUEST 与任一给定原因文案。
// 优先读取结构化 MTopResponseError.Ret，避免依赖展示文本；同时兼容测试替身或历史调用方只返回错误文本的场景，
// 且无论哪种来源都必须同时出现错误码和原因，只有原因文案不算命中。
func rateBizRejected(err error, reasons ...string) bool {
	if err == nil {
		return false
	}
	// matches 判断单条错误文本是否同时含业务错误码和任一原因文案。
	matches := func(text string) bool {
		// normalized 是小写副本，用于兼容错误码大小写差异。
		normalized := strings.ToLower(text)
		if !strings.Contains(normalized, "fail_biz_bad_request") {
			return false
		}
		// reason 是候选的平台面向用户的业务原因。
		for _, reason := range reasons {
			if strings.Contains(normalized, reason) {
				return true
			}
		}
		return false
	}
	// responseErr 保存统一 MTOP 错误中的原始 ret。
	var responseErr *MTopResponseError
	if errors.As(err, &responseErr) {
		// ret 表示平台返回的一条错误标记，包含错误码和面向用户的业务原因。
		for _, ret := range responseErr.Ret {
			if matches(ret) {
				return true
			}
		}
	}
	return matches(err.Error())
}

// IsRateOrderExpiredErr 判断评价接口是否明确拒绝超过平台评价期限的订单；该错误属于永久业务失败，不应再次请求评价接口。
func IsRateOrderExpiredErr(err error) bool {
	return rateBizRejected(err, "超出30天的订单不允许评价", "超过30天的订单不允许评价")
}

// IsRateAlreadyRatedErr 判断评价接口是否明确返回订单已经评价过；订单的评价目标已经达成，调用方应按成功收口而不是重试。
func IsRateAlreadyRatedErr(err error) bool {
	return rateBizRejected(err, "您已经评价过了", "已经评价过")
}

// IsRateOrderNotRateableErr 判断评价接口是否明确返回当前订单不能评价（平台状态不允许）；属于永久业务失败，不应再次请求。
func IsRateOrderNotRateableErr(err error) bool {
	return rateBizRejected(err, "当前订单不能评价")
}

// PolishItem 封装Polish商品业务协调。
func (c *ClientImpl) PolishItem(ctx context.Context, cookiesStr, itemID string) (*AccountTaskResult, error) {
	// decoded、updated、err 用于本次流程后续判断的decoded、updated、err
	decoded, updated, err := c.accountTaskRequest(ctx, cookiesStr, firstNonEmptyURL(c.PolishItemURL, PolishItemAPI),
		"mtop.taobao.idle.item.polish", "2.0", map[string]any{"itemId": itemID}, "https://www.goofish.com/")
	if err == nil {
		return &AccountTaskResult{Success: true, Message: firstRet(decoded.Ret), UpdatedCookies: updated}, nil
	}
	if duplicatePolishError(err) {
		return &AccountTaskResult{Success: true, Message: "商品今天已经擦亮", UpdatedCookies: updated}, nil
	}
	if IsSessionExpiredErr(err) || IsRiskVerificationErr(err) {
		return nil, err
	}
	// primaryErr 用于本次流程后续判断的primaryErr
	primaryErr := err
	if strings.TrimSpace(updated) == "" {
		updated = cookiesStr
	}
	// decoded、backupUpdated、backupErr 用于本次流程后续判断的decoded、backupUpdated、backupErr
	decoded, backupUpdated, backupErr := c.accountTaskRequest(ctx, updated,
		firstNonEmptyURL(c.PolishItemBackupURL, PolishItemBackupAPI), "mtop.idle.item.polish", "1.0",
		map[string]any{"itemId": itemID}, "https://www.goofish.com/")
	if backupErr == nil {
		return &AccountTaskResult{Success: true, Message: firstRet(decoded.Ret), UpdatedCookies: backupUpdated}, nil
	}
	if duplicatePolishError(backupErr) {
		return &AccountTaskResult{Success: true, Message: "商品今天已经擦亮", UpdatedCookies: backupUpdated}, nil
	}
	return nil, fmt.Errorf("擦亮主接口失败: %v；备用接口失败: %w", primaryErr, backupErr)
}

// DownshelfItem 把指定商品从闲鱼平台下架，商品已处于下架状态时按幂等成功处理。
// ctx 控制请求生命周期；cookiesStr 是账号明文凭证（仅进入平台请求与签名）；
// itemID 是平台商品 ID；成功后商品不再对外可见，只能由人工在平台侧重新上架。
func (c *ClientImpl) DownshelfItem(ctx context.Context, cookiesStr, itemID string) (*AccountTaskResult, error) {
	// decoded、updated、err 保存平台响应、轮换后的 Cookie 与调用错误。
	decoded, updated, err := c.accountTaskRequest(ctx, cookiesStr,
		firstNonEmptyURL(c.DownshelfItemURL, DownshelfItemAPI),
		"mtop.taobao.idle.item.downshelf", "2.0", map[string]any{"itemId": itemID}, "https://www.goofish.com/")
	if err == nil {
		return &AccountTaskResult{Success: true, Message: firstRet(decoded.Ret), UpdatedCookies: updated}, nil
	}
	// 每天定时下架会对同一批商品重复调用，已下架商品必须按成功收敛，否则每日任务永远记为失败。
	if alreadyDelistedError(err) {
		return &AccountTaskResult{Success: true, Message: "商品已处于下架状态", UpdatedCookies: updated}, nil
	}
	if IsSessionExpiredErr(err) || IsRiskVerificationErr(err) {
		return nil, err
	}
	return nil, err
}

// alreadyDelistedError 判断平台错误是否表示商品已下架或已不可售，用于把重复下架收敛为幂等成功。
func alreadyDelistedError(err error) bool {
	if err == nil {
		return false
	}
	// msg 保存错误文本，平台原因通常直接出现在 ret 的业务描述中。
	msg := err.Error()
	return strings.Contains(msg, "已下架") || strings.Contains(msg, "已经下架") ||
		strings.Contains(msg, "ITEM_ALREADY_OFF") || strings.Contains(msg, "ALREADY_OFFLINE")
}

// duplicatePolishError 封装duplicatePolish错误业务协调。
func duplicatePolishError(err error) bool {
	if err == nil {
		return false
	}
	// msg 用于本次流程后续判断的msg
	msg := err.Error()
	return strings.Contains(msg, "IDLEITEM_POLISH_AGAIN") || strings.Contains(msg, "已经擦亮") ||
		strings.Contains(msg, "POLISH_DUPLICATE") || strings.Contains(msg, "一天只能擦亮一次")
}

// accountTaskResponse 用于本次流程后续判断的账号任务响应
type accountTaskResponse struct {
	Ret  []string       `json:"ret"`
	Data map[string]any `json:"data"`
}

// accountTaskRequest 封装账号任务请求业务协调。
func (c *ClientImpl) accountTaskRequest(ctx context.Context, cookiesStr, endpoint, api, version string, data map[string]any, referer string) (*accountTaskResponse, string, error) {
	// current 用于本次流程后续判断的current
	current := cookiesStr
	if // session 用于本次流程后续判断的会话
	session := cookieSessionFromContext(ctx); session != nil {
		current, _, _ = session.State()
	}
	// lastFailure 保存最后一次可诊断的 MTOP 失败，供 Token 重试耗尽时返回完整原因。
	var lastFailure error
	// tokenRefreshed 标记本次业务请求是否已经完成签名 Cookie 轮换，供成功重试日志区分首次请求。
	tokenRefreshed := false
	for // attempt 用于本次流程后续判断的尝试次数
	attempt := 0; attempt < 3; attempt++ {
		// previousCookies 记录本次请求前的 Cookie，用于判断响应是否已完成 Token 轮换。
		previousCookies := current
		// decoded、updated、err 用于本次流程后续判断的decoded、updated、err
		decoded, updated, err := c.accountTaskRequestOnce(ctx, current, endpoint, api, version, data, referer)
		// failure 保存本次响应的统一失败分类；成功响应仍沿用原有直接返回路径。
		failure := err
		if err == nil {
			if hasMTopSuccess(decoded.Ret) {
				if tokenRefreshed {
					c.logInfo("MTOP Token 刷新后业务接口重试成功", "api", api, "attempt", attempt+1)
				}
				return decoded, updated, nil
			}
			failure = c.mtopResponseFailure(api, http.StatusOK, decoded.Ret, "")
		}
		lastFailure = failure
		// 缺少签名令牌与令牌过期同属「刷新令牌即可继续」的前置条件，必须都进入下面的刷新分支。
		// 若把缺令牌当作终态失败直接返回，依赖数据库凭证的定时任务会在令牌被其他流程覆盖后
		// 持续失败，只能等某个无关的 MTOP 请求恰好把令牌写回才能恢复。
		if !IsMTopTokenExpiredErr(failure) && !IsMissingSignTokenErr(failure) {
			return nil, updated, failure
		}
		if updated != "" {
			current = updated
		}
		if mtopTokenCookieChanged(previousCookies, current) {
			tokenRefreshed = true
			c.logInfo("MTOP Token 刷新成功", "api", api, "source", "业务接口响应 Cookie")
		} else {
			// refreshed、refreshErr 用于本次流程后续判断的refreshed、refreshErr
			refreshed, refreshErr := c.RefreshTokenContext(ctx, current)
			if refreshErr != nil {
				return nil, current, fmt.Errorf("刷新 mtop token: %w", refreshErr)
			}
			if refreshed == nil || !mtopTokenCookieChanged(current, refreshed.UpdatedCookies) {
				// tokenRefreshErr 保留原始 Token 过期分类，让上层进入账号级恢复而不是重复发送同一旧签名。
				tokenRefreshErr := fmt.Errorf("%s token 刷新成功但签名 Cookie 未轮换", api)
				return nil, current, errors.Join(failure, tokenRefreshErr)
			}
			current = refreshed.UpdatedCookies
			tokenRefreshed = true
			c.logInfo("MTOP Token 刷新成功", "api", api, "source", "Token 接口")
		}
		if // err 用于本次流程后续判断的err
		err := sleepCtx(ctx, MTopRetryGap); err != nil {
			return nil, current, err
		}
	}
	return nil, current, fmt.Errorf("%s token 重试失败: %w", api, lastFailure)
}

// accountTaskRequestOnce 封装账号任务请求Once业务协调。
func (c *ClientImpl) accountTaskRequestOnce(ctx context.Context, cookiesStr, endpoint, api, version string, data map[string]any, referer string) (*accountTaskResponse, string, error) {
	// signingCookies、requestCookies 用于本次流程后续判断的signingCookies、requestCookies
	signingCookies, requestCookies := mtopRequestCookies(ctx, cookiesStr, referer, endpoint)
	// token 用于本次流程后续判断的令牌
	token := protocol.SignToken(signingCookies)
	if token == "" {
		return nil, cookiesStr, fmt.Errorf("%w，无法调用 %s", ErrMissingSignToken, api)
	}
	// rawData、err 用于本次流程后续判断的原始Data、err
	rawData, err := json.Marshal(data)
	if err != nil {
		return nil, cookiesStr, err
	}
	// dataVal 用于本次流程后续判断的数据Val
	dataVal := string(rawData)
	// t 用于本次流程后续判断的t
	t := strconv.FormatInt(time.Now().UnixMilli(), 10)
	// sign 用于本次流程后续判断的sign
	sign := protocol.GenerateSign(t, token, dataVal)
	// query 用于本次流程后续判断的查询
	query := url.Values{}
	query.Set("jsv", "2.7.2")
	query.Set("appKey", protocol.SignAppKey)
	query.Set("t", t)
	query.Set("sign", sign)
	query.Set("v", version)
	// responseType 用于本次流程后续判断的响应类型
	responseType := "originaljson"
	if api == "mtop.taobao.idle.merchant.rate.list" {
		responseType = "json"
		query.Set("valueType", "string")
	}
	query.Set("type", responseType)
	query.Set("accountSite", "xianyu")
	query.Set("dataType", "json")
	query.Set("timeout", "20000")
	query.Set("api", api)
	query.Set("sessionOption", "AutoLoginOnly")
	if api == "mtop.taobao.idlemessage.pc.user.query" {
		query.Set("spm_cnt", "a21ybx.im.0.0")
		query.Set("spm_pre", "a21ybx.home.sidebar.2.4c053da6MpVe1m")
		query.Set("log_id", "4c053da6MpVe1m")
	}
	if api == "mtop.taobao.idle.item.polish" || api == "mtop.idle.item.polish" ||
		api == "mtop.taobao.idle.item.downshelf" {
		query.Set("spm_cnt", "a21ybx.item.0.0")
		query.Set("spm_pre", "a21ybx.personal.feeds.1.42f86ac21eZ9zd")
		query.Set("log_id", "42f86ac21eZ9zd")
	}
	// req、err 用于本次流程后续判断的req、err
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint+"?"+query.Encode(),
		strings.NewReader("data="+url.QueryEscape(dataVal)))
	if err != nil {
		return nil, cookiesStr, err
	}
	setCommonHeaders(req, requestCookies)
	req.Header.Set("Referer", referer)
	if // parsedReferer、parseErr 用于本次流程后续判断的解析结果Referer、parseErr
	parsedReferer, parseErr := url.Parse(referer); parseErr == nil && parsedReferer.Scheme != "" && parsedReferer.Host != "" {
		req.Header.Set("Origin", parsedReferer.Scheme+"://"+parsedReferer.Host)
	}
	// resp、err 用于本次流程后续判断的resp、err
	resp, err := c.httpClientWithTimeout(25 * time.Second).Do(req)
	if err != nil {
		return nil, cookiesStr, err
	}
	defer resp.Body.Close()
	// updated 用于本次流程后续判断的updated
	updated := absorbMTopResponseCookies(ctx, cookiesStr, resp)
	// raw、err 用于本次流程后续判断的raw、err
	raw, err := readMTopBody(resp)
	if err != nil {
		return nil, updated, c.mtopResponseFailureWithCause(api, resp.StatusCode, nil, "读取响应失败", err)
	}
	// decoded 用于本次流程后续判断的decoded
	var decoded accountTaskResponse
	if // err 用于本次流程后续判断的err
	err := json.Unmarshal(raw, &decoded); err != nil {
		return nil, updated, c.mtopResponseFailureWithCause(api, resp.StatusCode, nil, "JSON 解析失败", err)
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return nil, updated, c.mtopResponseFailure(api, resp.StatusCode, decoded.Ret, "HTTP 状态异常")
	}
	return &decoded, updated, nil
}

// firstRet 封装firstRet业务协调。
func firstRet(ret []string) string {
	if len(ret) == 0 {
		return "未知响应"
	}
	return ret[0]
}

// firstNonEmptyURL 封装firstNonEmptyURL业务协调。
func firstNonEmptyURL(configured, fallback string) string {
	if strings.TrimSpace(configured) != "" {
		return configured
	}
	return fallback
}

// findStringField 封装findString字段业务协调。
func findStringField(value any, keys ...string) string {
	// wanted 用于本次流程后续判断的wanted
	wanted := make(map[string]struct{}, len(keys))
	// key 表示当前遍历过程中的key
	for _, key := range keys {
		wanted[key] = struct{}{}
	}
	// walk 用于本次流程后续判断的walk
	var walk func(any) string
	walk = func(v any) string {
		switch // x 用于本次流程后续判断的x
		x := v.(type) {
		case map[string]any:
			// key、child 表示当前遍历过程中的key、child
			for key, child := range x {
				if // ok 用于本次流程后续判断的ok
				_, ok := wanted[key]; ok {
					if // text 用于本次流程后续判断的文本
					text := mtopString(child); text != "" {
						return text
					}
				}
			}
			// child 表示当前遍历过程中的child
			for _, child := range x {
				if // text 用于本次流程后续判断的文本
				text := walk(child); text != "" {
					return text
				}
			}
		case []any:
			// child 表示当前遍历过程中的child
			for _, child := range x {
				if // text 用于本次流程后续判断的文本
				text := walk(child); text != "" {
					return text
				}
			}
		}
		return ""
	}
	return walk(value)
}

// buyerReviewTime 从评价列表条目中提取买家评价卖家的时间原文。
// 平台用 seller=true 表示卖家评价买家，只有 seller=false 才是本函数需要的买家评价。
func buyerReviewTime(item any) string {
	// root 是当前评价列表条目的顶层映射。
	root, ok := item.(map[string]any)
	if !ok {
		return ""
	}
	// rates 是所有评价记录；顶层与 merchantCommonData 下均可能出现。
	rates, _ := root["rateItemVOList"].([]any)
	if len(rates) == 0 {
		// common 保存嵌套订单事实，兼容评价记录挂在该层的情况。
		common, _ := root["merchantCommonData"].(map[string]any)
		rates, _ = common["rateItemVOList"].([]any)
	}
	// rate 逐条检查评价方向；只取买家评价，遇多个买家评价取首条。
	for _, raw := range rates {
		// rate 单条评价记录。
		rate, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		// isSeller 为 true 表示卖家评价买家，跳过。
		if strings.EqualFold(mtopString(rate["seller"]), "true") {
			continue
		}
		// at 是该条评价的时间原文。
		at := mtopString(rate["gmtCreate"])
		if at != "" {
			return at
		}
	}
	return ""
}
