package adapter

import (
	"context"
	"errors"
	"testing"

	marketapp "xianyu-go/internal/application/market"
	"xianyu-go/internal/xianyu/mtop"
)

// fakeItemDetailClient 是商品详情客户端的测试替身。
type fakeItemDetailClient struct {
	snapshot mtop.ItemDetailSnapshot
	err      error
	calls    int
}

// FetchItemDetailSnapshot 返回预置快照并统计调用次数。
func (f *fakeItemDetailClient) FetchItemDetailSnapshot(context.Context, string, string) (mtop.ItemDetailSnapshot, error) {
	f.calls++
	return f.snapshot, f.err
}

// TestMarketDetailSourceMapsSnapshotToFacts 验证平台快照被映射为应用层公开事实。
func TestMarketDetailSourceMapsSnapshotToFacts(t *testing.T) {
	// client 是返回固定商品详情快照的测试替身。
	client := &fakeItemDetailClient{snapshot: mtop.ItemDetailSnapshot{
		ItemID: "snapshot-id", Title: "某课程资料", Description: "完整课程与售后说明",
		CategoryID: "cat-1", SellerID: "seller-1", Price: "19.90",
	}}
	// source 是被测的详情来源，客户端由注入函数惰性提供。
	source := NewMarketDetailSource(func() any { return client })
	// facts、err 是映射后的公开事实。
	facts, err := source.FetchDetail(context.Background(), "cookie-value", "123456")
	if err != nil {
		t.Fatalf("映射失败: %v", err)
	}
	if facts.ItemID != "123456" {
		t.Fatalf("商品标识应取请求入参，实际 %q", facts.ItemID)
	}
	if facts.Title != "某课程资料" || facts.Description != "完整课程与售后说明" ||
		facts.CategoryID != "cat-1" || facts.SellerID != "seller-1" {
		t.Fatalf("字段未透传: %+v", facts)
	}
	if facts.PriceCents != 1990 {
		t.Fatalf("价格应换算为 1990 分，实际 %d", facts.PriceCents)
	}
}

// TestMarketDetailSourceRejectsInvalidPrice 验证价格非法时不返回部分事实。
func TestMarketDetailSourceRejectsInvalidPrice(t *testing.T) {
	// price 是当前待验证的平台价格文本，含空值与非法数字两种场景。
	for _, price := range []string{"", "abc"} {
		// client 是回显该价格文本的详情客户端替身。
		client := &fakeItemDetailClient{snapshot: mtop.ItemDetailSnapshot{ItemID: "1", Price: price}}
		// source 是被测的详情来源，用于验证非法价格不产出事实。
		source := NewMarketDetailSource(func() any { return client })
		// _, err 是非法价格的映射错误。
		if _, err := source.FetchDetail(context.Background(), "cookie", "123456"); err == nil {
			t.Fatalf("价格 %q 应返回错误", price)
		}
	}
}

// TestMarketDetailSourceRejectsUnsupportedClient 验证平台客户端缺少详情能力时返回明确错误。
func TestMarketDetailSourceRejectsUnsupportedClient(t *testing.T) {
	// source 是被测的详情来源，其客户端不支持商品详情。
	source := NewMarketDetailSource(func() any { return struct{}{} })
	// _, err 是缺少详情能力的错误返回。
	if _, err := source.FetchDetail(context.Background(), "cookie", "123456"); err == nil {
		t.Fatal("缺少详情能力应返回错误")
	}
}

// TestMarketDetailSourceClassifiesPlatformErrors 验证风控与会话失效被映射为应用层具名错误。
func TestMarketDetailSourceClassifiesPlatformErrors(t *testing.T) {
	// scenarios 是平台错误原文与期望的应用层错误。
	scenarios := []struct {
		// message 是平台错误原文。
		message string
		// target 是期望命中的应用层错误。
		target error
	}{
		{message: "captcha required", target: marketapp.ErrRiskVerification},
		{message: "登录凭证已失效", target: marketapp.ErrPlatformSessionExpired},
	}
	// scenario 是当前待验证的错误分类。
	for _, scenario := range scenarios {
		// source 是返回该平台错误的详情来源。
		source := NewMarketDetailSource(func() any { return &fakeItemDetailClient{err: errors.New(scenario.message)} })
		// err 是分类后的应用层错误。
		err := func() error {
			// fetchErr 是本次详情请求返回的错误。
			_, fetchErr := source.FetchDetail(context.Background(), "cookie", "123456")
			return fetchErr
		}()
		if !errors.Is(err, scenario.target) {
			t.Fatalf("平台错误 %q 应分类为 %v，实际 %v", scenario.message, scenario.target, err)
		}
	}
}

// TestMarketDetailSourcePropagatesPlatformError 验证平台错误原样返回且不返回事实。
func TestMarketDetailSourcePropagatesPlatformError(t *testing.T) {
	// platformErr 是平台详情接口返回的原始错误，应被原样透传。
	platformErr := errors.New("平台详情失败")
	// source 是被测的详情来源，其客户端始终返回该平台错误。
	source := NewMarketDetailSource(func() any { return &fakeItemDetailClient{err: platformErr} })
	// facts、err 是失败时的返回。
	facts, err := source.FetchDetail(context.Background(), "cookie", "123456")
	if !errors.Is(err, platformErr) {
		t.Fatalf("应透传平台错误，实际 %v", err)
	}
	if facts.ItemID != "" {
		t.Fatalf("失败时不应返回部分事实: %+v", facts)
	}
}
