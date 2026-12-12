package adapter

import (
	"context"
	"errors"

	accountapp "xianyu-go/internal/application/account"
	marketapp "xianyu-go/internal/application/market"
	"xianyu-go/internal/db"
)

// MarketCredentialSource 把平台凭证服务映射为市场应用层的归属与凭证端口。
// 归属不成立时返回 owned=false，让应用层给出统一错误而不是泄露账号存在性。
type MarketCredentialSource struct {
	// service 是平台凭证只读服务。
	service *accountapp.PlatformCredentialService
}

// NewMarketCredentialSource 创建市场凭证适配器。
func NewMarketCredentialSource(service *accountapp.PlatformCredentialService) *MarketCredentialSource {
	return &MarketCredentialSource{service: service}
}

// LoadOwnedValue 读取归属与凭证；缺失或越权归一为 owned=false，空凭证保留 owned=true。
func (s *MarketCredentialSource) LoadOwnedValue(ctx context.Context, userID int64, cookieID string) (string, bool, error) {
	// value、err 是凭证与读取错误。
	value, err := s.service.LoadOwnedValue(ctx, userID, cookieID)
	switch {
	case err == nil:
		return value, true, nil
	case errors.Is(err, accountapp.ErrCredentialNotFound), errors.Is(err, accountapp.ErrForbidden):
		return "", false, nil
	case errors.Is(err, accountapp.ErrCredentialEmpty):
		return "", true, nil
	default:
		return "", false, err
	}
}

// MarketAccountOwnership 只查询账号归属，不读取或解密凭证。
type MarketAccountOwnership struct {
	// cookies 是账号仓储。
	cookies *db.Cookies
}

// NewMarketAccountOwnership 创建市场归属适配器。
func NewMarketAccountOwnership(cookies *db.Cookies) *MarketAccountOwnership {
	return &MarketAccountOwnership{cookies: cookies}
}

// OwnsAccount 判断账号是否属于指定用户。
func (s *MarketAccountOwnership) OwnsAccount(ctx context.Context, userID int64, cookieID string) (bool, error) {
	return s.cookies.Owns(ctx, cookieID, userID)
}

// 编译期确认凭证与归属适配器满足应用层端口。
var (
	_ marketapp.OwnedCredentialSource = (*MarketCredentialSource)(nil)
	_ marketapp.AccountOwnership      = (*MarketAccountOwnership)(nil)
)
