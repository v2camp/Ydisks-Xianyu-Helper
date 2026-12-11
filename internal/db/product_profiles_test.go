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
	// target 是当前方言数据库目标。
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
			// err 是创建档案失败原因。
			if err := target.store.ProductProfiles.Create(ctx, profile); err != nil {
				t.Fatalf("创建档案: %v", err)
			}
			// profile.ID 必须被写入成功。
			if profile.ID <= 0 {
				t.Fatalf("创建后未回填主键: %d", profile.ID)
			}

			// got 是按主键读回的档案。
			// got、err 是读回的档案与失败原因。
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
			// err 是更新档案失败原因。
			if err := target.store.ProductProfiles.Update(ctx, got); err != nil {
				t.Fatalf("更新档案: %v", err)
			}
			// reopened 是更新后重新读回的档案。
			// reopened、err 是更新后重新读回的档案与失败原因。
			reopened, err := target.store.ProductProfiles.Get(ctx, userID, profile.ID)
			if err != nil {
				t.Fatalf("再次读取档案: %v", err)
			}
			if reopened.Enabled {
				t.Fatalf("enabled 关闭后应读回 false")
			}

			// 另一个用户不得读到该档案。直接建第二个用户，避免引入未定义的测试助手。
			otherUser := int64(0)
			// err 是插入第二用户的失败原因。
			if _, err := target.store.DB.ExecContext(ctx,
				`INSERT INTO users (username,email,password_hash) VALUES (?,?,?)`, "product-other", "product-other@e.com", "pw"); err != nil {
				t.Fatalf("创建第二用户: %v", err)
			}
			// err 是读取第二用户主键的失败原因。
			if err := target.store.DB.QueryRowContext(ctx,
				`SELECT id FROM users WHERE username=?`, "product-other").Scan(&otherUser); err != nil {
				t.Fatalf("读取第二用户: %v", err)
			}
			// err 是跨用户读取的返回错误，期望 ErrNotFound。
			if _, err := target.store.ProductProfiles.Get(ctx, otherUser, profile.ID); !errors.Is(err, ErrNotFound) {
				t.Fatalf("跨用户读取应返回 ErrNotFound，got=%v", err)
			}

			// 列表只返回本用户档案。
			// list、err 是本用户的档案列表与失败原因。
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
	// target 是当前方言数据库目标。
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
			// err 是创建档案失败原因。
			// err 是创建档案失败原因。
			if err := target.store.ProductProfiles.Create(ctx, profile); err != nil {
				t.Fatalf("创建档案: %v", err)
			}

			// 绑定两个 item，验证一个档案可被多个货架商品复用（复制商品场景）。
			for _, itemID := range []string{"item-a", "item-b"} {
				// err 是绑定失败原因。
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
			// found、err 是按 item 解析出的档案与失败原因。
			found, err := target.store.ProductProfiles.FindByItem(ctx, cookieID, "item-a")
			if err != nil {
				t.Fatalf("按 item 查询: %v", err)
			}
			if found.ID != profile.ID {
				t.Fatalf("解析到错误档案: %+v", found)
			}

			// 解绑 item-a 后再查必须未找到。
			// err 是解绑失败原因。
			if err := target.store.ProductProfiles.UnbindItem(ctx, profile.ID, cookieID, "item-a"); err != nil {
				t.Fatalf("解绑: %v", err)
			}
			// err 是解绑后查询返回错误，期望 ErrNotFound。
			if _, err := target.store.ProductProfiles.FindByItem(ctx, cookieID, "item-a"); !errors.Is(err, ErrNotFound) {
				t.Fatalf("解绑后应未找到，got=%v", err)
			}

			// 档案关闭后，即便绑定仍启用，FindByItem 也不得返回。
			profile.Enabled = false
			// err 是更新档案失败原因。
			if err := target.store.ProductProfiles.Update(ctx, profile); err != nil {
				t.Fatalf("关闭档案: %v", err)
			}
			// err 是档案关闭后查询返回错误，期望 ErrNotFound。
			if _, err := target.store.ProductProfiles.FindByItem(ctx, cookieID, "item-b"); !errors.Is(err, ErrNotFound) {
				t.Fatalf("档案关闭后应未找到，got=%v", err)
			}

			// 删除档案后绑定级联消失：重新启用档案也不应再解析到。
			profile.Enabled = true
			// err 是更新档案失败原因。
			if err := target.store.ProductProfiles.Update(ctx, profile); err != nil {
				t.Fatalf("重新启用档案: %v", err)
			}
			// err 是删除档案失败原因。
			if err := target.store.ProductProfiles.Delete(ctx, userID, profile.ID); err != nil {
				t.Fatalf("删除档案: %v", err)
			}
			// err 是档案删除后查询返回错误，期望 ErrNotFound。
			if _, err := target.store.ProductProfiles.FindByItem(ctx, cookieID, "item-b"); !errors.Is(err, ErrNotFound) {
				t.Fatalf("档案删除后绑定应级联消失，got=%v", err)
			}
		})
	}
}

// TestMultiDB_ProductProfileCardAndMisses 覆盖按卡券解析、未找到与越权更新/删除分支。
// 这些分支是生产兜底路径的必经分支，必须锁定返回值语义。
func TestMultiDB_ProductProfileCardAndMisses(t *testing.T) {
	// target 是当前方言数据库目标。
	for _, target := range allTestTargets(t) {
		t.Run(target.name, func(t *testing.T) {
			defer target.cleanup()
			// ctx 只用于当前测试的仓储调用。
			ctx := context.Background()
			// userID、cookieID 是档案归属账号。
			userID, cookieID := seedAccount(t, target.store)
			// cardID 是关联卡券主键。
			cardID, err := target.store.Cards.Create(ctx, &CardFull{UserID: userID, Name: "卡券", Type: "text", TextContent: "x", Enabled: true})
			if err != nil {
				t.Fatalf("创建卡券: %v", err)
			}
			// profile 是关联该卡券的档案。
			profile := &ProductProfile{UserID: userID, Code: "sku-card", Name: "卡券货品", CardID: cardID, Enabled: true}
			// err 是创建档案失败原因。
			if err := target.store.ProductProfiles.Create(ctx, profile); err != nil {
				t.Fatalf("创建档案: %v", err)
			}
			// byCard、err 是按卡券解析出的档案与失败原因。
			byCard, err := target.store.ProductProfiles.FindByCardID(ctx, userID, cardID)
			if err != nil || byCard.ID != profile.ID {
				t.Fatalf("按卡券解析不符: %+v err=%v", byCard, err)
			}
			// 未关联的卡券必须返回 ErrNotFound。
			if _, err := target.store.ProductProfiles.FindByCardID(ctx, userID, 999999); !errors.Is(err, ErrNotFound) {
				t.Fatalf("未关联卡券应返回 ErrNotFound，got=%v", err)
			}
			// 关闭档案后按卡券也不得解析到。
			profile.Enabled = false
			// err 是关闭档案失败原因。
			if err := target.store.ProductProfiles.Update(ctx, profile); err != nil {
				t.Fatalf("关闭档案: %v", err)
			}
			// err 是关闭后按卡券查询返回错误，期望 ErrNotFound。
			if _, err := target.store.ProductProfiles.FindByCardID(ctx, userID, cardID); !errors.Is(err, ErrNotFound) {
				t.Fatalf("关闭后按卡券应未找到，got=%v", err)
			}
			// 越权更新与删除必须返回 ErrNotFound。
			otherProfile := *profile
			otherProfile.UserID = userID + 100
			// err 是越权更新返回错误，期望 ErrNotFound。
			if err := target.store.ProductProfiles.Update(ctx, &otherProfile); !errors.Is(err, ErrNotFound) {
				t.Fatalf("越权更新应返回 ErrNotFound，got=%v", err)
			}
			// err 是越权删除返回错误，期望 ErrNotFound。
			if err := target.store.ProductProfiles.Delete(ctx, userID+100, profile.ID); !errors.Is(err, ErrNotFound) {
				t.Fatalf("越权删除应返回 ErrNotFound，got=%v", err)
			}
			_ = cookieID
		})
	}
}

// TestApplyDefaultPricePolicy 只有模式为空才整套补默认，显式 percent=0 必须保留。
func TestApplyDefaultPricePolicy(t *testing.T) {
	// 空模式补默认。
	empty := &ProductProfile{}
	applyDefaultPricePolicy(empty)
	if empty.MinPriceMode != "percent" || empty.MinPriceValue != 20 {
		t.Fatalf("空模式应补 percent/20: %+v", empty)
	}
	// 显式 percent=0 不得被改成 20。
	explicit := &ProductProfile{MinPriceMode: "percent", MinPriceValue: 0}
	applyDefaultPricePolicy(explicit)
	if explicit.MinPriceValue != 0 {
		t.Fatalf("显式 0 不得被改写: %+v", explicit)
	}
	// 负数取值收敛到 0。
	negative := &ProductProfile{MinPriceMode: "amount", MinPriceValue: -5}
	applyDefaultPricePolicy(negative)
	if negative.MinPriceValue != 0 {
		t.Fatalf("负数应收敛到 0: %+v", negative)
	}
}

// TestMultiDB_ProductProfileCardOwnership 跨用户卡券必须不可见、不可绑定。
// 卡券主键是全局自增的：若解析不按 user_id 过滤，他人可用顺序 ID 把档案挂到别人卡券上。
func TestMultiDB_ProductProfileCardOwnership(t *testing.T) {
	// target 是当前方言数据库目标。
	for _, target := range allTestTargets(t) {
		t.Run(target.name, func(t *testing.T) {
			defer target.cleanup()
			// ctx 只用于当前测试的仓储调用。
			ctx := context.Background()
			// userA、cookieA 是卡券与档案的真实归属者。
			userA, cookieA := seedAccount(t, target.store)
			// cardID 属于 userA。
			cardID, err := target.store.Cards.Create(ctx, &CardFull{UserID: userA, Name: "A 的卡券", Type: "text", TextContent: "x", Enabled: true})
			if err != nil {
				t.Fatalf("创建卡券: %v", err)
			}
			// profileA 是 userA 的档案。
			profileA := &ProductProfile{UserID: userA, Code: "a", Name: "A 档案", CardID: cardID, Enabled: true}
			// err 是创建档案失败原因。
			if err := target.store.ProductProfiles.Create(ctx, profileA); err != nil {
				t.Fatalf("创建档案: %v", err)
			}
			// 构造第二个用户。
			otherUser := int64(0)
			// err 是插入第二用户失败原因。
			if _, err := target.store.DB.ExecContext(ctx, `INSERT INTO users (username,email,password_hash) VALUES (?,?,?)`, "owner-b", "owner-b@e.com", "pw"); err != nil {
				t.Fatalf("创建第二用户: %v", err)
			}
			// err 是读取第二用户主键失败原因。
			if err := target.store.DB.QueryRowContext(ctx, `SELECT id FROM users WHERE username=?`, "owner-b").Scan(&otherUser); err != nil {
				t.Fatalf("读取第二用户: %v", err)
			}
			// B 用 A 的卡券解析档案必须未找到。
			if _, err := target.store.ProductProfiles.FindByCardID(ctx, otherUser, cardID); !errors.Is(err, ErrNotFound) {
				t.Fatalf("跨用户卡券解析应未找到，got=%v", err)
			}
			// B 对 A 的卡券归属校验必须为 false。
			owned, err := target.store.ProductProfiles.CardOwnedByUser(ctx, otherUser, cardID)
			if err != nil || owned {
				t.Fatalf("跨用户卡券归属校验应为 false: owned=%v err=%v", owned, err)
			}
			_ = cookieA
		})
	}
}
