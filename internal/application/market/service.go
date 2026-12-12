package market

import (
	"context"
	"errors"
)

// ErrSourceAccountRequired 表示用户尚未绑定市场采集账号。
var ErrSourceAccountRequired = errors.New("尚未绑定市场采集账号")

// ErrSourceAccountNotOwned 表示绑定的采集账号不属于当前用户。
var ErrSourceAccountNotOwned = errors.New("市场采集账号不属于当前用户")

// ErrCredentialUnavailable 表示采集账号存在但凭证为空或不可读。
var ErrCredentialUnavailable = errors.New("市场采集账号凭证不可用")

// ErrDailyBudgetExceeded 表示当日采集请求预算已用尽。
var ErrDailyBudgetExceeded = errors.New("市场采集日预算已用尽")

// ErrMarketDisabled 表示用户关闭了市场采集总开关。
var ErrMarketDisabled = errors.New("市场采集已关闭")

// ErrMarketBlocked 表示市场采集仍处于熔断冷却期。
var ErrMarketBlocked = errors.New("市场采集处于熔断冷却期")

// ErrPlatformSessionExpired 表示采集账号会话已失效，必须由用户重新登录。
var ErrPlatformSessionExpired = errors.New("采集账号会话已失效")

// ErrRiskVerification 表示平台要求风控验证，继续请求会加重风险。
var ErrRiskVerification = errors.New("平台要求风控验证")

// Settings 是市场情报的用户级配置；字段语义与持久化模型一致。
type Settings struct {
	// UserID 是设置归属用户。
	UserID int64
	// SourceCookieID 是显式绑定的采集账号标识。
	SourceCookieID string
	// SourceSellerID 是采集账号对应的平台卖家标识。
	SourceSellerID string
	// Enabled 表示市场采集总开关。
	Enabled bool
	// DailyRequestDate 是日计数所属本地日期，格式 YYYY-MM-DD。
	DailyRequestDate string
	// DailyRequestCount 是当日已消耗请求数。
	DailyRequestCount int
	// DailyRequestBudget 是当日请求上限。
	DailyRequestBudget int
	// BlockedUntil 是熔断冷却截止时间，Unix 毫秒。
	BlockedUntil int64
	// BlockedReason 是熔断原因。
	BlockedReason string
	// DigestTime 是每日摘要时间，格式 HH:mm。
	DigestTime string
	// FeeRateBP 是平台服务费率，单位基点。
	FeeRateBP int64
	// RefundRateBP 是退款风险缓冲率，单位基点。
	RefundRateBP int64
	// BargainRateBP 是议价让利缓冲率，单位基点。
	BargainRateBP int64
	// TargetDiscountBP 是预估转售价折扣率，单位基点。
	TargetDiscountBP int64
	// CreatedAt 是首次写入时间，Unix 毫秒。
	CreatedAt int64
	// UpdatedAt 是最近写入时间，Unix 毫秒。
	UpdatedAt int64
}

// Listing 是市场商品的应用层模型；字段语义与持久化模型一致。
type Listing struct {
	// ID 是本地主键。
	ID int64
	// UserID 是商品归属用户。
	UserID int64
	// SourceCookieID 是采集账号标识。
	SourceCookieID string
	// ItemID 是平台商品标识。
	ItemID string
	// Title 是商品标题。
	Title string
	// PriceCents 是标价，单位分。
	PriceCents int64
	// CategoryID 是平台类目标识。
	CategoryID string
	// Region 是地区文本。
	Region string
	// SellerID 是平台卖家标识。
	SellerID string
	// SellerNick 是卖家昵称。
	SellerNick string
	// SellerKind 是卖家类型。
	SellerKind string
	// WantCount 是想要数。
	WantCount int
	// PublishedAt 是上架时间，Unix 毫秒。
	PublishedAt int64
	// FirstSeenAt 是首次发现时间，Unix 毫秒。
	FirstSeenAt int64
	// LastSeenAt 是最近观测时间，Unix 毫秒。
	LastSeenAt int64
	// Status 是商品状态。
	Status string
	// Fingerprint 是标题指纹。
	Fingerprint string
	// RiskFlagsJSON 是风险标记 JSON。
	RiskFlagsJSON string
	// DetailJSON 是裁剪后的详情 JSON。
	DetailJSON string
}

// Candidate 是选品候选的应用层模型；字段语义与持久化模型一致。
type Candidate struct {
	// ID 是本地主键。
	ID int64
	// UserID 是候选归属用户。
	UserID int64
	// ListingID 是关联商品主键。
	ListingID int64
	// ClusterKey 是同款簇键。
	ClusterKey string
	// ClusterMedianCents 是簇内价格中位数，单位分。
	ClusterMedianCents int64
	// ClusterSize 是簇内商品数。
	ClusterSize int
	// Score 是机会分。
	Score int
	// ScoreBreakdownJSON 是评分拆解 JSON。
	ScoreBreakdownJSON string
	// EstRevenueCents 是预估收入，单位分。
	EstRevenueCents int64
	// EstCostCents 是预估成本，单位分。
	EstCostCents int64
	// EstMarginCents 是预估毛利，单位分。
	EstMarginCents int64
	// EstROIBP 是预估 ROI，单位基点。
	EstROIBP int64
	// Status 是人工状态。
	Status string
	// Note 是备注。
	Note string
	// CreatedAt 是创建时间，Unix 毫秒。
	CreatedAt int64
	// UpdatedAt 是更新时间，Unix 毫秒。
	UpdatedAt int64
}

// CandidateFilter 是候选查询条件。
type CandidateFilter struct {
	// Status 为空表示不按状态过滤。
	Status string
	// MinScore 是最低机会分。
	MinScore int
	// Page 是页码，从 1 开始。
	Page int
	// PageSize 是每页条数。
	PageSize int
}

// CandidatePage 是候选分页结果。
type CandidatePage struct {
	// Total 是总条数。
	Total int
	// Page 是当前页码。
	Page int
	// PageSize 是页大小。
	PageSize int
	// Items 是当前页候选。
	Items []Candidate
}

// ScanRun 是一次采集运行的应用层模型。
type ScanRun struct {
	// ID 是运行主键。
	ID int64
	// UserID 是运行归属用户。
	UserID int64
	// SourceCookieID 是采集账号标识。
	SourceCookieID string
	// Kind 是运行类型。
	Kind string
	// Target 是目标描述。
	Target string
	// Status 是运行状态。
	Status string
	// ScannedCount 是处理条数。
	ScannedCount int
	// NewCount 是新增条数。
	NewCount int
	// CandidateCount 是候选条数。
	CandidateCount int
	// StopReason 是停止原因。
	StopReason string
	// ErrorKind 是错误分类。
	ErrorKind string
	// StartedAt 是开始时间，Unix 毫秒。
	StartedAt int64
	// FinishedAt 是结束时间，Unix 毫秒。
	FinishedAt int64
}

// DetailFacts 是拉取商品详情后得到的公开事实。
type DetailFacts struct {
	// ItemID 是平台商品标识。
	ItemID string
	// Title 是商品标题。
	Title string
	// Description 是商品描述。
	Description string
	// CategoryID 是平台类目标识。
	CategoryID string
	// SellerID 是平台卖家标识。
	SellerID string
	// PriceCents 是标价，单位分。
	PriceCents int64
}

// DetailSource 拉取指定商品的公开详情。
type DetailSource interface {
	// FetchDetail 用采集账号凭证读取商品详情；cookieValue 不得写入日志。
	FetchDetail(ctx context.Context, cookieValue, itemID string) (DetailFacts, error)
}

// OwnedCredentialSource 一次取回归属判定与采集账号凭证。
type OwnedCredentialSource interface {
	// LoadOwnedValue 返回凭证与归属标志；owned=false 表示账号不存在或不属于该用户。
	LoadOwnedValue(ctx context.Context, userID int64, cookieID string) (value string, owned bool, err error)
}

// SettingsRepository 是市场设置的读写端口。
type SettingsRepository interface {
	// Get 读取用户设置。
	Get(ctx context.Context, userID int64) (Settings, bool, error)
	// Upsert 写入用户设置。
	Upsert(ctx context.Context, settings Settings) error
	// IncrementDailyRequests 原子消耗当日请求额度。
	IncrementDailyRequests(ctx context.Context, userID int64, today string, delta, budget int) (int, bool, error)
}

// ListingRepository 是市场商品的读写端口。
type ListingRepository interface {
	// Upsert 写入或更新商品。
	Upsert(ctx context.Context, listing Listing) (int64, bool, error)
	// GetByItem 按业务键读取商品。
	GetByItem(ctx context.Context, userID int64, sourceCookieID, itemID string) (Listing, bool, error)
	// GetByID 按主键读取商品，用于候选视图回填标题与风险标记。
	GetByID(ctx context.Context, userID, id int64) (Listing, bool, error)
	// ListActive 读取在售商品。
	ListActive(ctx context.Context, userID int64, limit int) ([]Listing, error)
	// InsertSnapshot 追加快照。
	InsertSnapshot(ctx context.Context, listingID, observedAt, priceCents int64, wantCount int, status string) error
}

// CandidateRepository 是候选的读写端口。
type CandidateRepository interface {
	// Upsert 写入或重算候选。
	Upsert(ctx context.Context, candidate Candidate) (int64, error)
	// List 分页查询候选。
	List(ctx context.Context, userID int64, filter CandidateFilter) (CandidatePage, error)
	// Get 读取单条候选。
	Get(ctx context.Context, userID, id int64) (Candidate, error)
	// UpdateStatus 更新人工状态与备注。
	UpdateStatus(ctx context.Context, userID, id int64, status, note string) error
	// ListByCluster 读取同簇候选。
	ListByCluster(ctx context.Context, userID int64, clusterKey string) ([]Candidate, error)
}

// RunRepository 是扫描运行的读写端口。
type RunRepository interface {
	// Start 创建运行记录。
	Start(ctx context.Context, run ScanRun) (int64, error)
	// Finish 收口运行记录。
	Finish(ctx context.Context, id int64, status, stopReason, errorKind string, scannedCount, newCount, candidateCount int) error
	// List 读取最近运行记录。
	List(ctx context.Context, userID int64, limit int) ([]ScanRun, error)
}
