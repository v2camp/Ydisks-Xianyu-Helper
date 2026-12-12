package automation

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"xianyu-go/internal/db"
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

// reviewGiftRetryDelay 是评价赠品派发失败后转入延期队列的重试间隔。
// 重试次数由延期队列的 ClaimVersion 上限约束，超限时由既有死信流程发人工处理通知。
const reviewGiftRetryDelay = 5 * time.Minute

// dispatchReviewGiftTasks 为补采回写的订单逐条派发评价赠品任务。
//
// accountID 是该批订单的归属账号；orderIDs 是本轮已回写买家评价的订单号。
// 调用方必须在处理补采错误之前调用本方法：订单的 buyer_reviewed_at 已落库，
// 下轮补采不会再返回它们，跳过派发就没有任何重试入口。
// 单条派发失败时写入延期队列，由调度器按 reviewGiftRetryDelay 重放；
// 写入延期失败只能记 Error，此时订单已标记且无法回滚，需人工介入。
func (s *Scheduler) dispatchReviewGiftTasks(ctx context.Context, accountID string, orderIDs []string) {
	if s == nil || s.center == nil || len(orderIDs) == 0 {
		return
	}
	// orderID 是当前待派发的订单号。
	for _, orderID := range orderIDs {
		// task 复用统一任务入口，由运行防重键保证与实时评价事件不重复发送。
		task := Task{Source: "review-sync", AccountID: accountID, TriggerType: TriggerBuyerReviewed, OrderID: orderID}
		// taskErr 保存单笔赠品任务的派发错误。
		if taskErr := s.center.HandleTask(ctx, task); taskErr != nil {
			s.center.logger.Warn("补采评价赠品任务失败，转入延期重试", "account", accountID, "order_id", orderID, "err", taskErr)
			// deferErr 保存延期写入失败原因。
			if deferErr := s.center.deferTaskWithError(ctx, task, time.Now().Add(reviewGiftRetryDelay).Unix(), taskErr.Error()); deferErr != nil {
				s.center.logger.Error("补采评价赠品任务无法写入延期队列", "account", accountID, "order_id", orderID, "err", deferErr)
			}
		}
	}
}

// syncReviewedOrders 从平台评价列表补采买家评价时间并幂等回写本地订单。
// now 由调用方传入业务时刻；返回本轮真实写入的订单号，供调用方触发评价赠品。
func (c *accountTaskCoordinator) syncReviewedOrders(ctx context.Context, cookieID string, now time.Time) ([]string, error) {
	if c == nil || c.repository == nil || c.client == nil || c.client() == nil || strings.TrimSpace(cookieID) == "" {
		return nil, errors.New("评价补采依赖未初始化")
	}
	// fetcher 通过窄接口获取评价列表，未实现该能力的客户端直接跳过补采。
	fetcher, ok := c.client().(reviewRateFetcher)
	if !ok {
		return nil, nil
	}
	// cookieValue 使用扁平凭证直接调用：评价列表与自动评价共用签名链路，无需单独构造快照会话。
	cookieValue, err := c.repository.GetValue(ctx, cookieID)
	if err != nil {
		return nil, fmt.Errorf("读取评价补采凭证失败: %w", err)
	}
	// written 累计本轮真实写入的订单号。
	written := []string{}
	// seen 防止同一订单在同轮多页重复写入。
	seen := map[string]bool{}
	// page 是当前拉取的页码，超过上限后停止本轮补采。
	for page := 1; page <= reviewSyncMaxPages; page++ {
		// result 是当前页的平台评价列表。
		result, callErr := fetcher.FetchPendingRateOrders(ctx, cookieValue, page, reviewSyncPageSize)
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
			// 已标记订单不重复写入；本地订单未同步时跳过，赠品任务缺少会话归属无法发送。
			existing, getErr := c.repository.GetOrder(ctx, order.TradeID)
			if getErr != nil && !errors.Is(getErr, db.ErrNotFound) {
				return written, fmt.Errorf("读取补采订单 %s 失败: %w", order.TradeID, getErr)
			}
			if existing == nil || existing.BuyerReviewedAt != "" {
				continue
			}
			// 回写失败即中断本轮，避免在有依赖错误时继续写入。
			if markErr := c.repository.MarkOrderEventTime(ctx, order.TradeID, "buyer_reviewed_at"); markErr != nil {
				return written, fmt.Errorf("回写订单 %s 买家评价时间失败: %w", order.TradeID, markErr)
			}
			written = append(written, order.TradeID)
		}
	}
	return written, nil
}
