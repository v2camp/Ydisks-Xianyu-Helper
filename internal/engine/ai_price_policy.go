// ai_price_policy.go 集中底价计算与价格安全规则文案。
// 抽成独立文件的原因：ai.go 已达文件行数门禁上限，且底价算法需要与提示词文案、生成后守卫共用同一口径。
package engine

import (
	"context"
	"fmt"
	"math"
)

// formatProductPriceRule 按货品档案策略生成价格安全规则文案。
// 与 minimumAllowedPrice 共用同一套算法，避免提示词说 20%、守卫按 10% 拦截的口径分裂。
func formatProductPriceRule(itemPrice float64, policy *productPricePolicy, bargainCount, maxBargainRounds int) string {
	// minimum 是该策略下的最低成交价。
	minimum := minimumAllowedPrice(itemPrice, 0, 0, true, policy)
	// basis 是策略的人类可读说明。
	var basis string
	switch policy.Mode {
	case "percent":
		basis = fmt.Sprintf("最多优惠 %d%%", policy.Value)
	case "amount":
		basis = fmt.Sprintf("最多优惠 %.2f 元", float64(policy.Value)/100)
	case "fixed":
		basis = fmt.Sprintf("最低成交价固定为 %.2f 元", float64(policy.Value)/100)
	default:
		basis = "按货品档案底价策略"
	}
	return fmt.Sprintf(`

不可覆盖的价格安全规则（按货品档案策略）：
- 原价 %.2f 元；%s；最低成交价 %.2f 元。
- 当前砍价轮次 %d，最多允许 %d 轮。
- 回复报价必须带“元”，不得给出低于 %.2f 元的价格。`, itemPrice, basis, minimum, bargainCount, maxBargainRounds, minimum)
}

// minimumAllowedPrice 计算允许的最低价。
// price 是商品标价；maxDiscountPercent/maxDiscountAmount 是账号级折扣上限（percent 与分）；
// allowDiscount 表示本轮是否仍允许降价（砍价轮次未越界）；policy 非 nil 时优先按货品档案策略计算。
//
// 策略与账号参数不叠加：档案存在时完全接管，避免两套口径互相矛盾。
// allowDiscount=false 时一律返回标价，档案策略不得绕过砍价轮次限制。
func minimumAllowedPrice(price float64, maxDiscountPercent, maxDiscountAmount int, allowDiscount bool, policy *productPricePolicy) float64 {
	if price <= 0 {
		return 0
	}
	if !allowDiscount {
		return price
	}
	// minimum 是按策略或账号参数算出的原始最低价。
	var minimum float64
	if policy != nil {
		switch policy.Mode {
		case "percent":
			minimum = price * (1 - float64(policy.Value)/100)
		case "amount":
			minimum = price - float64(policy.Value)/100
		case "fixed":
			minimum = float64(policy.Value) / 100
		default:
			// 未知模式视为无策略，回落账号参数。
			minimum = accountMinimumPrice(price, maxDiscountPercent, maxDiscountAmount)
		}
	} else {
		minimum = accountMinimumPrice(price, maxDiscountPercent, maxDiscountAmount)
	}
	// 下限 <=0 会让守卫把「无下限」当成放行，因此 fail-closed 回落到原价（禁止降价）。
	if minimum <= 0 {
		return price
	}
	// 金额向上取整到分，避免显示或执行价格因普通四舍五入突破折扣上限。
	return math.Ceil(minimum*100-0.0000001) / 100
}

// QuoteFloorCents 返回指定商品当前允许的最低成交价（单位：分）。
//
// 供客服改价工具使用：工具本身不改价，只按与生成后守卫完全相同的口径给出下限，
// 避免工具说一套、守卫拦一套。归零的三种情形都返回 0 表示「不可报价」：
// 商品不存在或无标价、账号配置不可读、下限非正。
//
// 注意它只反映商品维度下限，不掌握会话砍价轮次：本轮是否仍允许降价由生成后守卫
// 结合 withinBargainLimit 判定，因此工具结果不得被理解为「本轮一定可报此价」。
func (a *AIReplierImpl) QuoteFloorCents(ctx context.Context, itemID string) int64 {
	if a == nil || a.store == nil {
		return 0
	}
	// price 是商品标价（元）；无本地商品或标价非正时不可报价。
	_, price, _ := a.itemInfo(ctx, itemID)
	if price <= 0 {
		return 0
	}
	// cfg、err 是该账号的 AI 回复配置与读取失败原因。
	cfg, err := a.store.AIReply.Get(ctx, a.cookieID)
	if err != nil || cfg == nil {
		return 0
	}
	// live 提供货品档案底价策略；查询失败时为空，回落账号级折扣上限。
	live := a.loadLiveKnowledge(ctx, "", itemID)
	// minimum 是按下限口径算出的最低成交价（元）。
	minimum := minimumAllowedPrice(price, cfg.MaxDiscountPercent, cfg.MaxDiscountAmount, true, live.ProductPricePolicy)
	if minimum <= 0 {
		return 0
	}
	// 向上取整到分，与 minimumAllowedPrice 的口径保持一致。
	return int64(math.Ceil(minimum*100 - 0.0000001))
}

// accountMinimumPrice 按账号级两个折扣上限计算最低价。
// 任一上限非正视为不允许该维度让利，返回标价表示不降价。
func accountMinimumPrice(price float64, maxDiscountPercent, maxDiscountAmount int) float64 {
	if maxDiscountPercent <= 0 || maxDiscountAmount <= 0 {
		return price
	}
	// byPercent 是按百分比上限算出的最低价。
	byPercent := price * (1 - float64(maxDiscountPercent)/100)
	// byAmount 是按金额上限算出的最低价。
	byAmount := price - float64(maxDiscountAmount)
	// 两个上限必须同时满足，取更严格（更高）的那个。
	return math.Max(byPercent, byAmount)
}
