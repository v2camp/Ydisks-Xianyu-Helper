package market

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// ErrInvalidSettings 表示市场设置参数越界或格式非法。
var ErrInvalidSettings = errors.New("市场设置参数无效")

// digestTimePattern 是每日摘要时间的 HH:mm 格式校验。
var digestTimePattern = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)

// AccountOwnership 只判断账号归属，不读取凭证。
type AccountOwnership interface {
	// OwnsAccount 判断 cookieID 是否属于 userID。
	OwnsAccount(ctx context.Context, userID int64, cookieID string) (bool, error)
}

// SettingsService 编排市场设置的读取与保存。
type SettingsService struct {
	// settings 是设置端口。
	settings SettingsRepository
	// ownership 是归属校验端口。
	ownership AccountOwnership
}

// NewSettingsService 构建设置服务并校验必需端口。
func NewSettingsService(settings SettingsRepository, ownership AccountOwnership) (*SettingsService, error) {
	if settings == nil || ownership == nil {
		return nil, errors.New("设置服务缺少必需端口")
	}
	return &SettingsService{settings: settings, ownership: ownership}, nil
}

// Get 读取用户设置；无记录时返回启用状态下的默认值。
func (s *SettingsService) Get(ctx context.Context, userID int64) (Settings, error) {
	// settings、found、err 是读取结果。
	settings, found, err := s.settings.Get(ctx, userID)
	if err != nil {
		return Settings{}, err
	}
	if !found {
		return defaultSettings(userID), nil
	}
	settings.UserID = userID
	return withSettingsDefaults(settings), nil
}

// Update 合并并保存用户设置。
// 采集账号非空时必须通过归属校验；留空表示沿用原账号。
func (s *SettingsService) Update(ctx context.Context, userID int64, input Settings) (Settings, error) {
	// existing、found、err 是当前设置。
	existing, found, err := s.settings.Get(ctx, userID)
	if err != nil {
		return Settings{}, err
	}
	// 归属校验先于范围校验，保证越权账号得到明确错误。
	if strings.TrimSpace(input.SourceCookieID) != "" {
		// owned、ownErr 是采集账号的归属判断结果与查询失败原因。
		owned, ownErr := s.ownership.OwnsAccount(ctx, userID, input.SourceCookieID)
		if ownErr != nil {
			return Settings{}, ownErr
		}
		if !owned {
			return Settings{}, ErrSourceAccountNotOwned
		}
	}
	// merged 是合并后的设置，以现有值为基准。
	merged := defaultSettings(userID)
	if found {
		merged = withSettingsDefaults(existing)
		merged.UserID = userID
	}
	if input.SourceCookieID != "" {
		merged.SourceCookieID = input.SourceCookieID
		// 账号变更后卖家标识未知，必须清空避免沿用旧归属。
		merged.SourceSellerID = ""
	}
	if input.FeeRateBP != 0 {
		merged.FeeRateBP = input.FeeRateBP
	}
	if input.RefundRateBP != 0 {
		merged.RefundRateBP = input.RefundRateBP
	}
	if input.BargainRateBP != 0 {
		merged.BargainRateBP = input.BargainRateBP
	}
	if input.TargetDiscountBP != 0 {
		merged.TargetDiscountBP = input.TargetDiscountBP
	}
	// 日预算是必填项，0 视为非法而不是沿用旧值。
	merged.DailyRequestBudget = input.DailyRequestBudget
	if input.DigestTime != "" {
		merged.DigestTime = input.DigestTime
	}
	merged.Enabled = input.Enabled
	if // validateErr 是参数校验错误。
	validateErr := validateSettings(merged); validateErr != nil {
		return Settings{}, validateErr
	}
	// err 是保存合并后设置失败的原因。
	if err := s.settings.Upsert(ctx, merged); err != nil {
		return Settings{}, err
	}
	return merged, nil
}

// defaultSettings 返回某个用户的默认市场设置。
func defaultSettings(userID int64) Settings {
	return Settings{
		UserID: userID, Enabled: true, FeeRateBP: 160, RefundRateBP: 500,
		BargainRateBP: 800, TargetDiscountBP: 9500, DailyRequestBudget: 200,
		DigestTime: "09:00",
	}
}

// withSettingsDefaults 为零值字段补齐默认值，不覆盖显式配置。
func withSettingsDefaults(settings Settings) Settings {
	// defaults 是字段兜底值。
	defaults := defaultSettings(settings.UserID)
	if settings.FeeRateBP <= 0 {
		settings.FeeRateBP = defaults.FeeRateBP
	}
	if settings.RefundRateBP <= 0 {
		settings.RefundRateBP = defaults.RefundRateBP
	}
	if settings.BargainRateBP <= 0 {
		settings.BargainRateBP = defaults.BargainRateBP
	}
	if settings.TargetDiscountBP <= 0 {
		settings.TargetDiscountBP = defaults.TargetDiscountBP
	}
	if settings.DailyRequestBudget <= 0 {
		settings.DailyRequestBudget = defaults.DailyRequestBudget
	}
	if settings.DigestTime == "" {
		settings.DigestTime = defaults.DigestTime
	}
	return settings
}

// validateSettings 校验费率、折扣、预算与摘要时间范围。
func validateSettings(settings Settings) error {
	if settings.FeeRateBP < 0 || settings.FeeRateBP > 3000 {
		return fmt.Errorf("%w: 服务费率必须在 0 到 3000 基点之间", ErrInvalidSettings)
	}
	if settings.RefundRateBP < 0 || settings.RefundRateBP > 5000 {
		return fmt.Errorf("%w: 退款缓冲率必须在 0 到 5000 基点之间", ErrInvalidSettings)
	}
	if settings.BargainRateBP < 0 || settings.BargainRateBP > 5000 {
		return fmt.Errorf("%w: 议价缓冲率必须在 0 到 5000 基点之间", ErrInvalidSettings)
	}
	if settings.TargetDiscountBP < 5000 || settings.TargetDiscountBP > 10000 {
		return fmt.Errorf("%w: 转售折扣率必须在 5000 到 10000 基点之间", ErrInvalidSettings)
	}
	if settings.DailyRequestBudget < 1 || settings.DailyRequestBudget > 2000 {
		return fmt.Errorf("%w: 日请求预算必须在 1 到 2000 之间", ErrInvalidSettings)
	}
	if !digestTimePattern.MatchString(settings.DigestTime) {
		return fmt.Errorf("%w: 摘要时间必须为 HH:mm 格式", ErrInvalidSettings)
	}
	return nil
}
