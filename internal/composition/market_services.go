package composition

import (
	"fmt"

	"xianyu-go/internal/adapter"
	accountapp "xianyu-go/internal/application/account"
	marketapp "xianyu-go/internal/application/market"
)

// marketServiceSet 汇总市场情报的四个应用用例；未装配市场仓储时全部为 nil。
type marketServiceSet struct {
	// importService 是人工链接导入用例。
	importService *marketapp.ImportService
	// refreshService 是过期商品刷新用例。
	refreshService *marketapp.RefreshService
	// candidateService 是候选查询与人工状态用例。
	candidateService *marketapp.CandidateService
	// settingsService 是市场设置读写用例。
	settingsService *marketapp.SettingsService
}

// newMarketServiceSet 按需构造市场情报用例；市场仓储是必需依赖，缺失时启动期报错。
// 四个窄适配器分别实现设置、商品、候选与运行端口，避免同名方法冲突。
func newMarketServiceSet(dependencies Dependencies, platformCredentials *accountapp.PlatformCredentialService) (marketServiceSet, error) {
	if dependencies.MarketStores == nil {
		return marketServiceSet{}, fmt.Errorf("市场情报仓储未装配")
	}
	// marketSettingsRepo 是设置端口适配器。
	marketSettingsRepo := adapter.NewMarketSettingsRepository(dependencies.MarketStores.Settings)
	// marketListingRepo 是商品端口适配器。
	marketListingRepo := adapter.NewMarketListingRepository(dependencies.MarketStores.Listings)
	// marketCandidateRepo 是候选端口适配器。
	marketCandidateRepo := adapter.NewMarketCandidateRepository(dependencies.MarketStores.Candidates)
	// marketRunRepo 是运行记录端口适配器。
	marketRunRepo := adapter.NewMarketRunRepository(dependencies.MarketStores.Runs)
	// services 是逐步装配的用例集合。
	var services marketServiceSet
	// serviceErr 保存市场用例装配失败原因。
	var serviceErr error
	services.importService, serviceErr = marketapp.NewImportService(marketSettingsRepo, marketListingRepo, marketCandidateRepo, marketRunRepo,
		adapter.NewMarketDetailSource(func() any { return dependencies.MTopClient() }),
		adapter.NewMarketCredentialSource(platformCredentials))
	if serviceErr != nil {
		return marketServiceSet{}, fmt.Errorf("构造市场导入服务失败: %w", serviceErr)
	}
	services.refreshService, serviceErr = marketapp.NewRefreshService(marketSettingsRepo, marketListingRepo, marketCandidateRepo, marketRunRepo,
		adapter.NewMarketDetailSource(func() any { return dependencies.MTopClient() }),
		adapter.NewMarketCredentialSource(platformCredentials))
	if serviceErr != nil {
		return marketServiceSet{}, fmt.Errorf("构造市场刷新服务失败: %w", serviceErr)
	}
	services.candidateService, serviceErr = marketapp.NewCandidateService(marketCandidateRepo, marketListingRepo)
	if serviceErr != nil {
		return marketServiceSet{}, fmt.Errorf("构造市场候选服务失败: %w", serviceErr)
	}
	services.settingsService, serviceErr = marketapp.NewSettingsService(marketSettingsRepo, adapter.NewMarketAccountOwnership(dependencies.MarketStores.Cookies))
	if serviceErr != nil {
		return marketServiceSet{}, fmt.Errorf("构造市场设置服务失败: %w", serviceErr)
	}
	return services, nil
}
