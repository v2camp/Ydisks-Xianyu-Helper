package adapter

import "xianyu-go/internal/db"

// MarketStores 汇总市场情报所需的持久化窄仓储，避免组合根逐个传递数据库句柄。
type MarketStores struct {
	// Settings 是市场设置仓储。
	Settings *db.MarketSettingsStore
	// Listings 是市场商品仓储。
	Listings *db.MarketListingStore
	// Candidates 是候选仓储。
	Candidates *db.MarketCandidateStore
	// Runs 是扫描运行仓储。
	Runs *db.MarketScanRunStore
	// Cookies 是账号仓储，仅用于只读归属校验。
	Cookies *db.Cookies
}

// NewMarketStores 用进程数据库构造市场仓储集合；store 为空时返回 nil。
func NewMarketStores(store *db.Store) *MarketStores {
	if store == nil {
		return nil
	}
	return &MarketStores{
		Settings:   db.NewMarketSettingsStore(store.DB, store.Dialect),
		Listings:   db.NewMarketListingStore(store.DB, store.Dialect),
		Candidates: db.NewMarketCandidateStore(store.DB, store.Dialect),
		Runs:       db.NewMarketScanRunStore(store.DB, store.Dialect),
		Cookies:    store.Cookies,
	}
}
