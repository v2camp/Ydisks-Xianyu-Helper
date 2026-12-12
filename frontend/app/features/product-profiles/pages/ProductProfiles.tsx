import { Boxes, Pencil, Plus, Save, Trash2, X } from 'lucide-react';
import React from 'react';
import { bindProductProfileItem, createProductProfile, deleteProductProfile, updateProductProfile } from '../api';
import { emptyProductProfileDraft, type ProductProfile, type ProductProfileDraft } from '../models';
import { useProductProfiles } from '../hooks';

// formatPolicy 把底价策略格式化为列表摘要。
const formatPolicy = (profile: ProductProfile): string => {
  if (profile.min_price_mode === 'percent') return `最多优惠 ${profile.min_price_value}%`;
  if (profile.min_price_mode === 'amount') return `最多优惠 ${(profile.min_price_value / 100).toFixed(2)} 元`;
  return `底价 ${(profile.min_price_value / 100).toFixed(2)} 元`;
};

/** ProductProfilesProps 描述货品档案页面的渲染上下文。 */
export interface ProductProfilesProps {
  /** embedded 表示作为聊天抽屉页签渲染，收紧标题与表单列宽以适配窄容器。 */
  embedded?: boolean;
}

// ProductProfiles 渲染货品档案列表与编辑表单。
const ProductProfiles: React.FC<ProductProfilesProps> = ({ embedded = false }) => {
  // state 是档案列表 Hook 的状态与刷新动作。
  const { profiles, loading, error, reload } = useProductProfiles();
  // draft 是当前编辑草稿；null 表示未在编辑。
  const [draft, setDraft] = React.useState<ProductProfileDraft | null>(null);
  // editingID 是正在编辑的档案主键；0 表示新建。
  const [editingID, setEditingID] = React.useState<number>(0);
  // saving 表示保存请求进行中。
  const [saving, setSaving] = React.useState(false);
  // message 是操作结果提示。
  const [message, setMessage] = React.useState('');
  // bindingItem 是绑定表单里的货架商品标识。
  const [bindingItem, setBindingItem] = React.useState('');
  // bindingCookie 是绑定表单里的账号标识。
  const [bindingCookie, setBindingCookie] = React.useState('');
  // bindingProfileID 是绑定表单选中的档案主键；与编辑目标分开，避免保存时写错记录。
  const [bindingProfileID, setBindingProfileID] = React.useState<number>(0);

  // startCreate 打开新建表单。
  const startCreate = () => {
    setDraft(emptyProductProfileDraft());
    setEditingID(0);
    setMessage('');
  };

  // startEdit 打开某条档案的编辑表单。
  const startEdit = (profile: ProductProfile) => {
    setDraft({
      code: profile.code,
      name: profile.name,
      card_id: profile.card_id,
      specs_json: profile.specs_json,
      delivery_json: profile.delivery_json,
      after_sales: profile.after_sales,
      min_price_mode: profile.min_price_mode,
      min_price_value: profile.min_price_value,
      enabled: profile.enabled,
    });
    setEditingID(profile.id);
    setMessage('');
  };

  // cancelEdit 关闭表单。
  const cancelEdit = () => {
    setDraft(null);
    setEditingID(0);
  };

  // submit 保存草稿；失败时保留表单并提示。
  const submit = async () => {
    if (!draft || saving) return;
    setSaving(true);
    setMessage('');
    try {
      if (editingID > 0) {
        await updateProductProfile(editingID, draft);
      } else {
        await createProductProfile(draft);
      }
      setDraft(null);
      setEditingID(0);
      setMessage('已保存');
      await reload();
    } catch (saveError /* 保存失败原因 */) {
      console.error('保存货品档案失败:', saveError);
      setMessage('保存失败，请重试。');
    } finally {
      setSaving(false);
    }
  };

  // remove 删除档案。
  const remove = async (profile: ProductProfile) => {
    if (!window.confirm(`确认删除货品档案「${profile.name}」？`)) return;
    try {
      await deleteProductProfile(profile.id);
      setMessage('已删除');
      await reload();
    } catch (deleteError /* 删除失败原因 */) {
      console.error('删除货品档案失败:', deleteError);
      setMessage('删除失败，请重试。');
    }
  };

  // bind 把货架商品绑定到当前档案。
  const bind = async (profileID: number) => {
    if (!bindingCookie.trim() || !bindingItem.trim()) {
      setMessage('绑定需要账号标识与商品标识。');
      return;
    }
    try {
      await bindProductProfileItem(profileID, { cookie_id: bindingCookie.trim(), item_id: bindingItem.trim(), enabled: true });
      setBindingCookie('');
      setBindingItem('');
      setMessage('已绑定');
    } catch (bindError /* 绑定失败原因 */) {
      console.error('绑定商品失败:', bindError);
      setMessage('绑定失败，请重试。');
    }
  };

  return (
    <div className="space-y-6 animate-fade-in">
      <div className={`flex flex-col gap-4 ${embedded ? '' : 'md:flex-row md:justify-between md:items-end'}`}>
        <div>
          <h2 className={`${embedded ? 'text-lg' : 'text-4xl'} font-extrabold text-gray-900 tracking-tight`}>货品档案</h2>
          <p className="text-gray-500 mt-2 font-medium">把货的构成、发货、售后与底价固定下来，不随货架商品上下架丢失。</p>
        </div>
        <button onClick={startCreate} className={`${embedded ? 'w-full justify-center' : ''} px-4 py-3 bg-gray-900 hover:bg-gray-800 rounded-2xl font-bold text-white flex items-center gap-2 transition-colors`}>
          <Plus className="w-5 h-5" />
          新建档案
        </button>
      </div>

      {error && <div className="rounded-2xl bg-danger-50 text-danger-700 px-4 py-3 text-sm">{error}</div>}
      {message && <div className="rounded-2xl bg-gray-100 text-gray-700 px-4 py-3 text-sm">{message}</div>}

      {draft && (
        <div className="rounded-3xl border border-gray-200 bg-white p-6 space-y-4">
          <h3 className="text-lg font-bold text-gray-900">{editingID > 0 ? '编辑档案' : '新建档案'}</h3>
          <div className={`grid gap-4 ${embedded ? '' : 'md:grid-cols-2'}`}>
            <label className="text-sm text-gray-600">货品编码
              <input aria-label="货品编码" className="mt-1 w-full rounded-xl border border-gray-200 px-3 py-2" value={draft.code} onChange={/* 处理输入变更 */ e => setDraft({ ...draft, code: e.target.value })} />
            </label>
            <label className="text-sm text-gray-600">名称
              <input aria-label="货品名称" className="mt-1 w-full rounded-xl border border-gray-200 px-3 py-2" value={draft.name} onChange={/* 处理输入变更 */ e => setDraft({ ...draft, name: e.target.value })} />
            </label>
            <label className="text-sm text-gray-600">关联卡券 ID
              <input className="mt-1 w-full rounded-xl border border-gray-200 px-3 py-2" value={draft.card_id ?? ''} onChange={/* 处理输入变更 */ e => setDraft({ ...draft, card_id: e.target.value ? Number(e.target.value) : undefined })} />
            </label>
            <label className="text-sm text-gray-600">底价策略
              <select className="mt-1 w-full rounded-xl border border-gray-200 px-3 py-2" value={draft.min_price_mode} onChange={/* 处理输入变更 */ e => setDraft({ ...draft, min_price_mode: e.target.value as ProductProfileDraft['min_price_mode'] })}>
                <option value="percent">按百分比</option>
                <option value="amount">按金额（分）</option>
                <option value="fixed">固定底价（分）</option>
              </select>
            </label>
            <label className="text-sm text-gray-600">策略取值
              <input aria-label="策略取值" type="number" className="mt-1 w-full rounded-xl border border-gray-200 px-3 py-2" value={draft.min_price_value} onChange={/* 处理输入变更 */ e => setDraft({ ...draft, min_price_value: Number(e.target.value) || 0 })} />
            </label>
            <label className="text-sm text-gray-600">启用
              <select className="mt-1 w-full rounded-xl border border-gray-200 px-3 py-2" value={draft.enabled ? 'yes' : 'no'} onChange={/* 处理输入变更 */ e => setDraft({ ...draft, enabled: e.target.value === 'yes' })}>
                <option value="yes">启用</option>
                <option value="no">停用</option>
              </select>
            </label>
            <label className="text-sm text-gray-600 md:col-span-2">构成与属性（JSON）
              <textarea className="mt-1 w-full rounded-xl border border-gray-200 px-3 py-2" rows={2} value={draft.specs_json} onChange={/* 处理输入变更 */ e => setDraft({ ...draft, specs_json: e.target.value })} />
            </label>
            <label className="text-sm text-gray-600 md:col-span-2">发货与售后（JSON）
              <textarea className="mt-1 w-full rounded-xl border border-gray-200 px-3 py-2" rows={2} value={draft.delivery_json} onChange={/* 处理输入变更 */ e => setDraft({ ...draft, delivery_json: e.target.value })} />
            </label>
            <label className="text-sm text-gray-600 md:col-span-2">售后口径
              <textarea className="mt-1 w-full rounded-xl border border-gray-200 px-3 py-2" rows={2} value={draft.after_sales} onChange={/* 处理输入变更 */ e => setDraft({ ...draft, after_sales: e.target.value })} />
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
          <Boxes className="w-5 h-5" />
          档案列表
        </h3>
        {loading ? (
          <p className="text-sm text-gray-500">加载中…</p>
        ) : profiles.length === 0 ? (
          <p className="text-sm text-gray-500">还没有货品档案。</p>
        ) : (
          <div className="divide-y divide-gray-100">
            {profiles.map(/* 渲染单条档案 */ profile => (
              <div key={profile.id} className="py-4 flex flex-col md:flex-row md:items-center justify-between gap-3">
                <div>
                  <p className="font-bold text-gray-900">{profile.name} <span className="text-xs text-gray-400">{profile.code}</span></p>
                  <p className="text-sm text-gray-500">{formatPolicy(profile)} · {profile.enabled ? '启用' : '停用'}</p>
                </div>
                <div className="flex items-center gap-2">
                  <button onClick={/* 处理点击动作 */ () => startEdit(profile)} className="px-3 py-2 bg-gray-100 hover:bg-gray-200 rounded-xl text-sm font-bold text-gray-700 flex items-center gap-1">
                    <Pencil className="w-4 h-4" />
                    编辑
                  </button>
                  <button onClick={/* 处理点击动作 */ () => remove(profile)} className="px-3 py-2 bg-danger-50 hover:bg-danger-100 rounded-xl text-sm font-bold text-danger-700 flex items-center gap-1">
                    <Trash2 className="w-4 h-4" />
                    删除
                  </button>
                </div>
              </div>
            ))}
          </div>
        )}
      </div>

      <div className="rounded-3xl border border-gray-200 bg-white p-6 space-y-3">
        <h3 className="text-lg font-bold text-gray-900">绑定货架商品</h3>
        <p className="text-sm text-gray-500">商品复制或重新上架后，只需把新 item 绑到同一档案。</p>
        <div className={`grid gap-3 ${embedded ? '' : 'md:grid-cols-3'}`}>
          <input placeholder="账号标识" className="rounded-xl border border-gray-200 px-3 py-2" value={bindingCookie} onChange={/* 处理输入变更 */ e => setBindingCookie(e.target.value)} />
          <input placeholder="商品标识" className="rounded-xl border border-gray-200 px-3 py-2" value={bindingItem} onChange={/* 处理输入变更 */ e => setBindingItem(e.target.value)} />
          <select aria-label="绑定档案" className="rounded-xl border border-gray-200 px-3 py-2" value={bindingProfileID} onChange={/* 处理输入变更 */ e => setBindingProfileID(Number(e.target.value))}>
            <option value={0}>选择档案</option>
            {profiles.map(/* 渲染单条档案 */ profile => <option key={profile.id} value={profile.id}>{profile.name}</option>)}
          </select>
        </div>
        <button onClick={/* 处理点击动作 */ () => bindingProfileID > 0 && bind(bindingProfileID)} disabled={bindingProfileID <= 0} className="px-4 py-2.5 bg-gray-900 hover:bg-gray-800 disabled:opacity-50 rounded-xl font-bold text-white">
          绑定
        </button>
      </div>
    </div>
  );
};

export default ProductProfiles;
