import { contractClient, runContractRequest } from '../../../shared/api-contract/client';
import { collectionFrom } from '../../../shared/http/contract';
import type { RequestControlOptions } from '../../../shared/http/client';
import type { KnowledgeEntry, KnowledgeEntryDraft } from './models';

export type * from './models';

// normalizeEntry 把响应归一为 UI 模型；非法枚举回落到安全默认。
const normalizeEntry = (item: any): KnowledgeEntry => ({
  id: Number(item.id) || 0,
  scope: item.scope === 'account' || item.scope === 'product' ? item.scope : 'global',
  scope_id: String(item.scope_id ?? ''),
  kind: item.kind === 'answer' || item.kind === 'sop' || item.kind === 'method' ? item.kind : 'policy',
  title: String(item.title ?? ''),
  content: String(item.content ?? ''),
  enabled: Boolean(item.enabled),
  source: item.source === 'agent_proposed' ? 'agent_proposed' : 'human',
});

// entryPayload 把草稿转换为请求体。
const entryPayload = (draft: KnowledgeEntryDraft) => ({
  scope: draft.scope,
  scope_id: draft.scope_id,
  kind: draft.kind,
  title: draft.title,
  content: draft.content,
  enabled: draft.enabled,
  source: draft.source,
});

// listKnowledgeEntries 读取当前用户的知识条目。
export const listKnowledgeEntries = async (options?: RequestControlOptions): Promise<KnowledgeEntry[]> => {
  // res 是列表响应。
  const res = await runContractRequest(/* signal 控制列表请求的取消。 */ signal => contractClient.GET('/api/v1/knowledge-entries', { signal }), options) as unknown;
  // items 是归一后的条目列表。
  const items = collectionFrom<KnowledgeEntry>(res, ['items', 'data']);
  return items.map(normalizeEntry);
};

// createKnowledgeEntry 新建条目并返回主键。
export const createKnowledgeEntry = async (draft: KnowledgeEntryDraft): Promise<number> => {
  // res 是创建响应。
  const res = await runContractRequest(/* signal 控制创建请求的取消。 */ signal => contractClient.POST('/api/v1/knowledge-entries', { body: entryPayload(draft) as never, signal }));
  return Number((res as { /** id 是服务端回填的主键。 */ id?: number }).id ?? 0);
};

// updateKnowledgeEntry 覆盖更新条目。
export const updateKnowledgeEntry = async (id: number, draft: KnowledgeEntryDraft): Promise<void> => {
  await runContractRequest(/* signal 控制更新请求的取消。 */ signal => contractClient.PUT('/api/v1/knowledge-entries/{entry_id}', { params: { path: { entry_id: id } }, body: entryPayload(draft) as never, signal }));
};

// deleteKnowledgeEntry 删除条目。
export const deleteKnowledgeEntry = async (id: number): Promise<void> => {
  await runContractRequest(/* signal 控制删除请求的取消。 */ signal => contractClient.DELETE('/api/v1/knowledge-entries/{entry_id}', { params: { path: { entry_id: id } }, signal }));
};

// rebuildKnowledgeIndex 全量重建向量索引，返回已向量化的条目数。
// 未配置 embedding 时服务端返回 400，调用方据此提示运营先配置模型。
export const rebuildKnowledgeIndex = async (): Promise<number> => {
  /** res 是重建响应体，rebuilt 为已向量化条数。 */
  const res = await runContractRequest(/* signal 控制重建请求的取消。 */ signal => contractClient.POST('/api/v1/knowledge-entries/rebuild', { signal }));
  return Number((res as { /** rebuilt 是已向量化条数。 */ rebuilt?: number }).rebuilt ?? 0);
};
