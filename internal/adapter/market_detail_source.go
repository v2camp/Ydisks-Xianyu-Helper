package adapter

import (
	"context"
	"errors"
	"fmt"

	marketapp "xianyu-go/internal/application/market"
	"xianyu-go/internal/money"
	"xianyu-go/internal/xianyu/mtop"
)

// MarketItemDetailClient 是市场详情适配器消费的最小商品详情能力。
type MarketItemDetailClient interface {
	// FetchItemDetailSnapshot 读取单件商品详情；cookies 仅用于请求认证。
	FetchItemDetailSnapshot(ctx context.Context, cookies, itemID string) (mtop.ItemDetailSnapshot, error)
}

// MarketDetailSource 把平台商品详情快照映射为市场应用层的公开事实。
type MarketDetailSource struct {
	// provider 返回平台客户端；调用期断言是否为详情能力，避免装配期因替身缺少能力而失败。
	provider func() any
}

// NewMarketDetailSource 创建市场详情适配器。
func NewMarketDetailSource(provider func() any) *MarketDetailSource {
	return &MarketDetailSource{provider: provider}
}

// FetchDetail 读取商品详情并换算价格；价格非法时返回错误而不返回部分事实。
func (s *MarketDetailSource) FetchDetail(ctx context.Context, cookieValue, itemID string) (marketapp.DetailFacts, error) {
	// client、ok 是详情能力断言结果。
	client, ok := s.provider().(MarketItemDetailClient)
	if !ok {
		return marketapp.DetailFacts{}, errors.New("当前平台客户端不支持商品详情")
	}
	// snapshot、err 是平台快照与请求错误。
	snapshot, err := client.FetchItemDetailSnapshot(ctx, cookieValue, itemID)
	if err != nil {
		// 风控与会话失效必须让应用层停止后续请求并提示重新登录，不能压成通用失败。
		switch {
		case mtop.IsRiskVerificationErr(err):
			return marketapp.DetailFacts{}, fmt.Errorf("%w: %v", marketapp.ErrRiskVerification, err)
		case mtop.IsSessionExpiredErr(err):
			return marketapp.DetailFacts{}, fmt.Errorf("%w: %v", marketapp.ErrPlatformSessionExpired, err)
		default:
			return marketapp.DetailFacts{}, err
		}
	}
	// priceCents 是换算后的整数分价格。
	priceCents, err := money.ParseYuanToCents(snapshot.Price)
	if err != nil {
		return marketapp.DetailFacts{}, fmt.Errorf("商品价格无效: %w", err)
	}
	return marketapp.DetailFacts{
		ItemID: itemID, Title: snapshot.Title, Description: snapshot.Description,
		CategoryID: snapshot.CategoryID, SellerID: snapshot.SellerID, PriceCents: priceCents,
	}, nil
}

// 编译期确认详情适配器满足应用层端口。
var _ marketapp.DetailSource = (*MarketDetailSource)(nil)
