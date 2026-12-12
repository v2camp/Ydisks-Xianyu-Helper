package market

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
)

// ErrCandidateListingMissing 表示候选关联的商品记录不存在，属于数据不一致。
var ErrCandidateListingMissing = errors.New("候选关联商品不存在")

// ErrCandidateNotFound 表示候选不存在或不属于当前用户。
var ErrCandidateNotFound = errors.New("候选不存在")

// ErrInvalidCandidateStatus 表示人工状态不在白名单内。
var ErrInvalidCandidateStatus = errors.New("候选状态无效")

// validCandidateStatuses 是允许的人工状态白名单。
var validCandidateStatuses = map[string]struct{}{
	"new": {}, "starred": {}, "ignored": {}, "purchased": {},
}

// CandidateView 是候选的对外视图，合并商品事实与评分拆解。
type CandidateView struct {
	// ID 是候选主键。
	ID int64
	// ListingID 是关联商品主键。
	ListingID int64
	// ItemID 是平台商品标识。
	ItemID string
	// Title 是商品标题。
	Title string
	// PriceCents 是商品标价，单位分。
	PriceCents int64
	// MarketMedianCents 是同款市场中位价，单位分。
	MarketMedianCents int64
	// ClusterSize 是同款簇内商品数，小于 3 表示样本不足。
	ClusterSize int
	// Score 是机会分。
	Score int
	// ScoreBreakdown 是评分拆解。
	ScoreBreakdown ScoreBreakdown
	// EstRevenueCents 是预估收入，单位分。
	EstRevenueCents int64
	// EstCostCents 是预估成本，单位分。
	EstCostCents int64
	// EstMarginCents 是预估毛利，单位分。
	EstMarginCents int64
	// EstROIBP 是预估 ROI，单位基点。
	EstROIBP int64
	// RiskFlags 是风险标记。
	RiskFlags []RiskFlag
	// Status 是人工状态。
	Status string
	// Note 是备注。
	Note string
	// UpdatedAt 是最近更新时间，Unix 毫秒。
	UpdatedAt int64
}

// CandidateDetail 是候选详情与同簇对比。
type CandidateDetail struct {
	// Candidate 是当前候选。
	Candidate CandidateView
	// Peers 是同一簇内的其他候选。
	Peers []CandidateView
}

// CandidatePageView 是候选分页视图。
type CandidatePageView struct {
	// Total 是总条数。
	Total int
	// Page 是当前页码。
	Page int
	// PageSize 是页大小。
	PageSize int
	// Items 是当前页候选。
	Items []CandidateView
}

// CandidateService 编排候选查询、详情与人工状态更新。
type CandidateService struct {
	// candidates 是候选端口。
	candidates CandidateRepository
	// listings 是商品端口，用于回填标题与风险标记。
	listings ListingRepository
}

// NewCandidateService 构造候选服务并校验必需端口。
func NewCandidateService(candidates CandidateRepository, listings ListingRepository) (*CandidateService, error) {
	if candidates == nil || listings == nil {
		return nil, errors.New("候选服务缺少必需端口")
	}
	return &CandidateService{candidates: candidates, listings: listings}, nil
}

// List 分页查询候选，并把拆解 JSON 与商品事实映射为视图。
func (s *CandidateService) List(ctx context.Context, userID int64, filter CandidateFilter) (CandidatePageView, error) {
	// 归一化分页参数，避免非法输入穿透到仓储。
	if filter.Page < 1 {
		filter.Page = 1
	}
	if filter.PageSize <= 0 {
		filter.PageSize = 20
	}
	if filter.PageSize > 200 {
		filter.PageSize = 200
	}
	// page、err 是仓储分页结果。
	page, err := s.candidates.List(ctx, userID, filter)
	if err != nil {
		return CandidatePageView{}, err
	}
	// items 是映射后的视图。
	items := make([]CandidateView, 0, len(page.Items))
	// candidate 是当前遍历到的候选记录。
	for _, candidate := range page.Items {
		// view、viewErr 是单条视图与映射错误。
		view, viewErr := s.toView(ctx, userID, candidate)
		if viewErr != nil {
			return CandidatePageView{}, viewErr
		}
		items = append(items, view)
	}
	// 分页元信息以服务归一化后的请求为准，避免仓储替身或实现未回填时出现 0/0。
	return CandidatePageView{Total: page.Total, Page: filter.Page, PageSize: filter.PageSize, Items: items}, nil
}

// Get 读取候选详情并返回同簇对比。
func (s *CandidateService) Get(ctx context.Context, userID, id int64) (CandidateDetail, error) {
	// candidate、err 是候选记录。
	candidate, err := s.candidates.Get(ctx, userID, id)
	if err != nil {
		return CandidateDetail{}, err
	}
	// view、viewErr 是当前候选视图。
	view, viewErr := s.toView(ctx, userID, candidate)
	if viewErr != nil {
		return CandidateDetail{}, viewErr
	}
	// peers、peerErr 是同簇候选。
	peers, peerErr := s.candidates.ListByCluster(ctx, userID, candidate.ClusterKey)
	if peerErr != nil {
		return CandidateDetail{}, peerErr
	}
	// peerViews 是排除自身后的同簇视图。
	peerViews := make([]CandidateView, 0, len(peers))
	// peer 是当前遍历到的同簇候选记录。
	for _, peer := range peers {
		if peer.ID == candidate.ID {
			continue
		}
		// peerView、peerViewErr 是单条同簇视图。
		peerView, peerViewErr := s.toView(ctx, userID, peer)
		if peerViewErr != nil {
			return CandidateDetail{}, peerViewErr
		}
		peerViews = append(peerViews, peerView)
	}
	return CandidateDetail{Candidate: view, Peers: peerViews}, nil
}

// UpdateStatus 更新候选人工状态与备注；未知状态直接拒绝。
func (s *CandidateService) UpdateStatus(ctx context.Context, userID, id int64, status, note string) error {
	if // ok 表示状态是否在白名单内。
	_, ok := validCandidateStatuses[status]; !ok {
		return ErrInvalidCandidateStatus
	}
	return s.candidates.UpdateStatus(ctx, userID, id, status, note)
}

// toView 把候选记录与商品事实合并为视图。
func (s *CandidateService) toView(ctx context.Context, userID int64, candidate Candidate) (CandidateView, error) {
	// breakdown 是解析后的评分拆解；损坏数据必须报错而不是静默归零。
	var breakdown ScoreBreakdown
	// err 是评分拆解 JSON 的解析失败原因。
	if err := json.Unmarshal([]byte(candidate.ScoreBreakdownJSON), &breakdown); err != nil {
		return CandidateView{}, fmt.Errorf("候选评分拆解损坏: %w", err)
	}
	// listing、found、err 是候选关联的商品。
	listing, found, err := s.listings.GetByID(ctx, userID, candidate.ListingID)
	if err != nil {
		return CandidateView{}, err
	}
	if !found {
		return CandidateView{}, ErrCandidateListingMissing
	}
	return CandidateView{
		ID: candidate.ID, ListingID: candidate.ListingID,
		ItemID: listing.ItemID, Title: listing.Title, PriceCents: listing.PriceCents,
		MarketMedianCents: candidate.ClusterMedianCents, ClusterSize: candidate.ClusterSize, Score: candidate.Score,
		ScoreBreakdown: breakdown, EstRevenueCents: candidate.EstRevenueCents,
		EstCostCents: candidate.EstCostCents, EstMarginCents: candidate.EstMarginCents,
		EstROIBP: candidate.EstROIBP, RiskFlags: decodeRiskFlags(listing.RiskFlagsJSON),
		Status: candidate.Status, Note: candidate.Note, UpdatedAt: candidate.UpdatedAt,
	}, nil
}
