// quote_floor_test.go 验证客服改价工具使用的底价查询与生成后守卫同源。
package engine

import (
	"context"
	"testing"

	"xianyu-go/internal/db"
)

// setupQuoteAccount 写入一件标价 100 元的商品与账号折扣配置。
func setupQuoteAccount(t *testing.T, percent, amount int) (*db.Store, func()) {
	t.Helper()
	// s、cleanup 是带账号的测试 store。
	s, cleanup := newAIStore(t)
	// ctx 是测试上下文。
	ctx := context.Background()
	// 写入账号折扣上限。
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO ai_reply_settings
		(cookie_id, ai_enabled, max_discount_percent, max_discount_amount, max_bargain_rounds, custom_prompts)
		VALUES ('cid', 1, ?, ?, 3, '')`, percent, amount); err != nil {
		t.Fatalf("写入 AI 设置失败: %v", err)
	}
	// 写入标价 100 元的商品。
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO item_info
		(cookie_id, item_id, item_title, item_price, item_description) VALUES ('cid', 'item-quote', '测试商品', 100, '')`); err != nil {
		t.Fatalf("写入商品失败: %v", err)
	}
	return s, cleanup
}

// TestQuoteFloorCentsUsesAccountPolicy 无货品档案时按账号两项上限取更严格者。
// percent=20、amount=1 元：max(80, 99) = 99 元。
func TestQuoteFloorCentsUsesAccountPolicy(t *testing.T) {
	// s、cleanup 是测试 store。
	s, cleanup := setupQuoteAccount(t, 20, 1)
	defer cleanup()
	// a 是待测回复器。
	a := NewAIReplier("cid", s, nil)
	// floor 是最低成交价（分）。
	floor := a.QuoteFloorCents(context.Background(), "item-quote")
	if floor != 9900 {
		t.Fatalf("账号策略下限应为 9900 分: %d", floor)
	}
}

// TestQuoteFloorCentsPrefersProductPolicy 货品档案存在时档案策略完全接管账号参数。
func TestQuoteFloorCentsPrefersProductPolicy(t *testing.T) {
	// s、cleanup 是测试 store。
	s, cleanup := setupQuoteAccount(t, 20, 1)
	defer cleanup()
	// ctx 是测试上下文。
	ctx := context.Background()
	// ownerID 是账号所有者。
	ownerID, err := s.Cookies.GetOwnerID(ctx, "cid")
	if err != nil {
		t.Fatalf("GetOwnerID: %v", err)
	}
	// profile 是 percent=30 的货品档案。
	profile := &db.ProductProfile{UserID: ownerID, Code: "sku-quote", Name: "测试货品", MinPriceMode: "percent", MinPriceValue: 30, Enabled: true}
	// createErr 是创建档案的失败原因。
	if createErr := s.ProductProfiles.Create(ctx, profile); createErr != nil {
		t.Fatalf("创建档案: %v", createErr)
	}
	// bindErr 是绑定商品的失败原因。
	if bindErr := s.ProductProfiles.BindItem(ctx, &db.ProductItemBinding{CookieID: "cid", ItemID: "item-quote", ProfileID: profile.ID, Enabled: true}); bindErr != nil {
		t.Fatalf("绑定商品: %v", bindErr)
	}
	// a 是待测回复器。
	a := NewAIReplier("cid", s, nil)
	// floor 是档案策略算出的下限：100 × (1-30%) = 70 元。
	floor := a.QuoteFloorCents(ctx, "item-quote")
	if floor != 7000 {
		t.Fatalf("档案策略下限应为 7000 分: %d", floor)
	}
}

// TestQuoteFloorCentsUnpriceable 无商品或标价非正时返回 0 表示不可报价。
func TestQuoteFloorCentsUnpriceable(t *testing.T) {
	// s、cleanup 是测试 store。
	s, cleanup := setupQuoteAccount(t, 20, 1)
	defer cleanup()
	// a 是待测回复器。
	a := NewAIReplier("cid", s, nil)
	// floor 是未知商品的底价结果。
	if floor := a.QuoteFloorCents(context.Background(), "item-missing"); floor != 0 {
		t.Fatalf("未知商品应返回 0: %d", floor)
	}
}
