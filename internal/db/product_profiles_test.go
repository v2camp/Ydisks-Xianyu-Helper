package db

import (
	"context"
	"errors"
	"testing"
)

// TestMultiDB_ProductProfilesCRUD 覆盖货品档案的基本读写与默认值。
// 关键断言：
//   - 未设置 min_price_mode/min_price_value 时，库内默认 percent/20（用户 2026-12-10 拍板的默认底价口径）。
//   - enabled 列以 INTEGER 存储，读回为 bool；这是双方言兼容的硬要求。
//   - 归属不符（不同 user_id）必须返回 ErrNotFound，不能越权读到别人的档案。
func TestMultiDB_ProductProfilesCRUD(t *testing.T) {
	for _, target := range allTestTargets(t) {
		t.Run(target.name, func(t *testing.T) {
			defer target.cleanup()
			// ctx 只用于当前测试的仓储调用。
			ctx := context.Background()
			// userID 是档案所有者；cookieID 仅作外键占位。
			userID, cookieID := seedAccount(t, target.store)
			// profile 是待创建的档案；MinPrice 留零值以验证库默认值。
			profile := &ProductProfile{
				UserID:       userID,
				Code:         "sku-001",
				Name:         "测试货品",
				SpecsJSON:    `{"构成":"全34集"}`,
				DeliveryJSON: `{"发货":"百度网盘"}`,
				AfterSales:   "7 天内可补发",
				Enabled:      true,
			}
			if err := target.store.ProductProfiles.Create(ctx, profile); err != nil {
				t.Fatalf("创建档案: %v", err)
			}
			// profile.ID 必须被写入成功。
			if profile.ID <= 0 {
				t.Fatalf("创建后未回填主键: %d", profile.ID)
			}

			// got 是按主键读回的档案。
			got, err := target.store.ProductProfiles.Get(ctx, userID, profile.ID)
			if err != nil {
				t.Fatalf("读取档案: %v", err)
			}
			if got.Code != "sku-001" || got.Name != "测试货品" {
				t.Fatalf("读回字段不符: %+v", got)
			}
			// 默认底价策略必须是 percent/20（库默认值，不依赖调用方显式赋值）。
			if got.MinPriceMode != "percent" || got.MinPriceValue != 20 {
				t.Fatalf("默认底价策略不符: mode=%q value=%d", got.MinPriceMode, got.MinPriceValue)
			}
			// enabled 必须读回 true，证明布尔整数映射正确。
			if !got.Enabled {
				t.Fatalf("enabled 应读回 true")
			}

			// 关闭后读回 false，验证 0/1 双向映射。
			got.Enabled = false
			if err := target.store.ProductProfiles.Update(ctx, got); err != nil {
				t.Fatalf("更新档案: %v", err)
			}
			// reopened 是更新后重新读回的档案。
			reopened, err := target.store.ProductProfiles.Get(ctx, userID, profile.ID)
			if err != nil {
				t.Fatalf("再次读取档案: %v", err)
			}
			if reopened.Enabled {
				t.Fatalf("enabled 关闭后应读回 false")
			}

			// 另一个用户不得读到该档案。直接建第二个用户，避免引入未定义的测试助手。
			otherUser := int64(0)
			if _, err := target.store.DB.ExecContext(ctx,
				`INSERT INTO users (username,email,password_hash) VALUES (?,?,?)`, "product-other", "product-other@e.com", "pw"); err != nil {
				t.Fatalf("创建第二用户: %v", err)
			}
			if err := target.store.DB.QueryRowContext(ctx,
				`SELECT id FROM users WHERE username=?`, "product-other").Scan(&otherUser); err != nil {
				t.Fatalf("读取第二用户: %v", err)
			}
			if _, err := target.store.ProductProfiles.Get(ctx, otherUser, profile.ID); !errors.Is(err, ErrNotFound) {
				t.Fatalf("跨用户读取应返回 ErrNotFound，got=%v", err)
			}

			// 列表只返回本用户档案。
			list, err := target.store.ProductProfiles.List(ctx, userID)
			if err != nil {
				t.Fatalf("列出档案: %v", err)
			}
			if len(list) != 1 || list[0].ID != profile.ID {
				t.Fatalf("列表不符: %+v", list)
			}

			_ = cookieID
		})
	}
}

// TestMultiDB_ProductProfileItemBinding 覆盖 item 绑定与级联删除。
// 关键断言：
//   - FindByItem 只返回 enabled 的绑定且档案本身 enabled。
//   - UnbindItem 后 FindByItem 返回 ErrNotFound。
//   - 删除档案后绑定被级联删除（外键 ON DELETE CASCADE）。
func TestMultiDB_ProductProfileItemBinding(t *testing.T) {
	for _, target := range allTestTargets(t) {
		t.Run(target.name, func(t *testing.T) {
			defer target.cleanup()
			// ctx 只用于当前测试的仓储调用。
			ctx := context.Background()
			// userID 与 cookieID 是绑定归属的账号层。
			userID, cookieID := seedAccount(t, target.store)
			// profile 是绑定目标档案。
			profile := &ProductProfile{
				UserID:  userID,
				Code:    "sku-bind",
				Name:    "绑定货品",
				Enabled: true,
			}
			if err := target.store.ProductProfiles.Create(ctx, profile); err != nil {
				t.Fatalf("创建档案: %v", err)
			}

			// 绑定两个 item，验证一个档案可被多个货架商品复用（复制商品场景）。
			for _, itemID := range []string{"item-a", "item-b"} {
				if err := target.store.ProductProfiles.BindItem(ctx, &ProductItemBinding{
					ProfileID: profile.ID,
					CookieID:  cookieID,
					ItemID:    itemID,
					Enabled:   true,
				}); err != nil {
					t.Fatalf("绑定 %s: %v", itemID, err)
				}
			}

			// found 是 item-a 解析出的档案。
			found, err := target.store.ProductProfiles.FindByItem(ctx, cookieID, "item-a")
			if err != nil {
				t.Fatalf("按 item 查询: %v", err)
			}
			if found.ID != profile.ID {
				t.Fatalf("解析到错误档案: %+v", found)
			}

			// 解绑 item-a 后再查必须未找到。
			if err := target.store.ProductProfiles.UnbindItem(ctx, profile.ID, cookieID, "item-a"); err != nil {
				t.Fatalf("解绑: %v", err)
			}
			if _, err := target.store.ProductProfiles.FindByItem(ctx, cookieID, "item-a"); !errors.Is(err, ErrNotFound) {
				t.Fatalf("解绑后应未找到，got=%v", err)
			}

			// 档案关闭后，即便绑定仍启用，FindByItem 也不得返回。
			profile.Enabled = false
			if err := target.store.ProductProfiles.Update(ctx, profile); err != nil {
				t.Fatalf("关闭档案: %v", err)
			}
			if _, err := target.store.ProductProfiles.FindByItem(ctx, cookieID, "item-b"); !errors.Is(err, ErrNotFound) {
				t.Fatalf("档案关闭后应未找到，got=%v", err)
			}

			// 删除档案后绑定级联消失：重新启用档案也不应再解析到。
			profile.Enabled = true
			if err := target.store.ProductProfiles.Update(ctx, profile); err != nil {
				t.Fatalf("重新启用档案: %v", err)
			}
			if err := target.store.ProductProfiles.Delete(ctx, userID, profile.ID); err != nil {
				t.Fatalf("删除档案: %v", err)
			}
			if _, err := target.store.ProductProfiles.FindByItem(ctx, cookieID, "item-b"); !errors.Is(err, ErrNotFound) {
				t.Fatalf("档案删除后绑定应级联消失，got=%v", err)
			}
		})
	}
}
