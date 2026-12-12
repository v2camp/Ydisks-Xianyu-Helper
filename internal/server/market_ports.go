package server

import (
	"context"

	marketapp "xianyu-go/internal/application/market"
)

// MarketImportPort 定义市场链接导入与扫描运行查询能力。
type MarketImportPort interface {
	// ImportLinks 导入一批商品链接，返回与输入顺序一致的逐条结果。
	ImportLinks(context.Context, int64, []string) (marketapp.ImportResult, error)
	// ListScanRuns 返回当前用户最近的扫描运行记录。
	ListScanRuns(context.Context, int64, int) ([]marketapp.ScanRun, error)
}

// MarketRefreshPort 定义市场过期商品刷新能力。
type MarketRefreshPort interface {
	// RefreshStale 刷新超过刷新窗口未观测的商品，limit 为单轮上限。
	RefreshStale(context.Context, int64, int) (marketapp.RefreshResult, error)
}

// MarketCandidatesPort 定义市场候选查询与人工状态更新能力。
type MarketCandidatesPort interface {
	// List 分页查询候选，分页参数由服务归一化。
	List(context.Context, int64, marketapp.CandidateFilter) (marketapp.CandidatePageView, error)
	// Get 读取候选详情与同簇对比。
	Get(context.Context, int64, int64) (marketapp.CandidateDetail, error)
	// UpdateStatus 更新候选人工状态与备注。
	UpdateStatus(context.Context, int64, int64, string, string) error
}

// MarketSettingsPort 定义市场设置的读取与保存能力。
// 它不暴露凭证；采集账号只以归属校验通过的账号标识出现。
type MarketSettingsPort interface {
	// Get 读取当前用户设置，无记录时返回默认值。
	Get(context.Context, int64) (marketapp.Settings, error)
	// Update 保存当前用户设置，采集账号非空时先做归属校验。
	Update(context.Context, int64, marketapp.Settings) (marketapp.Settings, error)
}

// marketImportApplication 返回市场链接导入与运行记录用例。
func (server *Server) marketImportApplication() MarketImportPort {
	return server.applicationServiceSet().marketImport
}

// marketRefreshApplication 返回市场过期商品刷新用例。
func (server *Server) marketRefreshApplication() MarketRefreshPort {
	return server.applicationServiceSet().marketRefresh
}

// marketCandidatesApplication 返回市场候选查询用例。
func (server *Server) marketCandidatesApplication() MarketCandidatesPort {
	return server.applicationServiceSet().marketCandidates
}

// marketSettingsApplication 返回市场设置用例。
func (server *Server) marketSettingsApplication() MarketSettingsPort {
	return server.applicationServiceSet().marketSettings
}
