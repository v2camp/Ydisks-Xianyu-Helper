package automation

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"xianyu-go/internal/xianyu/mtop"
)

// reviewRateFetcher 是补采专用的窄接口，只有支持评价列表的客户端才需要实现。
type reviewRateFetcher interface {
	// FetchPendingRateOrders 返回平台评价列表中的订单及其买家评价时间。
	FetchPendingRateOrders(ctx context.Context, cookiesStr string, page, pageSize int) (*mtop.PendingRateResult, error)
}

// reviewSyncPageSize 是评价列表单页拉取条数，与平台接口上限一致。
const reviewSyncPageSize = 100

// reviewSyncMaxPages 是单轮补采最多拉取的页数，超出后留给下一轮，避免无限翻页。
const reviewSyncMaxPages = 20

// reviewSyncMaxAge 是补采接受的买家评价最大账龄，更早的评价已超出求评价账龄闸范围。
const reviewSyncMaxAge = 7 * 24 * time.Hour

// syncReviewedOrders 从平台评价列表补采买家评价时间并幂等回写本地订单。
// now 由调用方传入业务时刻；返回本轮实际写入的订单数。
func (c *accountTaskCoordinator) syncReviewedOrders(ctx context.Context, cookieID string, now time.Time) (int, error) {
	if c == nil || c.repository == nil || c.client == nil || c.client() == nil || strings.TrimSpace(cookieID) == "" {
		return 0, errors.New("评价补采依赖未初始化")
	}
	// fetcher 通过窄接口获取评价列表，未实现该能力的客户端直接跳过补采。
	fetcher, ok := c.client().(reviewRateFetcher)
	if !ok {
		return 0, nil
	}
	// session 保存账号当前凭证与平台请求上下文，复用账号任务的 Token 重试与 Cookie 收口。
	session, err := c.openAccountTaskCredentialSession(ctx, cookieID)
	if err != nil {
		return 0, fmt.Errorf("打开评价补采凭证会话失败: %w", err)
	}
	// written 累计本轮真实写入条数。
	written := 0
	// seen 防止同一订单在同轮多页重复写入。
	seen := map[string]bool{}
	// page 是当前拉取的页码，超过上限后停止本轮补采。
	for page := 1; page <= reviewSyncMaxPages; page++ {
		// result 是当前页的平台评价列表。
		result, callErr := fetcher.FetchPendingRateOrders(session.requestContext, session.cookieValue, page, reviewSyncPageSize)
		if callErr != nil {
			return written, fmt.Errorf("拉取评价列表第 %d 页失败: %w", page, callErr)
		}
		if result == nil || len(result.Orders) == 0 {
			break
		}
		// order 逐条处理平台返回的订单评价事实。
		for _, order := range result.Orders {
			if seen[order.TradeID] {
				continue
			}
			seen[order.TradeID] = true
			// 没有买家评价时间的订单不写回，避免用卖家评价误判。
			if strings.TrimSpace(order.BuyerReviewedAt) == "" {
				continue
			}
			// at 是平台 YYYY-MM-DD HH:MM:SS 格式的北京时间。
			at, parseErr := time.ParseInLocation("2006-01-02 15:04:05", order.BuyerReviewedAt, reviewQuietLocation)
			if parseErr != nil {
				c.logger.Warn("跳过无法解析的买家评价时间", "order_id", order.TradeID, "value", order.BuyerReviewedAt)
				continue
			}
			// 超过账龄闸范围的评价无需回写，求评价本就不会触达。
			if now.Sub(at) > reviewSyncMaxAge {
				continue
			}
			// 已标记订单不重复写入，保证本轮计数反映真实写入量。
			if existing, getErr := c.repository.GetOrder(ctx, order.TradeID); getErr == nil && existing != nil && existing.BuyerReviewedAt != "" {
				continue
			}
			// 回写失败即中断本轮，避免在有依赖错误时继续写入。
			if markErr := c.repository.MarkOrderEventTime(ctx, order.TradeID, "buyer_reviewed_at"); markErr != nil {
				return written, fmt.Errorf("回写订单 %s 买家评价时间失败: %w", order.TradeID, markErr)
			}
			written++
		}
	}
	return written, nil
}
