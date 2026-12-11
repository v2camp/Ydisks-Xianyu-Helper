package adapter

import (
	"context"
	"database/sql"
	"errors"

	productprofileapp "xianyu-go/internal/application/productprofile"
	"xianyu-go/internal/db"
)

// ProductProfileRepository 把货品档案持久化模型转换为应用模型，隔离 db 类型。
type ProductProfileRepository struct {
	// store 是货品档案仓储入口。
	store *db.ProductProfiles
}

// NewProductProfileRepository 构造货品档案适配器。
func NewProductProfileRepository(store *db.ProductProfiles) *ProductProfileRepository {
	return &ProductProfileRepository{store: store}
}

// List 列出某用户的全部档案。
func (r *ProductProfileRepository) List(ctx context.Context, userID int64) ([]productprofileapp.Profile, error) {
	// rows、err 是持久化档案与失败原因。
	rows, err := r.store.List(ctx, userID)
	if err != nil {
		return nil, err
	}
	// result 是转换后的应用模型列表。
	result := make([]productprofileapp.Profile, 0, len(rows))
	// row 是当前遍历到的持久化档案。
	for _, row := range rows {
		result = append(result, toProductProfileApp(row))
	}
	return result, nil
}

// Get 按主键与归属读取档案。
func (r *ProductProfileRepository) Get(ctx context.Context, userID, profileID int64) (productprofileapp.Profile, error) {
	// row、err 是持久化档案与失败原因。
	row, err := r.store.Get(ctx, userID, profileID)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) || errors.Is(err, sql.ErrNoRows) {
			return productprofileapp.Profile{}, productprofileapp.ErrNotFound
		}
		return productprofileapp.Profile{}, err
	}
	return toProductProfileApp(row), nil
}

// Create 写入档案并回填主键。
func (r *ProductProfileRepository) Create(ctx context.Context, profile *productprofileapp.Profile) error {
	// row 是待写入的持久化模型。
	row := fromProductProfileApp(profile)
	// err 是仓储写入失败原因。
	if err := r.store.Create(ctx, row); err != nil {
		return err
	}
	profile.ID = row.ID
	return nil
}

// Update 覆盖写入档案可变字段。
func (r *ProductProfileRepository) Update(ctx context.Context, profile *productprofileapp.Profile) error {
	// row 是待写入的持久化模型。
	row := fromProductProfileApp(profile)
	// err 是仓储更新失败原因。
	if err := r.store.Update(ctx, row); err != nil {
		if errors.Is(err, db.ErrNotFound) {
			return productprofileapp.ErrNotFound
		}
		return err
	}
	return nil
}

// Delete 按主键与归属删除档案。
func (r *ProductProfileRepository) Delete(ctx context.Context, userID, profileID int64) error {
	// err 是仓储删除失败原因。
	if err := r.store.Delete(ctx, userID, profileID); err != nil {
		if errors.Is(err, db.ErrNotFound) {
			return productprofileapp.ErrNotFound
		}
		return err
	}
	return nil
}

// BindItem 建立 item 绑定。
func (r *ProductProfileRepository) BindItem(ctx context.Context, binding productprofileapp.Binding) error {
	return r.store.BindItem(ctx, &db.ProductItemBinding{
		ProfileID: binding.ProfileID, CookieID: binding.CookieID,
		ItemID: binding.ItemID, Enabled: binding.Enabled,
	})
}

// UnbindItem 删除 item 绑定。
func (r *ProductProfileRepository) UnbindItem(ctx context.Context, profileID int64, cookieID, itemID string) error {
	return r.store.UnbindItem(ctx, profileID, cookieID, itemID)
}

// CardOwnedByUser 判断卡券是否属于指定用户。
func (r *ProductProfileRepository) CardOwnedByUser(ctx context.Context, userID, cardID int64) (bool, error) {
	return r.store.CardOwnedByUser(ctx, userID, cardID)
}

// toProductProfileApp 把持久化模型转换为应用模型。
func toProductProfileApp(row *db.ProductProfile) productprofileapp.Profile {
	return productprofileapp.Profile{
		ID: row.ID, Code: row.Code, Name: row.Name, CardID: row.CardID,
		SpecsJSON: row.SpecsJSON, DeliveryJSON: row.DeliveryJSON, AfterSales: row.AfterSales,
		MinPriceMode: row.MinPriceMode, MinPriceValue: row.MinPriceValue, Enabled: row.Enabled,
	}
}

// fromProductProfileApp 把应用模型转换为持久化模型。
func fromProductProfileApp(profile *productprofileapp.Profile) *db.ProductProfile {
	return &db.ProductProfile{
		ID: profile.ID, UserID: profile.UserID, Code: profile.Code, Name: profile.Name, CardID: profile.CardID,
		SpecsJSON: profile.SpecsJSON, DeliveryJSON: profile.DeliveryJSON, AfterSales: profile.AfterSales,
		MinPriceMode: profile.MinPriceMode, MinPriceValue: profile.MinPriceValue, Enabled: profile.Enabled,
	}
}
