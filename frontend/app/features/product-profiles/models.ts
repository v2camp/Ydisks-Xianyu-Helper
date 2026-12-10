// models 保存货品档案 feature 的 UI 模型；不直接暴露 HTTP DTO。
/** 货品档案 UI 模型，由 API 适配器归一后使用。 */
export interface ProductProfile {
  /** 档案主键。 */
  id: number;
  /** 稳定货品编码。 */
  code: string;
  /** 货品名称。 */
  name: string;
  /** 关联卡券主键；未关联为 undefined。 */
  card_id?: number;
  /** 构成与属性 JSON 文本。 */
  specs_json: string;
  /** 发货与售后 JSON 文本。 */
  delivery_json: string;
  /** 售后口径自由文本。 */
  after_sales: string;
  /** 底价策略模式。 */
  min_price_mode: 'percent' | 'amount' | 'fixed';
  /** 策略取值：percent 为百分比，amount/fixed 为分。 */
  min_price_value: number;
  /** 是否启用。 */
  enabled: boolean;
}

/** 货品档案新建/编辑草稿，字段与请求体一致。 */
export interface ProductProfileDraft {
  /** 稳定货品编码。 */
  code: string;
  /** 货品名称。 */
  name: string;
  /** 关联卡券主键；空表示不关联。 */
  card_id?: number;
  /** 构成与属性 JSON 文本。 */
  specs_json: string;
  /** 发货与售后 JSON 文本。 */
  delivery_json: string;
  /** 售后口径自由文本。 */
  after_sales: string;
  /** 底价策略模式。 */
  min_price_mode: 'percent' | 'amount' | 'fixed';
  /** 策略取值。 */
  min_price_value: number;
  /** 是否启用。 */
  enabled: boolean;
}

/** 货架商品绑定请求。 */
export interface ProductProfileBinding {
  /** 账号标识。 */
  cookie_id: string;
  /** 货架商品标识。 */
  item_id: string;
  /** 是否生效。 */
  enabled: boolean;
}

/** 空草稿，作为新建表单初始值。 */
export const emptyProductProfileDraft = (): ProductProfileDraft => ({
  code: '',
  name: '',
  specs_json: '',
  delivery_json: '',
  after_sales: '',
  min_price_mode: 'percent',
  min_price_value: 20,
  enabled: true,
});
