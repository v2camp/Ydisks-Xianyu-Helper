// product_facts_test.go 货品档案注入与底价策略的聚焦测试。
// 覆盖三种策略模式、边界放行、档案覆盖账号、以及「商品不在本地库但档案存在」的稳定性要求。
package engine

import (
	"context"
	"strings"
	"testing"

	"xianyu-go/internal/db"
)

// TestMinimumAllowedPriceProfileModes 三种档案策略模式必须各自算出正确下限，并向上取整到分。
func TestMinimumAllowedPriceProfileModes(t *testing.T) {
	// cases 是价格、策略与期望下限的表驱动用例。
	cases := []struct {
		name   string
		price  float64
		policy *productPricePolicy
		want   float64
	}{
		{name: "percent20/1.9", price: 1.9, policy: &productPricePolicy{Mode: "percent", Value: 20}, want: 1.52},
		{name: "amount100分/1.9", price: 1.9, policy: &productPricePolicy{Mode: "amount", Value: 100}, want: 0.9},
		{name: "fixed150分", price: 1.9, policy: &productPricePolicy{Mode: "fixed", Value: 150}, want: 1.5},
		{name: "percent 向上取整", price: 0.11, policy: &productPricePolicy{Mode: "percent", Value: 20}, want: 0.09},
		{name: "无策略沿用旧公式", price: 1.9, policy: nil, want: 1.71},
	}
	// tc 是当前表驱动用例。
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// got 是实测下限；账号参数固定为 10%/100 分，用于证明 policy 非空时它们不参与。
			got := minimumAllowedPrice(tc.price, 10, 100, true, tc.policy)
			if got != tc.want {
				t.Fatalf("下限不符: got=%.2f want=%.2f", got, tc.want)
			}
		})
	}
}

// TestMinimumAllowedPriceProfileOverridesAccount 策略非空时账号参数不参与；禁止降价时一律返回原价。
func TestMinimumAllowedPriceProfileOverridesAccount(t *testing.T) {
	// policy 是 20% 策略。
	policy := &productPricePolicy{Mode: "percent", Value: 20}
	// 账号参数设成极端值，若仍生效会得到不同结果。
	if got := minimumAllowedPrice(10, 90, 900, true, policy); got != 8 {
		t.Fatalf("策略应覆盖账号参数: got=%.2f want=8.00", got)
	}
	// 砍价轮次越界时禁止降价，策略不得绕过。
	if got := minimumAllowedPrice(10, 90, 900, false, policy); got != 10 {
		t.Fatalf("禁止降价时必须返回原价: got=%.2f want=10.00", got)
	}
}

// TestMinimumAllowedPriceAtBoundary 报价等于下限时必须放行，严格小于才拦截。
func TestMinimumAllowedPriceAtBoundary(t *testing.T) {
	// policy 是 20% 策略，price=10 时下限为 8。
	policy := &productPricePolicy{Mode: "percent", Value: 20}
	// minimum 是算出的下限。
	minimum := minimumAllowedPrice(10, 0, 0, true, policy)
	// 等于下限不得被判定为不安全报价。
	if _, unsafe := unsafeOfferedPrice("就 8 元吧", minimum); unsafe {
		t.Fatalf("等于下限应放行: minimum=%.2f", minimum)
	}
	// 低于下限必须拦截。
	if _, unsafe := unsafeOfferedPrice("7.99 元可以吗", minimum); !unsafe {
		t.Fatalf("低于下限应拦截: minimum=%.2f", minimum)
	}
}

// TestLoadProductFactsFromProfile 商品不在 item_info 也要能从档案读到事实与底价策略。
// 这是「事实不跟随货架商品生命周期」的核心证明：删除货架商品后档案仍然生效。
func TestLoadProductFactsFromProfile(t *testing.T) {
	// s、cleanup 是带账号的测试 store。
	s, cleanup := newAIStore(t)
	defer cleanup()
	// ctx 是本地库写入上下文。
	ctx := context.Background()
	// ownerID 是账号所有者。
	// ownerID、err 是账号所有者与读取失败原因。
	ownerID, err := s.Cookies.GetOwnerID(ctx, "cid")
	if err != nil {
		t.Fatalf("GetOwnerID: %v", err)
	}
	// profile 是待建档案，含构成、发货与售后。
	profile := &db.ProductProfile{
		UserID:       ownerID,
		Code:         "sku-live",
		Name:         "测试剧集",
		SpecsJSON:    `{"构成":"全 34 集"}`,
		DeliveryJSON: `{"发货方式":"百度网盘"}`,
		AfterSales:   "7 天内可补发",
		Enabled:      true,
	}
	// err 是创建档案失败原因。
	if err := s.ProductProfiles.Create(ctx, profile); err != nil {
		t.Fatalf("创建档案: %v", err)
	}
	// 绑定 item-live，但**不**写 item_info，模拟商品已下架或从未同步。
	if err := s.ProductProfiles.BindItem(ctx, &db.ProductItemBinding{
		ProfileID: profile.ID, CookieID: "cid", ItemID: "item-live", Enabled: true,
	}); err != nil {
		t.Fatalf("绑定 item: %v", err)
	}
	// a 是待测 AI 实现。
	a := NewAIReplier("cid", s, nil)
	// facts、policy 是加载结果。
	facts, policy := a.loadProductFacts(ctx, "item-live")
	// joined 是便于断言的拼接结果。
	joined := strings.Join(facts, "\n")
	if !strings.Contains(joined, "构成：全 34 集") {
		t.Fatalf("缺构成事实: %s", joined)
	}
	if !strings.Contains(joined, "发货方式：百度网盘") {
		t.Fatalf("缺发货事实: %s", joined)
	}
	if !strings.Contains(joined, "7 天内可补发") {
		t.Fatalf("缺售后事实: %s", joined)
	}
	if policy == nil || policy.Mode != "percent" || policy.Value != 20 {
		t.Fatalf("底价策略不符: %+v", policy)
	}
}

// TestLoadProductFactsFallbackByCard 无 item 绑定时，按自动化规则绑定的卡券兜底解析档案。
func TestLoadProductFactsFallbackByCard(t *testing.T) {
	// s、cleanup 是带账号的测试 store。
	s, cleanup := newAIStore(t)
	defer cleanup()
	// ctx 是本地库写入上下文。
	ctx := context.Background()
	// ownerID 是账号所有者。
	// ownerID、err 是账号所有者与读取失败原因。
	ownerID, err := s.Cookies.GetOwnerID(ctx, "cid")
	if err != nil {
		t.Fatalf("GetOwnerID: %v", err)
	}
	// card 是该商品自动化规则绑定的卡券。
	// cardID、err 是卡券主键与创建失败原因。
	cardID, err := s.Cards.Create(ctx, &db.CardFull{UserID: ownerID, Name: "夸克卡密", Type: "text", TextContent: "夸克网盘", Enabled: true})
	if err != nil {
		t.Fatalf("创建卡券: %v", err)
	}
	// profile 关联该卡券。
	profile := &db.ProductProfile{
		UserID: ownerID, Code: "sku-card", Name: "卡券货品", CardID: cardID,
		SpecsJSON: `{"构成":"全 12 集"}`, Enabled: true,
	}
	// err 是创建档案失败原因。
	if err := s.ProductProfiles.Create(ctx, profile); err != nil {
		t.Fatalf("创建档案: %v", err)
	}
	// 写入一条绑定该卡券的商品自动化规则，使 itemID → cardID 通路成立。
	if _, err := s.Automation.Create(ctx, db.AutomationRuleInput{
		UserID: ownerID, CookieID: "cid", ItemID: "item-card", Name: "发货规则",
		TriggerType: "order_paid", Enabled: true,
		Actions: []db.AutomationActionInput{{
			ActionType: "send_card", CardID: cardID,
			ConfigJSON: `{}`, Enabled: true, SortOrder: 1,
		}},
	}); err != nil {
		t.Fatalf("写入自动化规则: %v", err)
	}
	// a 是待测 AI 实现。
	a := NewAIReplier("cid", s, nil)
	// facts 是加载结果。
	facts, _ := a.loadProductFacts(ctx, "item-card")
	if !strings.Contains(strings.Join(facts, "\n"), "构成：全 12 集") {
		t.Fatalf("按卡券兜底未命中档案: %v", facts)
	}
}

// TestFormatProductPriceRule 覆盖三种策略模式与未知模式的提示词文案。
// 文案里的最低成交价必须与 minimumAllowedPrice 一致，否则提示词会诱导模型报出被守卫拦下的价格。
func TestFormatProductPriceRule(t *testing.T) {
	// cases 是策略与期望文案关键片段。
	cases := []struct {
		name   string
		policy *productPricePolicy
		want   []string
	}{
		{name: "percent", policy: &productPricePolicy{Mode: "percent", Value: 20}, want: []string{"最多优惠 20%", "最低成交价 8.00 元"}},
		{name: "amount", policy: &productPricePolicy{Mode: "amount", Value: 100}, want: []string{"最多优惠 1.00 元", "最低成交价 9.00 元"}},
		{name: "fixed", policy: &productPricePolicy{Mode: "fixed", Value: 550}, want: []string{"最低成交价固定为 5.50 元", "最低成交价 5.50 元"}},
		{name: "unknown", policy: &productPricePolicy{Mode: "weird", Value: 1}, want: []string{"按货品档案底价策略"}},
	}
	// tc 是当前表驱动用例。
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// got 是生成的提示词片段。
			got := formatProductPriceRule(10, tc.policy, 1, 3)
			// want 是必须出现的关键片段。
			for _, want := range tc.want {
				if !strings.Contains(got, want) {
					t.Fatalf("缺少片段 %q: %s", want, got)
				}
			}
			if !strings.Contains(got, "当前砍价轮次 1，最多允许 3 轮") {
				t.Fatalf("缺少轮次约束: %s", got)
			}
		})
	}
}

// TestFlattenJSONFactsAndScalars 覆盖 JSON 展开与各标量类型的分支。
// 这些纯函数决定档案事实的注入文案，分支漏测会让某类字段静默消失。
func TestFlattenJSONFactsAndScalars(t *testing.T) {
	// raw 混合了字符串、整数、小数、布尔与不可标量化值。
	raw := `{"构成":"全 34 集","集数":34,"比例":0.75,"完结":true,"下架":false,"嵌套":{"a":1}}`
	// lines 是展开后的事实行。
	lines := flattenJSONFacts(raw)
	// joined 是便于断言的拼接结果。
	joined := strings.Join(lines, "\n")
	// want 是必须具备的事实行片段。
	for _, want := range []string{"构成：全 34 集", "集数：34", "比例：0.75", "完结：是", "下架：否"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("缺少事实行 %q: %s", want, joined)
		}
	}
	// 嵌套对象不可标量化，必须被跳过而不是输出 [object]。
	if strings.Contains(joined, "嵌套") {
		t.Fatalf("嵌套对象应跳过: %s", joined)
	}
	// 非法 JSON 返回 nil，不 panic。
	if got := flattenJSONFacts("{bad"); got != nil {
		t.Fatalf("非法 JSON 应返回 nil: %v", got)
	}
	// 空串返回 nil。
	if got := flattenJSONFacts("  "); got != nil {
		t.Fatalf("空串应返回 nil: %v", got)
	}
}

// TestProductPolicyAndFactText 覆盖策略解析与三模式事实文案。
func TestProductPolicyAndFactText(t *testing.T) {
	// 合法模式返回策略。
	if p := productPolicyFromProfile(&db.ProductProfile{MinPriceMode: "amount", MinPriceValue: 100}); p == nil || p.Mode != "amount" {
		t.Fatalf("amount 模式解析不符: %+v", p)
	}
	// 非法模式返回 nil。
	if p := productPolicyFromProfile(&db.ProductProfile{MinPriceMode: "weird"}); p != nil {
		t.Fatalf("非法模式应返回 nil: %+v", p)
	}
	// 三模式事实文案。
	cases := []struct {
		policy *productPricePolicy
		want   string
	}{
		{&productPricePolicy{Mode: "percent", Value: 20}, "最多优惠 20%"},
		{&productPricePolicy{Mode: "amount", Value: 100}, "最多优惠 100 分"},
		{&productPricePolicy{Mode: "fixed", Value: 550}, "最低成交价 5.50 元"},
		{&productPricePolicy{Mode: "weird"}, ""},
	}
	// tc 是当前文案用例。
	for _, tc := range cases {
		// got 是生成的策略事实文案；want 为空表示默认分支应返回空串。
		got := formatProductPolicyFact(tc.policy)
		if tc.want == "" {
			if got != "" {
				t.Fatalf("默认分支应返回空串: %q", got)
			}
			continue
		}
		if !strings.Contains(got, tc.want) {
			t.Fatalf("策略文案不符: got=%q 需包含 %q", got, tc.want)
		}
	}
}

// TestMinimumAllowedPriceFailsClosed 策略算出非正下限时必须回落原价，不能变成「无下限放行」。
func TestMinimumAllowedPriceFailsClosed(t *testing.T) {
	// fixed=0 属非法配置，但守卫本身也必须 fail-closed。
	policy := &productPricePolicy{Mode: "fixed", Value: 0}
	// got 是 fixed=0 时的下限。
	if got := minimumAllowedPrice(10, 10, 100, true, policy); got != 10 {
		t.Fatalf("非正下限应回落原价: got=%.2f", got)
	}
	// amount 大于售价时下限为负，同样回落原价。
	policy = &productPricePolicy{Mode: "amount", Value: 2000}
	// got 是 amount 超售价时的下限。
	if got := minimumAllowedPrice(10, 10, 100, true, policy); got != 10 {
		t.Fatalf("负下限应回落原价: got=%.2f", got)
	}
}
