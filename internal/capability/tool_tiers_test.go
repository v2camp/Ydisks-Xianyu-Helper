// tool_tiers_test.go 覆盖工具运营档位表的构造校验与危险等级表的双向对照。

package capability

import (
	"testing"
)

// TestPlatformToolTiersCoverage 验证档位表覆盖 130 个工具、分档数量正确、名称唯一。
func TestPlatformToolTiersCoverage(t *testing.T) {
	// table、err 是平台档位表及其构造错误。
	table, err := PlatformToolTiers()
	if err != nil {
		t.Fatalf("构造平台档位表失败: %v", err)
	}
	if table.Len() != 130 {
		t.Fatalf("档位表应覆盖 130 个工具，实际 %d", table.Len())
	}
	// expected 是各档位的预期数量，与 tool-trimming 清单一致。
	expected := map[ToolTier]int{TierCore: 66, TierOptional: 33, TierRestricted: 31}
	// counts 是实际分档计数。
	counts := map[ToolTier]int{}
	// risks、risksErr 是危险等级表，用于名称双向对照。
	risks, risksErr := PlatformToolRisks()
	if risksErr != nil {
		t.Fatalf("构造危险等级表失败: %v", risksErr)
	}
	// name 是危险等级表中的当前工具名。
	for _, name := range risks.Names() {
		// tier、ok 是档位命中结果；两表必须一一对应。
		tier, ok := table.Lookup(name)
		if !ok {
			t.Fatalf("危险等级表登记的工具 %s 未登记运营档位", name)
		}
		counts[tier]++
	}
	// Tier、want 是当前档位的预期数量。
	for tier, want := range expected {
		if counts[tier] != want {
			t.Fatalf("档位 %s 应有 %d 个工具，实际 %d", tier, want, counts[tier])
		}
	}
}

// TestToolTierTableRejectsInvalidSpecs 验证非法档位值与重名声明被拒绝。
func TestToolTierTableRejectsInvalidSpecs(t *testing.T) {
	// cases 是非法声明用例集合。
	cases := []struct {
		name  string
		specs []ToolTierSpec
	}{
		{name: "空名称", specs: []ToolTierSpec{{Name: "", Tier: TierCore}}},
		{name: "未知档位", specs: []ToolTierSpec{{Name: "x", Tier: ToolTier("unknown")}}},
		{name: "重复名称", specs: []ToolTierSpec{{Name: "x", Tier: TierCore}, {Name: "x", Tier: TierOptional}}},
	}
	// tc 是当前用例。
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// _, err 是构造结果；非法声明必须报错。
			if _, err := NewToolTierTable(tc.specs...); err == nil {
				t.Fatal("非法档位声明应构造失败")
			}
		})
	}
}

// TestToolTierTableNilLookup 验证 nil 表查询返回未登记。
func TestToolTierTableNilLookup(t *testing.T) {
	// table 是 nil 表；Lookup 必须安全返回未登记。
	var table *ToolTierTable
	// _, ok 是查询结果。
	if _, ok := table.Lookup("anything"); ok {
		t.Fatal("nil 档位表查询应返回未登记")
	}
	if table.Len() != 0 {
		t.Fatal("nil 档位表长度应为 0")
	}
}
