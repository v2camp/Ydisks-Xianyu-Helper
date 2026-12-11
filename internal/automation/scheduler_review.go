package automation

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"xianyu-go/internal/db"
)

// reviewRequestRuleDue 封装review请求规则Due业务协调。
func reviewRequestRuleDue(order db.Order, rule db.AutomationRule) bool {
	return reviewRequestRuleDueAt(order, rule, time.Now())
}

// reviewRequestRuleDueAt 用指定时刻判断求评价规则是否到期，便于测试静默窗口。
// 落在静默窗口内一律视为未到期，窗口结束后由下一轮扫描自然补发。
func reviewRequestRuleDueAt(order db.Order, rule db.AutomationRule, now time.Time) bool {
	// cfg 用于本次流程后续判断的cfg
	cfg := parseReviewRuleConfig(rule.ConfigJSON)
	if reviewQuietAt(cfg, now) {
		return false
	}
	// shipBase 是账龄判定的发货基点；缺发货时间时回退更新时间与创建时间，与等待时长口径一致。
	shipBase := parseDBTime(firstNonEmpty(order.ShippedAt, order.UpdatedAt, order.CreatedAt))
	if cfg.MaxAgeDays > 0 && !shipBase.IsZero() &&
		now.Sub(shipBase) > time.Duration(cfg.MaxAgeDays)*24*time.Hour {
		return false
	}
	if cfg.MaxAttempts > 0 && order.ReviewRequestCount >= cfg.MaxAttempts {
		return false
	}
	// baseRaw 用于本次流程后续判断的base原始
	baseRaw := firstNonEmpty(order.ShippedAt, order.UpdatedAt, order.CreatedAt)
	// waitHours 用于本次流程后续判断的waitHours
	waitHours := cfg.AfterShippedHours
	if order.ReviewRequestCount > 0 && strings.TrimSpace(order.LastReviewRequestAt) != "" {
		baseRaw = order.LastReviewRequestAt
		waitHours = cfg.RepeatIntervalHours
	}
	// base 用于本次流程后续判断的base
	base := parseDBTime(baseRaw)
	if base.IsZero() {
		return false
	}
	// 用传入时刻而不是真实时钟做差值，保证测试可以固定时间点验证静默窗口。
	return now.Sub(base) >= time.Duration(waitHours)*time.Hour
}

// reviewRuleConfig 用于本次流程后续判断的review规则配置
type reviewRuleConfig struct {
	AfterShippedHours   int
	RepeatIntervalHours int
	MaxAttempts         int
	// QuietStartHour 是静默窗口起始小时，含该整点。
	QuietStartHour int
	// QuietEndHour 是静默窗口结束小时，不含该整点；与起始小时相等表示不启用静默。
	QuietEndHour int
	// MaxAgeDays 是允许催评的最大发货账龄（天）；非正值表示不限制。
	MaxAgeDays int
}

// reviewQuietAt 判断给定时刻是否落在规则配置的静默窗口内。
// 窗口按业务时区整点计算：起始小于结束为同日窗口，起始大于结束表示跨零点。
func reviewQuietAt(cfg reviewRuleConfig, now time.Time) bool {
	// start、end 是静默窗口的起止整点。
	start, end := cfg.QuietStartHour, cfg.QuietEndHour
	if start == end {
		return false
	}
	// hour 是当前时刻在业务时区的小时数。
	hour := now.In(reviewQuietLocation).Hour()
	if start < end {
		return hour >= start && hour < end
	}
	return hour >= start || hour < end
}

// parseReviewRuleConfig 封装parseReview规则配置业务协调。
func parseReviewRuleConfig(raw string) reviewRuleConfig {
	// cfg 用于本次流程后续判断的cfg
	cfg := reviewRuleConfig{AfterShippedHours: 72, RepeatIntervalHours: 24, MaxAttempts: 1,
		QuietStartHour: defaultReviewQuietStartHour, QuietEndHour: defaultReviewQuietEndHour,
		MaxAgeDays: defaultReviewMaxAgeDays}
	if strings.TrimSpace(raw) == "" {
		return cfg
	}
	// m 用于本次流程后续判断的m
	var m map[string]any
	if json.Unmarshal([]byte(raw), &m) != nil {
		return cfg
	}
	if // v 用于本次流程后续判断的v
	v := intFromAny(m["after_shipped_hours"]); v > 0 {
		cfg.AfterShippedHours = v
	}
	if // v 用于本次流程后续判断的v
	v := intFromAny(m["first_delay_hours"]); v > 0 {
		cfg.AfterShippedHours = v
	}
	if // v 用于本次流程后续判断的v
	v := intFromAny(m["repeat_interval_hours"]); v > 0 {
		cfg.RepeatIntervalHours = v
	}
	if // v 用于本次流程后续判断的v
	v := intFromAny(m["max_attempts"]); v > 0 {
		cfg.MaxAttempts = v
	}
	// 静默窗口只在显式配置了键时覆盖默认值，允许运营把窗口改成 0 点起或关闭。
	// q、ok 是配置原文与键是否存在。
	if q, ok := m["quiet_start_hour"]; ok {
		// v 是解析后的起始小时。
		if v := intFromAny(q); v >= 0 && v <= 23 {
			cfg.QuietStartHour = v
		}
	}
	// q、ok 是结束小时的配置原文与键是否存在。
	if q, ok := m["quiet_end_hour"]; ok {
		// v 是解析后的结束小时。
		if v := intFromAny(q); v >= 0 && v <= 23 {
			cfg.QuietEndHour = v
		}
	}
	// 账龄上限显式配置时生效；配 0 表示不限制，必须能覆盖默认的 7 天。
	if q, ok := m["max_age_days"]; ok {
		// v 是解析后的账龄天数，允许 0 表示不限制。
		if v := intFromAny(q); v >= 0 {
			cfg.MaxAgeDays = v
		}
	}
	return cfg
}

// intFromAny 封装intFromAny业务协调。
func intFromAny(v any) int {
	switch // x 用于本次流程后续判断的x
	x := v.(type) {
	case float64:
		return int(x)
	case int:
		return x
	case string:
		// n 用于本次流程后续判断的n
		n, _ := strconv.Atoi(strings.TrimSpace(x))
		return n
	default:
		return 0
	}
}

// parseDBTime 封装parseDB时间业务协调。
func parseDBTime(s string) time.Time {
	// layout 表示当前遍历过程中的layout
	for _, layout := range []string{
		time.RFC3339Nano,
		"2006-01-02 15:04:05.999999999Z07:00", // Postgres TEXT(CURRENT_TIMESTAMP)
		"2006-01-02 15:04:05.999999999Z07",
		"2006-01-02 15:04:05Z07:00",
		"2006-01-02 15:04:05Z07",
		"2006-01-02 15:04:05", // SQLite/PostgreSQL 历史值；按既有 UTC 约定解释
	} {
		if // t、err 用于本次流程后续判断的t、err
		t, err := time.ParseInLocation(layout, strings.TrimSpace(s), time.UTC); err == nil {
			return t
		}
	}
	return time.Time{}
}
