package quality

import (
	"strings"
	"testing"
)

// TestSanitizeProposalRemovesCaseSpecific 断言个案表述被整句剔除并给出说明。
func TestSanitizeProposalRemovesCaseSpecific(t *testing.T) {
	// text 混入订单号、个案让利与人名。
	text := "发货时效 48 小时。张三要退款。订单12345 已处理。仅此一次给你便宜 5 元。支持七天无理由。"
	// cleaned、removals 是清洗结果与说明。
	cleaned, removals := SanitizeProposal(text)
	if len(removals) != 3 {
		t.Fatalf("应移除三个分句，实际 %d: %v", len(removals), removals)
	}
	// leaked 是必须已被剔除的片段。
	for _, leaked := range []string{"张三", "订单12345", "仅此一次", "便宜 5 元"} {
		if strings.Contains(cleaned, leaked) {
			t.Fatalf("清洗后仍含个案信息 %q: %s", leaked, cleaned)
		}
	}
	if !strings.Contains(cleaned, "发货时效 48 小时") || !strings.Contains(cleaned, "支持七天无理由") {
		t.Fatalf("通用政策不应被删除: %s", cleaned)
	}
	// 说明必须可读，含原因与原文片段。
	joined := strings.Join(removals, "|")
	if !strings.Contains(joined, "订单号") || !strings.Contains(joined, "人名") {
		t.Fatalf("说明缺少原因: %v", removals)
	}
}

// TestSanitizeProposalKeepsGeneralPolicy 断言纯通用政策原样保留且无移除说明。
func TestSanitizeProposalKeepsGeneralPolicy(t *testing.T) {
	// text 是纯通用政策。
	text := "发货时效 48 小时。支持七天无理由退货。仅支持自提，不发快递。"
	// cleaned、removals 是清洗结果与说明。
	cleaned, removals := SanitizeProposal(text)
	if len(removals) != 0 {
		t.Fatalf("不应有移除项: %v", removals)
	}
	if cleaned != text {
		t.Fatalf("通用政策应原样保留: got=%q want=%q", cleaned, text)
	}
}

// TestSanitizeProposalEmpty 断言空输入返回空串与 nil 说明。
func TestSanitizeProposalEmpty(t *testing.T) {
	// cleaned、removals 是清洗结果与说明。
	cleaned, removals := SanitizeProposal("   ")
	if cleaned != "" || removals != nil {
		t.Fatalf("空输入应返回空结果: %q %v", cleaned, removals)
	}
}

// TestSanitizeProposalRemovesTitledNames 断言带称谓的人名命中也剔除。
func TestSanitizeProposalRemovesTitledNames(t *testing.T) {
	// cleaned、removals 是清洗结果与说明。
	cleaned, removals := SanitizeProposal("王先生要的版本已发。发货时效 48 小时。")
	if len(removals) != 1 || strings.Contains(cleaned, "王先生") {
		t.Fatalf("带称谓人名应剔除: %q %v", cleaned, removals)
	}
}
