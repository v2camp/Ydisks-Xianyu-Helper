package engine

import (
	"testing"
)

// TestLiveGuardFacts 断言实时知识只在守卫需要的四个维度上透传。
func TestLiveGuardFacts(t *testing.T) {
	// live 是带完整渠道与事实的实时知识。
	live := liveKnowledge{
		DeliverySource:   DeliverySourceCard,
		DeliveryChannels: []string{"百度网盘"},
		ItemFacts:        []string{"34集"},
		ShippingFact:     "平台标注运费信息：包邮。",
		CatalogLines:     []string{"- 不该进入守卫的商品"},
	}
	// facts 是裁剪后的守卫事实。
	facts := liveGuardFacts(live)
	if facts.DeliverySource != DeliverySourceCard || len(facts.DeliveryChannels) != 1 || len(facts.ItemFacts) != 1 {
		t.Fatalf("事实裁剪不完整: %+v", facts)
	}
	if facts.ShippingFact == "" {
		t.Fatalf("运费事实丢失: %+v", facts)
	}
}
