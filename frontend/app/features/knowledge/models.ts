// models 保存知识库 feature 的 UI 模型；不直接暴露 HTTP DTO。
/** 知识条目 UI 模型。 */
export interface KnowledgeEntry {
  /** 条目主键。 */
  id: number;
  /** 作用域：global / account / product。 */
  scope: 'global' | 'account' | 'product';
  /** 作用域标识。 */
  scope_id: string;
  /** 条目类型。 */
  kind: 'policy' | 'answer' | 'sop' | 'method';
  /** 标题。 */
  title: string;
  /** 正文。 */
  content: string;
  /** 是否参与检索。 */
  enabled: boolean;
  /** 来源。 */
  source: 'human' | 'agent_proposed';
}

/** 知识条目草稿，字段与请求体一致。 */
export interface KnowledgeEntryDraft {
  /** 作用域。 */
  scope: 'global' | 'account' | 'product';
  /** 作用域标识。 */
  scope_id: string;
  /** 条目类型。 */
  kind: 'policy' | 'answer' | 'sop' | 'method';
  /** 标题。 */
  title: string;
  /** 正文。 */
  content: string;
  /** 是否参与检索。 */
  enabled: boolean;
  /** 来源。 */
  source: 'human' | 'agent_proposed';
}

/** 空草稿，作为新建表单初始值。 */
export const emptyKnowledgeEntryDraft = (): KnowledgeEntryDraft => ({
  scope: 'global',
  scope_id: '',
  kind: 'policy',
  title: '',
  content: '',
  enabled: true,
  source: 'human',
});
