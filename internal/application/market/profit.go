package market

// ProfitParams 是虚拟资源利润测算参数，全部以基点或分表示。
type ProfitParams struct {
	// FeeRateBP 是平台服务费率，单位基点。
	FeeRateBP int64
	// RefundRateBP 是退款风险缓冲率，单位基点。
	RefundRateBP int64
	// BargainRateBP 是议价让利缓冲率，单位基点。
	BargainRateBP int64
	// TargetDiscountBP 是预估转售价相对中位价的折扣率，单位基点。
	TargetDiscountBP int64
	// DeliveryCostCents 是单笔交付成本，单位分。
	DeliveryCostCents int64
}

// ProfitEstimate 是利润测算结果，金额单位均为分。
type ProfitEstimate struct {
	// RevenueCents 是预估转售收入。
	RevenueCents int64
	// FeeCents 是平台服务费。
	FeeCents int64
	// RefundBufferCents 是退款风险缓冲。
	RefundBufferCents int64
	// BargainBufferCents 是议价让利缓冲。
	BargainBufferCents int64
	// CostCents 是采购与交付成本合计。
	CostCents int64
	// MarginCents 是预估毛利。
	MarginCents int64
	// ROIBP 是预估投入产出比，单位基点；采购价为 0 时记 0。
	ROIBP int64
}

// EstimateProfit 按固定口径计算虚拟资源的预估收入、费用与毛利。
// 所有金额使用整数分，费率类参数使用基点并四舍五入到分。
func EstimateProfit(procurementCents, medianCents int64, params ProfitParams) ProfitEstimate {
	// revenue 是打折后的预估转售收入。
	revenue := multiplyBasisPoints(medianCents, params.TargetDiscountBP)
	// fee 是平台服务费。
	fee := multiplyBasisPoints(revenue, params.FeeRateBP)
	// refund 是退款风险缓冲。
	refund := multiplyBasisPoints(revenue, params.RefundRateBP)
	// bargain 是议价让利缓冲。
	bargain := multiplyBasisPoints(revenue, params.BargainRateBP)
	// cost 是采购与交付成本合计。
	cost := procurementCents + params.DeliveryCostCents
	// margin 是扣除全部费用后的预估毛利。
	margin := revenue - fee - refund - bargain - cost
	// roi 是投入产出比；无采购成本时不做除法。
	roi := int64(0)
	if procurementCents > 0 {
		roi = divideRound(margin*10000, procurementCents)
	}
	return ProfitEstimate{
		RevenueCents:       revenue,
		FeeCents:           fee,
		RefundBufferCents:  refund,
		BargainBufferCents: bargain,
		CostCents:          cost,
		MarginCents:        margin,
		ROIBP:              roi,
	}
}

// multiplyBasisPoints 按基点比例缩放金额并四舍五入到分。
func multiplyBasisPoints(amount, basisPoints int64) int64 {
	if amount <= 0 || basisPoints <= 0 {
		return 0
	}
	return (amount*basisPoints + 5000) / 10000
}

// divideRound 对整数除法做四舍五入，负数向远离零的方向舍入。
func divideRound(numerator, denominator int64) int64 {
	if denominator == 0 {
		return 0
	}
	if numerator >= 0 {
		return (numerator + denominator/2) / denominator
	}
	return -((-numerator + denominator/2) / denominator)
}
