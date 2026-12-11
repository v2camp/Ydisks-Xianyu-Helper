// Package productprofile 定义货品档案管理用例，不依赖 HTTP 或数据库 DTO。
package productprofile

import (
	"context"
	"errors"
	"strings"
)

// ErrInvalidInput 表示调用方没有提供有效的用户、档案或仓储依赖。
var ErrInvalidInput = errors.New("货品档案参数无效")

// ErrNotFound 表示档案不存在或不属于当前用户。
var ErrNotFound = errors.New("货品档案不存在")

// Profile 是脱离数据库与 HTTP 的货品档案应用模型。
type Profile struct {
	// ID 是档案稳定标识。
	ID int64
	// UserID 是档案归属用户；仅用于持久化，不进入 HTTP 响应。
	UserID int64
	// Code 是运营维护的稳定货品编码。
	Code string
	// Name 是货品名称。
	Name string
	// CardID 是关联卡券主键；0 表示未关联。
	CardID int64
	// SpecsJSON 是构成与属性的 JSON 文本。
	SpecsJSON string
	// DeliveryJSON 是发货与售后的结构化 JSON 文本。
	DeliveryJSON string
	// AfterSales 是售后口径自由文本。
	AfterSales string
	// MinPriceMode 是底价策略模式：percent / amount / fixed。
	MinPriceMode string
	// MinPriceValue 是策略取值：percent 为百分比，amount/fixed 为分。
	MinPriceValue int
	// Enabled 表示档案是否参与注入。
	Enabled bool
}

// Binding 是货架商品到档案的绑定输入。
type Binding struct {
	// ProfileID 是绑定目标档案主键。
	ProfileID int64
	// CookieID 是账号标识。
	CookieID string
	// ItemID 是货架商品标识。
	ItemID string
	// Enabled 表示绑定是否生效。
	Enabled bool
}

// Repository 是货品档案用例需要的最小持久化能力；由适配器实现，不得暴露数据库模型。
type Repository interface {
	// List 列出某用户的全部档案。
	List(ctx context.Context, userID int64) ([]Profile, error)
	// Get 按主键与归属读取档案。
	Get(ctx context.Context, userID, profileID int64) (Profile, error)
	// Create 写入档案并回填主键。
	Create(ctx context.Context, profile *Profile) error
	// Update 覆盖写入档案可变字段。
	Update(ctx context.Context, profile *Profile) error
	// Delete 按主键与归属删除档案。
	Delete(ctx context.Context, userID, profileID int64) error
	// BindItem 建立 item 绑定。
	BindItem(ctx context.Context, binding Binding) error
	// UnbindItem 删除 item 绑定。
	UnbindItem(ctx context.Context, profileID int64, cookieID, itemID string) error
	// CardOwnedByUser 判断卡券是否属于指定用户。
	CardOwnedByUser(ctx context.Context, userID, cardID int64) (bool, error)
}

// Service 编排货品档案用例，不感知 HTTP 与数据库连接。
type Service struct {
	// repository 提供档案持久化能力。
	repository Repository
}

// NewService 构造货品档案应用服务。
func NewService(repository Repository) *Service {
	return &Service{repository: repository}
}

// List 列出当前用户的全部档案。
func (s *Service) List(ctx context.Context, userID int64) ([]Profile, error) {
	if s == nil || s.repository == nil || userID <= 0 {
		return nil, ErrInvalidInput
	}
	// rows、err 是仓储返回的档案与失败原因。
	rows, err := s.repository.List(ctx, userID)
	if err != nil {
		return nil, err
	}
	// result 是仓储直接返回的应用模型列表。
	result := make([]Profile, 0, len(rows))
	result = append(result, rows...)
	return result, nil
}

// Get 按主键读取当前用户的档案。
func (s *Service) Get(ctx context.Context, userID, profileID int64) (Profile, error) {
	if s == nil || s.repository == nil || userID <= 0 || profileID <= 0 {
		return Profile{}, ErrInvalidInput
	}
	// row、err 是仓储返回的档案与失败原因。
	row, err := s.repository.Get(ctx, userID, profileID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return Profile{}, ErrNotFound
		}
		return Profile{}, err
	}
	return row, nil
}

// validateProfile 校验名称与底价策略取值，避免无界策略让价格守卫失效。
// percent 必须落在 1..100；amount 与 fixed 必须为正整数（单位分）。
func (s *Service) validateProfile(ctx context.Context, userID int64, profile Profile) error {
	if strings.TrimSpace(profile.Name) == "" {
		return ErrInvalidInput
	}
	switch profile.MinPriceMode {
	case "", "percent":
		if profile.MinPriceMode == "percent" && (profile.MinPriceValue <= 0 || profile.MinPriceValue > 100) {
			return ErrInvalidInput
		}
	case "amount", "fixed":
		if profile.MinPriceValue <= 0 {
			return ErrInvalidInput
		}
	default:
		return ErrInvalidInput
	}
	if profile.CardID > 0 {
		// owned 表示卡券是否属于当前用户；不属于时拒绝，避免把档案挂到他人卡券上。
		// err 是卡券归属校验失败原因。
		owned, err := s.repository.CardOwnedByUser(ctx, userID, profile.CardID)
		if err != nil {
			return err
		}
		if !owned {
			return ErrInvalidInput
		}
	}
	return nil
}

// Create 新建档案并返回其主键。
func (s *Service) Create(ctx context.Context, userID int64, profile Profile) (int64, error) {
	if s == nil || s.repository == nil || userID <= 0 {
		return 0, ErrInvalidInput
	}
	// err 是档案校验失败原因。
	if err := s.validateProfile(ctx, userID, profile); err != nil {
		return 0, err
	}
	// row 是待写入的应用模型（附归属用户）。
	row := profile
	row.UserID = userID
	// err 是创建失败原因。
	if err := s.repository.Create(ctx, &row); err != nil {
		return 0, err
	}
	return row.ID, nil
}

// Update 覆盖写入档案。
func (s *Service) Update(ctx context.Context, userID, profileID int64, profile Profile) error {
	if s == nil || s.repository == nil || userID <= 0 || profileID <= 0 {
		return ErrInvalidInput
	}
	// err 是档案校验失败原因。
	if err := s.validateProfile(ctx, userID, profile); err != nil {
		return err
	}
	// row 是待写入的应用模型，主键取路径参数。
	row := profile
	row.UserID = userID
	row.ID = profileID
	// err 是更新失败原因。
	if err := s.repository.Update(ctx, &row); err != nil {
		if errors.Is(err, ErrNotFound) {
			return ErrNotFound
		}
		return err
	}
	return nil
}

// Delete 删除档案。
func (s *Service) Delete(ctx context.Context, userID, profileID int64) error {
	if s == nil || s.repository == nil || userID <= 0 || profileID <= 0 {
		return ErrInvalidInput
	}
	// err 是删除失败原因。
	if err := s.repository.Delete(ctx, userID, profileID); err != nil {
		if errors.Is(err, ErrNotFound) {
			return ErrNotFound
		}
		return err
	}
	return nil
}

// Bind 建立货架商品到档案的绑定；档案归属必须属于当前用户。
func (s *Service) Bind(ctx context.Context, userID, profileID int64, binding Binding) error {
	if s == nil || s.repository == nil || userID <= 0 || profileID <= 0 {
		return ErrInvalidInput
	}
	if strings.TrimSpace(binding.CookieID) == "" || strings.TrimSpace(binding.ItemID) == "" {
		return ErrInvalidInput
	}
	// 先校验档案归属，避免把 item 绑到别人的档案。
	if _, err := s.repository.Get(ctx, userID, profileID); err != nil {
		if errors.Is(err, ErrNotFound) {
			return ErrNotFound
		}
		return err
	}
	// row 是待写入的绑定。
	row := binding
	row.ProfileID = profileID
	return s.repository.BindItem(ctx, row)
}

// Unbind 删除绑定；档案归属必须属于当前用户。
func (s *Service) Unbind(ctx context.Context, userID, profileID int64, cookieID, itemID string) error {
	if s == nil || s.repository == nil || userID <= 0 || profileID <= 0 {
		return ErrInvalidInput
	}
	if strings.TrimSpace(cookieID) == "" || strings.TrimSpace(itemID) == "" {
		return ErrInvalidInput
	}
	// err 是档案归属校验失败原因。
	if _, err := s.repository.Get(ctx, userID, profileID); err != nil {
		if errors.Is(err, ErrNotFound) {
			return ErrNotFound
		}
		return err
	}
	return s.repository.UnbindItem(ctx, profileID, cookieID, itemID)
}
