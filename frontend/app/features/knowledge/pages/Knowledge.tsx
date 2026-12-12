import { BookOpen, Pencil, Plus, RefreshCw, Save, Trash2, X } from 'lucide-react';
import React from 'react';
import { createKnowledgeEntry, deleteKnowledgeEntry, rebuildKnowledgeIndex, updateKnowledgeEntry } from '../api';
import { emptyKnowledgeEntryDraft, type KnowledgeEntry, type KnowledgeEntryDraft } from '../models';
import { useKnowledgeEntries } from '../hooks';

/** KnowledgeProps 描述知识库页面的渲染上下文。 */
export interface KnowledgeProps {
  /** embedded 表示作为聊天抽屉页签渲染，收紧标题与表单列宽以适配窄容器。 */
  embedded?: boolean;
}

// Knowledge 渲染知识库条目的分组列表与编辑表单。
const Knowledge: React.FC<KnowledgeProps> = ({ embedded = false }) => {
  // state 是条目列表 Hook 的状态与刷新动作。
  const { entries, loading, error, reload } = useKnowledgeEntries();
  // draft 是当前编辑草稿；null 表示未在编辑。
  const [draft, setDraft] = React.useState<KnowledgeEntryDraft | null>(null);
  // editingID 是正在编辑的条目主键；0 表示新建。
  const [editingID, setEditingID] = React.useState<number>(0);
  // saving 表示保存请求进行中。
  const [saving, setSaving] = React.useState(false);
  // message 是操作结果提示。
  const [message, setMessage] = React.useState('');

  // startCreate 打开新建表单。
  const startCreate = () => {
    setDraft(emptyKnowledgeEntryDraft());
    setEditingID(0);
    setMessage('');
  };

  // startEdit 打开某条目的编辑表单。
  const startEdit = (entry: KnowledgeEntry) => {
    setDraft({
      scope: entry.scope, scope_id: entry.scope_id, kind: entry.kind,
      title: entry.title, content: entry.content, enabled: entry.enabled, source: entry.source,
    });
    setEditingID(entry.id);
    setMessage('');
  };

  // cancelEdit 关闭表单。
  const cancelEdit = () => {
    setDraft(null);
    setEditingID(0);
  };

  // submit 保存草稿。
  const submit = async () => {
    if (!draft || saving) return;
    setSaving(true);
    setMessage('');
    try {
      if (editingID > 0) {
        await updateKnowledgeEntry(editingID, draft);
      } else {
        await createKnowledgeEntry(draft);
      }
      setDraft(null);
      setEditingID(0);
      setMessage('已保存');
      await reload();
    } catch (saveError /* 保存失败原因 */) {
      console.error('保存知识条目失败:', saveError);
      setMessage('保存失败，请重试。');
    } finally {
      setSaving(false);
    }
  };

  // remove 删除条目。
  const remove = async (entry: KnowledgeEntry) => {
    if (!window.confirm(`确认删除知识条目「${entry.title || entry.content.slice(0, 12)}」？`)) return;
    try {
      await deleteKnowledgeEntry(entry.id);
      setMessage('已删除');
      await reload();
    } catch (deleteError /* 删除失败原因 */) {
      console.error('删除知识条目失败:', deleteError);
      setMessage('删除失败，请重试。');
    }
  };

  // rebuild 全量重建向量索引：先清空派生索引，再按当前 embedding 配置重新向量化全部启用条目。
  const rebuild = async () => {
    if (!window.confirm('确认重建知识索引？会清空并重新向量化全部启用条目，知识条目本身不受影响。')) return;
    try {
      /** rebuilt 是本次已向量化的条目数。 */
      const rebuilt = await rebuildKnowledgeIndex();
      setMessage(`索引重建完成，已向量化 ${rebuilt} 条。`);
    } catch (rebuildError /* 重建失败原因 */) {
      console.error('重建知识索引失败:', rebuildError);
      setMessage('重建失败：请先配置 embedding 模型（ai_embedding_model）后重试。');
    }
  };

  return (
    <div className="space-y-6 animate-fade-in">
      <div className={`flex flex-col gap-4 ${embedded ? '' : 'md:flex-row md:justify-between md:items-end'}`}>
        <div>
          <h2 className={`${embedded ? 'text-lg' : 'text-4xl'} font-extrabold text-gray-900 tracking-tight`}>知识库</h2>
          <p className="text-gray-500 mt-2 font-medium">通用政策、个性化回答与沟通 SOP 集中维护，供客服检索注入。</p>
        </div>
        <div className={`flex items-center gap-3 ${embedded ? 'flex-wrap' : ''}`}>
          <button onClick={rebuild} className="px-4 py-3 bg-gray-100 hover:bg-gray-200 rounded-2xl font-bold text-gray-700 flex items-center gap-2" >
            <RefreshCw className="w-5 h-5" />
            重建索引
          </button>
          <button onClick={startCreate} className="px-4 py-3 bg-gray-900 hover:bg-gray-800 rounded-2xl font-bold text-white flex items-center gap-2">
            <Plus className="w-5 h-5" />
            新建条目
          </button>
        </div>
      </div>

      {error && <div className="rounded-2xl bg-danger-50 text-danger-700 px-4 py-3 text-sm">{error}</div>}
      {message && <div className="rounded-2xl bg-gray-100 text-gray-700 px-4 py-3 text-sm">{message}</div>}

      {draft && (
        <div className="rounded-3xl border border-gray-200 bg-white p-6 space-y-4">
          <h3 className="text-lg font-bold text-gray-900">{editingID > 0 ? '编辑条目' : '新建条目'}</h3>
          <div className={`grid gap-4 ${embedded ? '' : 'md:grid-cols-2'}`}>
            <label className="text-sm text-gray-600">作用域
              <select aria-label="作用域" className="mt-1 w-full rounded-xl border border-gray-200 px-3 py-2" value={draft.scope} onChange={/* 处理作用域变更 */ e => setDraft({ ...draft, scope: e.target.value as KnowledgeEntryDraft['scope'] })}>
                <option value="global">全局</option>
                <option value="account">账号</option>
                <option value="product">货品</option>
              </select>
            </label>
            <label className="text-sm text-gray-600">作用域标识
              <input aria-label="作用域标识" className="mt-1 w-full rounded-xl border border-gray-200 px-3 py-2" value={draft.scope_id} onChange={/* 处理作用域标识变更 */ e => setDraft({ ...draft, scope_id: e.target.value })} />
            </label>
            <label className="text-sm text-gray-600">类型
              <select aria-label="类型" className="mt-1 w-full rounded-xl border border-gray-200 px-3 py-2" value={draft.kind} onChange={/* 处理类型变更 */ e => setDraft({ ...draft, kind: e.target.value as KnowledgeEntryDraft['kind'] })}>
                <option value="policy">政策</option>
                <option value="answer">回答</option>
                <option value="sop">SOP</option>
                <option value="method">方法</option>
              </select>
            </label>
            <label className="text-sm text-gray-600">启用
              <select aria-label="启用" className="mt-1 w-full rounded-xl border border-gray-200 px-3 py-2" value={draft.enabled ? 'yes' : 'no'} onChange={/* 处理启用状态变更 */ e => setDraft({ ...draft, enabled: e.target.value === 'yes' })}>
                <option value="yes">启用</option>
                <option value="no">停用</option>
              </select>
            </label>
            <label className="text-sm text-gray-600 md:col-span-2">标题
              <input aria-label="标题" className="mt-1 w-full rounded-xl border border-gray-200 px-3 py-2" value={draft.title} onChange={/* 处理标题变更 */ e => setDraft({ ...draft, title: e.target.value })} />
            </label>
            <label className="text-sm text-gray-600 md:col-span-2">正文
              <textarea aria-label="正文" className="mt-1 w-full rounded-xl border border-gray-200 px-3 py-2" rows={3} value={draft.content} onChange={/* 处理正文变更 */ e => setDraft({ ...draft, content: e.target.value })} />
            </label>
          </div>
          <div className="flex items-center gap-3">
            <button onClick={submit} disabled={saving} className="px-4 py-2.5 bg-gray-900 hover:bg-gray-800 disabled:opacity-50 rounded-xl font-bold text-white flex items-center gap-2">
              <Save className="w-4 h-4" />
              {saving ? '保存中…' : '保存'}
            </button>
            <button onClick={cancelEdit} className="px-4 py-2.5 bg-gray-100 hover:bg-gray-200 rounded-xl font-bold text-gray-700 flex items-center gap-2">
              <X className="w-4 h-4" />
              取消
            </button>
          </div>
        </div>
      )}

      <div className="rounded-3xl border border-gray-200 bg-white p-6">
        <h3 className="text-lg font-bold text-gray-900 mb-4 flex items-center gap-2">
          <BookOpen className="w-5 h-5" />
          条目列表
        </h3>
        {loading ? (
          <p className="text-sm text-gray-500">加载中…</p>
        ) : entries.length === 0 ? (
          <p className="text-sm text-gray-500">还没有知识条目。</p>
        ) : (
          <div className="divide-y divide-gray-100">
            {entries.map(/* 渲染单条知识 */ entry => (
              <div key={entry.id} className="py-4 flex flex-col md:flex-row md:items-center justify-between gap-3">
                <div>
                  <p className="font-bold text-gray-900">{entry.title || '未命名条目'} <span className="text-xs text-gray-400">{entry.scope}{entry.scope_id ? ':' + entry.scope_id : ''} · {entry.kind}</span></p>
                  <p className="text-sm text-gray-500 line-clamp-2">{entry.content}</p>
                  <p className="text-xs text-gray-400">{entry.enabled ? '启用' : '停用'} · {entry.source}</p>
                </div>
                <div className="flex items-center gap-2">
                  <button onClick={/* 处理编辑 */ () => startEdit(entry)} className="px-3 py-2 bg-gray-100 hover:bg-gray-200 rounded-xl text-sm font-bold text-gray-700 flex items-center gap-1">
                    <Pencil className="w-4 h-4" />
                    编辑
                  </button>
                  <button onClick={/* 处理删除 */ () => remove(entry)} className="px-3 py-2 bg-danger-50 hover:bg-danger-100 rounded-xl text-sm font-bold text-danger-700 flex items-center gap-1">
                    <Trash2 className="w-4 h-4" />
                    删除
                  </button>
                </div>
              </div>
            ))}
          </div>
        )}
      </div>
    </div>
  );
};

export default Knowledge;
