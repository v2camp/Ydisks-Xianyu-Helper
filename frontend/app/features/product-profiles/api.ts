import { contractClient, runContractRequest } from '../../../shared/api-contract/client';
import { collectionFrom } from '../../../shared/http/contract';
import type { RequestControlOptions } from '../../../shared/http/client';
import type { ProductProfile, ProductProfileBinding, ProductProfileDraft } from './models';

export type * from './models';

// normalizeProfile 把服务端响应归一为 UI 模型；底价模式非法时回落到 percent。
const normalizeProfile = (item: any): ProductProfile => ({
  /** id 是档案主键。 */
  id: Number(item.id) || 0,
  code: String(item.code ?? ''),
  name: String(item.name ?? ''),
  card_id: item.card_id == null ? undefined : Number(item.card_id),
  specs_json: String(item.specs_json ?? ''),
  delivery_json: String(item.delivery_json ?? ''),
  after_sales: String(item.after_sales ?? ''),
  min_price_mode: item.min_price_mode === 'amount' || item.min_price_mode === 'fixed' ? item.min_price_mode : 'percent',
  min_price_value: Number(item.min_price_value) || 0,
  enabled: Boolean(item.enabled),
});

// profilePayload 把草稿转换为请求体；卡券未填写时省略，交给服务端视为不关联。
const profilePayload = (draft: ProductProfileDraft) => ({
  code: draft.code,
  name: draft.name,
  card_id: draft.card_id && draft.card_id > 0 ? draft.card_id : undefined,
  specs_json: draft.specs_json,
  delivery_json: draft.delivery_json,
  after_sales: draft.after_sales,
  min_price_mode: draft.min_price_mode,
  min_price_value: draft.min_price_value,
  enabled: draft.enabled,
});

// listProductProfiles 读取当前用户的货品档案列表。
export const listProductProfiles = async (options?: RequestControlOptions): Promise<ProductProfile[]> => {
  // res 是列表响应。
  const res = await runContractRequest(/* signal 控制列表请求的取消。 */ signal => contractClient.GET('/api/v1/product-profiles', { signal }), options) as unknown;
  // items 是归一后的档案列表。
  const items = collectionFrom<ProductProfile>(res, ['items', 'data']);
  return items.map(normalizeProfile);
};

// createProductProfile 新建档案并返回主键。
export const createProductProfile = async (draft: ProductProfileDraft): Promise<number> => {
  // res 是创建响应。
  const res = await runContractRequest(/* signal 控制创建请求的取消。 */ signal => contractClient.POST('/api/v1/product-profiles', { body: profilePayload(draft) as never, signal }));
  // 服务端回填的主键直接返回，避免中间变量。
  return Number((res as { /** id 是服务端回填的主键。 */ id?: number }).id ?? 0);
};

// updateProductProfile 覆盖更新档案。
export const updateProductProfile = async (id: number, draft: ProductProfileDraft): Promise<void> => {
  await runContractRequest(/* signal 控制更新请求的取消。 */ signal => contractClient.PUT('/api/v1/product-profiles/{profile_id}', { params: { path: { profile_id: id } }, body: profilePayload(draft) as never, signal }));
};

// deleteProductProfile 删除档案。
export const deleteProductProfile = async (id: number): Promise<void> => {
  await runContractRequest(/* signal 控制删除请求的取消。 */ signal => contractClient.DELETE('/api/v1/product-profiles/{profile_id}', { params: { path: { profile_id: id } }, signal }));
};

// bindProductProfileItem 绑定货架商品。
export const bindProductProfileItem = async (id: number, binding: ProductProfileBinding): Promise<void> => {
  await runContractRequest(/* signal 控制绑定请求的取消。 */ signal => contractClient.POST('/api/v1/product-profiles/{profile_id}/bindings', { params: { path: { profile_id: id } }, body: binding as never, signal }));
};

// unbindProductProfileItem 解绑货架商品。
export const unbindProductProfileItem = async (id: number, cookieID: string, itemID: string): Promise<void> => {
  await runContractRequest(/* signal 控制解绑请求的取消。 */ signal => contractClient.DELETE('/api/v1/product-profiles/{profile_id}/bindings/{cookie_id}/{item_id}', {
    params: { path: { profile_id: id, cookie_id: cookieID, item_id: itemID } },
    signal,
  }));
};
