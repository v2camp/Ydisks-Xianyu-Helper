import React, { useEffect,useState } from 'react';
import { Clock, Plus, Trash2 } from 'lucide-react';
import type { SystemSettings } from '../api';
import { useSlaAccountOptions } from '../slaHooks';
import { DEFAULT_DELIVERY_SLA_CONFIG,parseDeliverySlaConfig,serializeDeliverySlaConfig } from '../slaState';
import type { DeliverySlaConfig } from '../slaState';

// DeliverySlaConfigCardProps 描述系统设置页发货 SLA 配置卡的受控输入。
interface DeliverySlaConfigCardProps {
  /** settings 是当前系统配置草稿，SLA 原文保存在 delivery_sla_config。 */
  settings: SystemSettings;
  /** onChange 把 SLA JSON 补丁写回系统配置草稿，由页级保存条统一提交。 */
  onChange: (patch: Partial<SystemSettings>) => void;
}

/** DeliverySlaConfigCard 渲染安全阀门区的发货 SLA 卡；只改草稿，不发请求也不自行保存。 */
export const DeliverySlaConfigCard: React.FC<DeliverySlaConfigCardProps> = ({ settings, onChange }) => {
  // slaParse 是 delivery_sla_config 原文的解析结果，invalid 时展示告警。
  const slaParse = parseDeliverySlaConfig(settings.delivery_sla_config);
  // config 是当前展示与编辑的 SLA 配置，非法原文回退为默认值。
  const config = slaParse.config;
  // accountState 是账号下拉的加载状态，失败时只禁用账号覆盖区。
  const accountState = useSlaAccountOptions();
  // accounts 是当前可添加为覆盖行的账号选项。
  const accounts = accountState.accounts;
  // accountsLoading 表示账号选项仍在读取中。
  const accountsLoading = accountState.loading;
  // accountsError 是账号读取失败原因，空字符串表示读取正常。
  const accountsError = accountState.error;
  // repairedRaw 记录非法原文回写后的合法 JSON，供受控刷新后继续展示告警。
  const [repairedRaw, setRepairedRaw] = useState<string | null>(null);
  // overridesExpanded 表示账号覆盖区是否展开，默认收起时只展示摘要行；展开后才显示逐行编辑。
  const [overridesExpanded, setOverridesExpanded] = useState(false);

  useEffect(/* 本 effect 在非法原文首次读入时写回合法默认草稿，页面告警继续保留。 */ () => {
    if (!slaParse.invalid) {
      // 原文已变为其他合法值时清掉旧告警标记，避免提示常驻。
      setRepairedRaw(/* current 是上次的回写原文，原文未变时保留提示标记。 */ current => current === settings.delivery_sla_config ? current : null);
      return;
    }
    // repaired 是回写用的合法默认配置 JSON。
    const repaired = serializeDeliverySlaConfig(DEFAULT_DELIVERY_SLA_CONFIG);
    setRepairedRaw(repaired);
    onChange({ delivery_sla_config: repaired });
  }, [settings.delivery_sla_config, slaParse.invalid, onChange]);

  // showInvalidNotice 在原文非法或刚刚回写为合法默认原文时为真。
  const showInvalidNotice = slaParse.invalid || repairedRaw === settings.delivery_sla_config;

  // applySlaConfig 把完整 SLA 配置序列化为 JSON 补丁写回系统设置草稿。
  const applySlaConfig = (next: DeliverySlaConfig): void => {
    onChange({ delivery_sla_config: serializeDeliverySlaConfig(next) });
  };
  // applySlaPatch 把字段补丁合并进当前 SLA 配置后写回草稿。
  const applySlaPatch = (patch: Partial<DeliverySlaConfig>): void => {
    // next 是合并补丁后的完整 SLA 配置。
    const next = { ...config, ...patch };
    applySlaConfig(next);
  };
  // setDefaultMinutes 把默认分钟数归一为非负整数后写回草稿。
  const setDefaultMinutes = (value: number): void => {
    // minutes 是归一后的分钟数，非有限数或负值回到 0。
    const minutes = Number.isFinite(value) && value >= 0 ? Math.floor(value) : 0;
    applySlaPatch({ default_minutes: minutes });
  };
  // removeAccountOverride 从给定配置中移除账号覆盖，返回新配置供迁移链使用。
  const removeAccountOverride = (current: DeliverySlaConfig, cookieId: string): DeliverySlaConfig => {
    // next 是复制覆盖表后的配置，不修改系统草稿中的原对象。
    const next = { ...current, per_account: { ...current.per_account } };
    delete next.per_account[cookieId];
    return next;
  };
  // upsertAccountOverride 在给定配置中写入账号覆盖，返回新配置供迁移链使用。
  const upsertAccountOverride = (current: DeliverySlaConfig, cookieId: string, minutes: number): DeliverySlaConfig => {
    // nextMinutes 是归一后的覆盖分钟数，非有限数或负值回到 0。
    const nextMinutes = Number.isFinite(minutes) && minutes >= 0 ? Math.floor(minutes) : 0;
    return { ...current, per_account: { ...current.per_account, [cookieId]: nextMinutes } };
  };

  // overrideRows 是按插入顺序展开的账号覆盖行。
  const overrideRows = Object.entries(config.per_account);
  // usedCookieIds 是已被覆盖行占用的账号标识集合，防止重复添加。
  const usedCookieIds = new Set(overrideRows.map(/* entry 是账号覆盖键值对。 */ entry => entry[0]));
  // availableAccounts 是仍可添加为覆盖行的账号选项。
  const availableAccounts = accounts.filter(/* account 是待筛选的账号选项。 */ account => !usedCookieIds.has(account.cookie_id));
  // overrideDisabled 表示账号覆盖区只读，账号读取中或失败时均禁用。
  const overrideDisabled = accountsLoading || Boolean(accountsError);

  // addOverrideRow 为第一个尚未覆盖的账号新增一行覆盖配置，分钟数沿用默认值。
  const addOverrideRow = (): void => {
    // next 是待新增覆盖的账号选项，无可用账号时不新增。
    const next = availableAccounts[0];
    if (!next) return;
    applySlaConfig(upsertAccountOverride(config, next.cookie_id, config.default_minutes));
  };

  return (
    <div className="ios-card rounded-xl p-6 bg-white space-y-5">
      <div className="flex items-start gap-2">
        <div className="p-1.5 rounded-lg bg-brand-500 text-white mt-0.5">
          <Clock className="w-4 h-4" />
        </div>
        <div>
          <h4 className="text-sm font-bold text-gray-800">发货 SLA</h4>
          <p className="text-xs text-gray-500 mt-0.5">按付款时间计算发货时限</p>
        </div>
      </div>

      {showInvalidNotice && (
        <p className="text-xs font-medium text-danger-600">配置 JSON 非法，已回退默认值；保存后覆盖为合法 JSON。</p>
      )}

      <div className="space-y-2">
        <label className="block text-sm font-bold text-gray-800" htmlFor="delivery-sla-default-minutes">默认分钟数</label>
        <input
          id="delivery-sla-default-minutes"
          type="number"
          min={0}
          value={config.default_minutes}
          onChange={/* defaultMinutesChange 同步默认分钟数草稿，非法输入归一为 0。 */ event => setDefaultMinutes(Number(event.target.value))}
          className="w-full max-w-xs ios-input px-4 py-3 rounded-xl"
        />
        <p className="text-xs text-gray-500">单位：分钟；0=关闭。剩余不足 20% 时倒计时变黄，超时变红。</p>
      </div>

      <div className="space-y-3">
        <div className="flex items-center justify-between gap-3">
          <div className="flex items-center gap-2">
            <h5 className="text-sm font-bold text-gray-800">账号覆盖</h5>
            <span className="text-xs text-gray-500">{overrideRows.length} 个账号已覆盖</span>
          </div>
          <button
            type="button"
            onClick={/* toggleOverrides 切换账号覆盖区折叠态，只影响本地展示不改变草稿。 */ () => setOverridesExpanded(/* current 是切换前的展开状态，取反后更新折叠态。 */ current => !current)}
            aria-expanded={overridesExpanded}
            aria-controls="delivery-sla-overrides"
            aria-label={overridesExpanded ? '收起账号覆盖' : '展开账号覆盖'}
            className="rounded-lg px-3 py-2 text-xs font-bold text-gray-700 transition-colors hover:bg-gray-100"
          >
            {overridesExpanded ? '收起' : '展开'}
          </button>
        </div>
        {accountsError && (
          <p className="text-xs font-medium text-danger-600">账号加载失败：{accountsError}</p>
        )}
        {overridesExpanded && (
          <div id="delivery-sla-overrides" className="space-y-3">
            <div className="flex items-center justify-between">
              <button
                type="button"
                onClick={addOverrideRow}
                disabled={overrideDisabled || availableAccounts.length === 0}
                className="inline-flex items-center gap-1 rounded-lg bg-gray-100 px-3 py-2 text-xs font-bold text-gray-700 transition-colors hover:bg-gray-200 disabled:opacity-50"
              >
                <Plus className="w-3.5 h-3.5" />
                添加账号覆盖
              </button>
            </div>
            {overrideRows.length === 0 && (
              <p className="text-xs text-gray-500">暂无账号覆盖，全部账号使用默认分钟数。</p>
            )}
            {overrideRows.map(/* entry 是当前编辑中的账号覆盖行。 */ ([cookieId, minutes]) => (
              <div key={cookieId} className="flex items-center gap-3 rounded-xl border border-gray-200 bg-gray-50/70 p-3">
                <select
                  aria-label={`账号覆盖 ${cookieId}`}
                  value={cookieId}
                  disabled={overrideDisabled}
                  onChange={/* accountChange 将当前覆盖行迁移到新账号，删除与写入合并为一条补丁。 */ event => {
                    // nextCookieId 是迁移后的账号标识，空值忽略。
                    const nextCookieId = event.target.value;
                    if (!nextCookieId) return;
                    applySlaConfig(upsertAccountOverride(removeAccountOverride(config, cookieId), nextCookieId, minutes));
                  }}
                  className="ios-input px-3 py-2 rounded-xl text-sm min-w-0 flex-1"
                >
                  <option value={cookieId}>{accounts.find(/* account 是用于展示名称的账号选项。 */ account => account.cookie_id === cookieId)?.label || cookieId}</option>
                  {availableAccounts.map(/* account 是仍可迁移的账号选项。 */ account => (
                    <option key={account.cookie_id} value={account.cookie_id}>{account.label}</option>
                  ))}
                </select>
                <input
                  type="number"
                  min={0}
                  aria-label={`覆盖分钟数 ${cookieId}`}
                  value={minutes}
                  disabled={overrideDisabled}
                  onChange={/* minutesChange 同步当前账号的覆盖分钟数草稿。 */ event => applySlaConfig(upsertAccountOverride(config, cookieId, Number(event.target.value)))}
                  className="w-28 ios-input px-3 py-2 rounded-xl text-sm"
                />
                <button
                  type="button"
                  onClick={/* removeRow 删除当前账号覆盖行。 */ () => applySlaConfig(removeAccountOverride(config, cookieId))}
                  disabled={overrideDisabled}
                  aria-label={`删除账号覆盖 ${cookieId}`}
                  className="rounded-lg p-2 text-danger-500 transition-colors hover:bg-danger-100"
                >
                  <Trash2 className="w-4 h-4" />
                </button>
              </div>
            ))}
          </div>
        )}
      </div>
    </div>
  );
};
