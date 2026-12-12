package market

import (
	"strings"
	"unicode/utf8"
)

// RiskFlag 是候选商品的风险标记编码。
type RiskFlag string

const (
	// RiskCopyrightSuspected 表示标题或描述命中疑似侵权关键词。
	RiskCopyrightSuspected RiskFlag = "copyright_suspected"
	// RiskOffsiteContact 表示文本出现站外联系方式引导。
	RiskOffsiteContact RiskFlag = "offsite_contact"
	// RiskLowPriceBait 表示标价低于低价诱导阈值。
	RiskLowPriceBait RiskFlag = "low_price_bait"
	// RiskCategoryMismatch 表示类目疑似错放，由调用方判断后传入。
	RiskCategoryMismatch RiskFlag = "category_mismatch"
	// RiskNewSeller 表示卖家为新号，由调用方判断后传入。
	RiskNewSeller RiskFlag = "new_seller"
	// RiskMissingDescription 表示描述过短，信息不足。
	RiskMissingDescription RiskFlag = "missing_description"
)

// riskPenaltyWeights 是各风险标记的扣分权重。
var riskPenaltyWeights = map[RiskFlag]int{
	RiskCopyrightSuspected: 30,
	RiskOffsiteContact:     30,
	RiskLowPriceBait:       10,
	RiskCategoryMismatch:   10,
	RiskNewSeller:          5,
	RiskMissingDescription: 5,
}

// copyrightKeywords 是疑似侵权关键词，命中即提示人工核实授权。
var copyrightKeywords = []string{"影视", "课程", "破解", "账号共享", "永久会员"}

// offsiteKeywords 是站外引导关键词，统一按小写匹配。
var offsiteKeywords = []string{"微信", "qq", "加v", "支付宝"}

// lowPriceBaitThresholdCents 是低价诱导判定阈值，单位分。
const lowPriceBaitThresholdCents = 990

// shortDescriptionRunes 是描述过短的字符数阈值。
const shortDescriptionRunes = 20

// DetectRiskFlags 根据标题、描述与标价识别文本类风险；类目错放与卖家新号由调用方补充。
func DetectRiskFlags(title, description string, priceCents int64) []RiskFlag {
	// text 是用于关键词匹配的小写合并文本。
	text := strings.ToLower(title + " " + description)
	// flags 是识别结果，按固定顺序返回。
	flags := make([]RiskFlag, 0, 4)
	if containsAnyKeyword(text, copyrightKeywords) {
		flags = append(flags, RiskCopyrightSuspected)
	}
	if containsAnyKeyword(text, offsiteKeywords) {
		flags = append(flags, RiskOffsiteContact)
	}
	if priceCents > 0 && priceCents < lowPriceBaitThresholdCents {
		flags = append(flags, RiskLowPriceBait)
	}
	if utf8.RuneCountInString(strings.Join(strings.Fields(description), "")) < shortDescriptionRunes {
		flags = append(flags, RiskMissingDescription)
	}
	return flags
}

// containsAnyKeyword 判断文本是否包含任一关键词。
func containsAnyKeyword(text string, keywords []string) bool {
	// keyword 是当前参与匹配的风险关键词。
	for _, keyword := range keywords {
		if strings.Contains(text, keyword) {
			return true
		}
	}
	return false
}

// riskPenaltyOf 返回单个风险标记的扣分；未登记的标记不扣分。
func riskPenaltyOf(flag RiskFlag) int {
	return riskPenaltyWeights[flag]
}
