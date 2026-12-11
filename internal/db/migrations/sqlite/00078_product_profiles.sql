-- +goose Up
-- 货品档案：以卡券为锚的稳定货品事实源，替代随时上下架/被复制的货架商品。
-- 结构化事实放 specs/delivery 的 JSON，售后口径放 after_sales，底价策略三列。
CREATE TABLE IF NOT EXISTS product_profiles (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id INTEGER NOT NULL REFERENCES users(id),
    code TEXT NOT NULL DEFAULT '',
    name TEXT NOT NULL,
    card_id INTEGER,
    specs_json TEXT NOT NULL DEFAULT '',
    delivery_json TEXT NOT NULL DEFAULT '',
    after_sales TEXT NOT NULL DEFAULT '',
    min_price_mode TEXT NOT NULL DEFAULT 'percent',
    min_price_value INTEGER NOT NULL DEFAULT 20,
    enabled INTEGER NOT NULL DEFAULT 1,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_product_profiles_user_id ON product_profiles(user_id);
CREATE INDEX IF NOT EXISTS idx_product_profiles_card_id ON product_profiles(card_id);

-- 货架商品到货品档案的入口映射：商品复制或上下架只增删绑定，档案本身不丢。
CREATE TABLE IF NOT EXISTS product_item_bindings (
    cookie_id TEXT NOT NULL,
    item_id TEXT NOT NULL,
    profile_id INTEGER NOT NULL REFERENCES product_profiles(id) ON DELETE CASCADE,
    enabled INTEGER NOT NULL DEFAULT 1,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (cookie_id, item_id)
);
CREATE INDEX IF NOT EXISTS idx_product_item_bindings_profile_id ON product_item_bindings(profile_id);

-- +goose Down
DROP TABLE IF EXISTS product_item_bindings;
DROP TABLE IF EXISTS product_profiles;
