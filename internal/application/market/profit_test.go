package market

import "testing"

// defaultProfitParams 返回与设置默认值一致的利润参数。
func defaultProfitParams() ProfitParams {
	return ProfitParams{
		FeeRateBP: 160, RefundRateBP: 500, BargainRateBP: 800,
		TargetDiscountBP: 9500, DeliveryCostCents: 0,
	}
}

// TestEstimateProfitDefaults 验证默认参数下各费用与 ROI 的整数分口径。
func TestEstimateProfitDefaults(t *testing.T) {
	// got 是中位价 10000、采购价 3000 的利润估算。
	got := EstimateProfit(3000, 10000, defaultProfitParams())
	if got.RevenueCents != 9500 || got.FeeCents != 152 || got.RefundBufferCents != 475 || got.BargainBufferCents != 760 {
		t.Fatalf("收入或缓冲费用不符: %+v", got)
	}
	if got.MarginCents != 5113 || got.ROIBP != 17043 {
		t.Fatalf("毛利或 ROI 不符: %+v", got)
	}
}

// TestEstimateProfitZeroProcurement 验证采购价为 0 时 ROI 记 0 且毛利仍可计算。
func TestEstimateProfitZeroProcurement(t *testing.T) {
	// got 是零采购价的利润估算。
	got := EstimateProfit(0, 10000, defaultProfitParams())
	if got.ROIBP != 0 {
		t.Fatalf("零采购价的 ROI 应为 0，实际 %d", got.ROIBP)
	}
	if got.MarginCents != 8113 {
		t.Fatalf("零采购价的毛利应为 8113，实际 %d", got.MarginCents)
	}
}

// TestEstimateProfitNegativeMargin 验证采购价高于预估收入时毛利与 ROI 均为负。
func TestEstimateProfitNegativeMargin(t *testing.T) {
	// got 是高采购价的利润估算。
	got := EstimateProfit(10000, 10000, defaultProfitParams())
	if got.MarginCents != -1887 || got.ROIBP != -1887 {
		t.Fatalf("负毛利或负 ROI 不符: %+v", got)
	}
}
