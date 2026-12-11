package db

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

// ProductProfile 是货品档案的持久化模型：一个货品一行，以卡券为锚，独立于货架商品生命周期。
type ProductProfile struct {
	// ID 是档案主键。
	ID int64
	// UserID 是档案所属用户，所有读写都按它做归属校验。
	UserID int64
	// Code 是运营维护的稳定货品编码，不随商品上下架变化。
	Code string
	// Name 是货品名称，供运营识别与提示词引用。
	Name string
	// CardID 是关联的卡券组主键；0 表示未关联。
	CardID int64
	// SpecsJSON 是构成与属性的 JSON 文本，如集数、册数、季数。
	SpecsJSON string
	// DeliveryJSON 是发货与售后的结构化 JSON 文本。
	DeliveryJSON string
	// AfterSales 是售后口径自由文本，运营可直接编辑。
	AfterSales string
	// MinPriceMode 是底价策略模式：percent / amount / fixed。
	MinPriceMode string
	// MinPriceValue 是策略取值：percent 为百分比，amount/fixed 为分。
	MinPriceValue int
	// Enabled 表示档案是否参与注入与解析。
	Enabled bool
}

// ProductItemBinding 是货架商品到货品档案的入口映射。
type ProductItemBinding struct {
	// ProfileID 是被绑定的档案主键。
	ProfileID int64
	// CookieID 是账号标识，与 ItemID 共同构成主键。
	CookieID string
	// ItemID 是平台货架商品标识。
	ItemID string
	// Enabled 表示该绑定是否生效。
	Enabled bool
}

// ProductProfiles 持有货品档案相关 SQL 操作与数据库方言。
type ProductProfiles struct {
	// DB 是货品档案数据所在数据库连接。
	DB *sql.DB
	// Dialect 决定占位符风格与主键返回方式。
	Dialect Dialect
}

// 默认底价策略：最多优惠售价的 20%，即最低成交价 = 售价 × 80%。
// 该口径由用户 2026-12-10 拍板，库列默认值与应用层兜底必须一致，否则两条写入路径会不一致。
const (
	// defaultMinPriceMode 是未指定策略时的默认模式。
	defaultMinPriceMode = "percent"
	// defaultMinPriceValue 是 percent 模式下的默认百分比。
	defaultMinPriceValue = 20
)

// Create 写入一条货品档案并回填主键。
func (p *ProductProfiles) Create(ctx context.Context, profile *ProductProfile) error {
	// 补默认底价策略，保证调用方未显式指定时与库默认值一致。
	applyDefaultPricePolicy(profile)
	// query 是参数化 INSERT；自增主键由 insertReturningID 统一处理方言差异。
	query := `INSERT INTO product_profiles
(user_id, code, name, card_id, specs_json, delivery_json, after_sales, min_price_mode, min_price_value, enabled)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`
	// id、err 是新档案主键与失败原因。
	id, err := insertReturningID(ctx, p.DB, p.Dialect, query,
		profile.UserID, normalizeProductCode(profile.Code), profile.Name, nullableCardID(profile.CardID),
		profile.SpecsJSON, profile.DeliveryJSON, profile.AfterSales,
		profile.MinPriceMode, profile.MinPriceValue, boolToInt(profile.Enabled))
	if err != nil {
		return err
	}
	profile.ID = id
	return nil
}

// Get 按主键与归属读取档案；不存在或归属不符返回 ErrNotFound。
func (p *ProductProfiles) Get(ctx context.Context, userID, profileID int64) (*ProductProfile, error) {
	// query 按主键与用户过滤，避免跨用户读取。
	query := `SELECT id, user_id, code, name, COALESCE(card_id, 0), specs_json, delivery_json,
after_sales, min_price_mode, min_price_value, enabled
FROM product_profiles WHERE id = ? AND user_id = ?`
	// row 是单行扫描结果。
	var profile ProductProfile
	// enabled 是库中的整数布尔列。
	var enabled int
	// err 是单行扫描的失败原因；ErrNoRows 表示档案不存在或归属不符。
	err := p.DB.QueryRowContext(ctx, query, profileID, userID).Scan(
		&profile.ID, &profile.UserID, &profile.Code, &profile.Name, &profile.CardID,
		&profile.SpecsJSON, &profile.DeliveryJSON, &profile.AfterSales,
		&profile.MinPriceMode, &profile.MinPriceValue, &enabled,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	profile.Enabled = enabled != 0
	return &profile, nil
}

// List 列出某用户的全部档案，按主键升序。
func (p *ProductProfiles) List(ctx context.Context, userID int64) ([]*ProductProfile, error) {
	// query 按用户过滤并固定排序，保证列表可复现。
	query := `SELECT id, user_id, code, name, COALESCE(card_id, 0), specs_json, delivery_json,
after_sales, min_price_mode, min_price_value, enabled
FROM product_profiles WHERE user_id = ? ORDER BY id`
	// rows、err 是列表结果集与查询失败原因。
	rows, err := p.DB.QueryContext(ctx, query, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	// profiles 是累积的档案列表。
	profiles := make([]*ProductProfile, 0, 8)
	for rows.Next() {
		// profile 是当前行的扫描结果。
		var profile ProductProfile
		// enabled 是库中的整数布尔列。
		var enabled int
		// scanErr 是当前行扫描失败原因。
		if scanErr := rows.Scan(
			&profile.ID, &profile.UserID, &profile.Code, &profile.Name, &profile.CardID,
			&profile.SpecsJSON, &profile.DeliveryJSON, &profile.AfterSales,
			&profile.MinPriceMode, &profile.MinPriceValue, &enabled,
		); scanErr != nil {
			return nil, scanErr
		}
		profile.Enabled = enabled != 0
		profiles = append(profiles, &profile)
	}
	return profiles, rows.Err()
}

// Update 覆盖写入档案的可变字段；归属不符不更新任何行。
func (p *ProductProfiles) Update(ctx context.Context, profile *ProductProfile) error {
	// query 按主键与用户更新，避免越权改他人档案。
	query := `UPDATE product_profiles SET
code = ?, name = ?, card_id = ?, specs_json = ?, delivery_json = ?, after_sales = ?,
min_price_mode = ?, min_price_value = ?, enabled = ?, updated_at = CURRENT_TIMESTAMP
WHERE id = ? AND user_id = ?`
	// res、err 是更新结果与失败原因。
	res, err := p.DB.ExecContext(ctx, query,
		normalizeProductCode(profile.Code), profile.Name, nullableCardID(profile.CardID),
		profile.SpecsJSON, profile.DeliveryJSON, profile.AfterSales,
		profile.MinPriceMode, profile.MinPriceValue, boolToInt(profile.Enabled),
		profile.ID, profile.UserID)
	if err != nil {
		return err
	}
	// affected 是受影响行数；0 表示档案不存在或归属不符。
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

// Delete 按主键与归属删除档案；绑定由外键级联删除。
func (p *ProductProfiles) Delete(ctx context.Context, userID, profileID int64) error {
	// query 按主键与用户删除。
	res, err := p.DB.ExecContext(ctx, `DELETE FROM product_profiles WHERE id = ? AND user_id = ?`, profileID, userID)
	if err != nil {
		return err
	}
	// affected 是受影响行数。
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

// BindItem 建立或更新一条 item 到档案的绑定。
func (p *ProductProfiles) BindItem(ctx context.Context, binding *ProductItemBinding) error {
	// 先删后插比 UPSERT 更省去方言语法差异，且绑定关系无历史价值。
	if _, err := p.DB.ExecContext(ctx,
		`DELETE FROM product_item_bindings WHERE cookie_id = ? AND item_id = ?`,
		binding.CookieID, binding.ItemID); err != nil {
		return err
	}
	// err 是插入绑定的失败原因。
	_, err := p.DB.ExecContext(ctx,
		`INSERT INTO product_item_bindings (cookie_id, item_id, profile_id, enabled) VALUES (?, ?, ?, ?)`,
		binding.CookieID, binding.ItemID, binding.ProfileID, boolToInt(binding.Enabled))
	return err
}

// UnbindItem 删除一条 item 绑定；不存在时幂等返回 nil。
func (p *ProductProfiles) UnbindItem(ctx context.Context, profileID int64, cookieID, itemID string) error {
	// query 同时用 profile_id 限定，避免误删同 item 指向其他档案的绑定。
	_, err := p.DB.ExecContext(ctx,
		`DELETE FROM product_item_bindings WHERE profile_id = ? AND cookie_id = ? AND item_id = ?`,
		profileID, cookieID, itemID)
	return err
}

// FindByItem 按账号与 item 解析生效的档案；未绑定或档案关闭返回 ErrNotFound。
func (p *ProductProfiles) FindByItem(ctx context.Context, cookieID, itemID string) (*ProductProfile, error) {
	// query 只取绑定启用且档案启用的行，保证「关闭即不参与注入」。
	query := `SELECT p.id, p.user_id, p.code, p.name, COALESCE(p.card_id, 0), p.specs_json,
p.delivery_json, p.after_sales, p.min_price_mode, p.min_price_value, p.enabled
FROM product_item_bindings b
JOIN product_profiles p ON p.id = b.profile_id
WHERE b.cookie_id = ? AND b.item_id = ? AND b.enabled = 1 AND p.enabled = 1`
	// profile 是解析结果。
	var profile ProductProfile
	// enabled 是库中的整数布尔列。
	var enabled int
	// err 是单行扫描的失败原因；ErrNoRows 表示未绑定或档案关闭。
	err := p.DB.QueryRowContext(ctx, query, cookieID, itemID).Scan(
		&profile.ID, &profile.UserID, &profile.Code, &profile.Name, &profile.CardID,
		&profile.SpecsJSON, &profile.DeliveryJSON, &profile.AfterSales,
		&profile.MinPriceMode, &profile.MinPriceValue, &enabled,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	profile.Enabled = enabled != 0
	return &profile, nil
}

// CardOwnedByUser 判断卡券是否属于指定用户，用于阻止把档案挂到他人卡券上。
func (p *ProductProfiles) CardOwnedByUser(ctx context.Context, userID, cardID int64) (bool, error) {
	if userID <= 0 || cardID <= 0 {
		return false, nil
	}
	// exists 是命中数量。
	var exists int
	// err 是归属查询失败原因。
	if err := p.DB.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM cards WHERE id = ? AND user_id = ?`, cardID, userID).Scan(&exists); err != nil {
		return false, err
	}
	return exists > 0, nil
}

// FindByCardID 按卡券解析档案；用于没有 item 绑定时的兜底通路。
// 必须同时按 user_id 过滤：卡券主键是全局自增的，只按 card_id 查询会把他人档案注入当前账号。
func (p *ProductProfiles) FindByCardID(ctx context.Context, userID, cardID int64) (*ProductProfile, error) {
	// query 只取启用档案，固定按主键升序取第一条，避免一卡多档时结果不稳定。
	query := `SELECT id, user_id, code, name, COALESCE(card_id, 0), specs_json, delivery_json,
after_sales, min_price_mode, min_price_value, enabled
FROM product_profiles WHERE card_id = ? AND user_id = ? AND enabled = 1 ORDER BY id LIMIT 1`
	// profile 是解析结果。
	var profile ProductProfile
	// enabled 是库中的整数布尔列。
	var enabled int
	// err 是单行扫描的失败原因；ErrNoRows 表示该卡券没有启用档案。
	err := p.DB.QueryRowContext(ctx, query, cardID, userID).Scan(
		&profile.ID, &profile.UserID, &profile.Code, &profile.Name, &profile.CardID,
		&profile.SpecsJSON, &profile.DeliveryJSON, &profile.AfterSales,
		&profile.MinPriceMode, &profile.MinPriceValue, &enabled,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	profile.Enabled = enabled != 0
	return &profile, nil
}

// nullableCardID 把 0 值转换为 SQL NULL，避免未关联卡券写成 0 造成外键误判。
func nullableCardID(cardID int64) any {
	if cardID <= 0 {
		return nil
	}
	return cardID
}

// normalizeProductCode 收敛货品编码两端的空白，避免同一编码因空格被当成两条。
func normalizeProductCode(code string) string {
	return strings.TrimSpace(code)
}

// applyDefaultPricePolicy 在调用方未指定底价策略时补默认值。
// 只有 mode 为空才整套补默认，避免把显式设置的 percent=0（禁止降价）误改成 20。
func applyDefaultPricePolicy(profile *ProductProfile) {
	if strings.TrimSpace(profile.MinPriceMode) == "" {
		profile.MinPriceMode = defaultMinPriceMode
		profile.MinPriceValue = defaultMinPriceValue
		return
	}
	if profile.MinPriceValue < 0 {
		profile.MinPriceValue = 0
	}
}
