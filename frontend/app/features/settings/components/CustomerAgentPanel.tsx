import {
  Bot,
  Sparkles,
  Zap
} from 'lucide-react';
import React, { useCallback,useEffect,useState } from 'react';
import { SaveBar } from '../../../../shared/ui/SaveBar';
import { pickSettingsKeys } from '../state';
import { listAgentSkillSummaries } from '../api';
import type { AgentSkillSummary, SystemSettings } from '../api';
import type { SaveBarState } from '../../../../shared/ui/SaveBar';
import { useSettings } from '../hooks';
import { useCustomerAgent } from '../customerAgentHooks';
import { AIConfigEditor } from '../components/AIConfigEditor';
import { MCPServerList } from '../components/MCPServerList';
import { SettingsDisclosure } from '../components/SettingsDisclosure';

/** CustomerAgentPanelProps 描述聊天抽屉内客服配置面板的装配参数。 */
export interface CustomerAgentPanelProps {
  /** onNavigate 由外层提供时，模型与凭据依赖行可跳转到接入与通知页。 */
  onNavigate?: (tab: string) => void;
}

/** CardSaveResult 是一条卡片保存结果：标识卡片并记录是否成功。 */
interface CardSaveResult {
  /** id 是产生该结果的卡片标识。 */
  id: ConfigCardID;
  /** ok 表示本次提交是否成功。 */
  ok: boolean;
}

/** ConfigCardID 是独立保存的配置卡片标识。 */
type ConfigCardID = 'master' | 'scope' | 'mcp';

/** CONFIG_CARD_KEYS 是每张卡各自可写的配置键；保存时只提交本卡的键，互不覆盖。 */
const CONFIG_CARD_KEYS: Readonly<Record<ConfigCardID, readonly string[]>> = {
  master: ['ai_master_enabled'],
  scope: ['ai_scope_config', 'ai_knowledge_config', 'ai_policy_config'],
  mcp: ['mcp.servers'],
};

// CustomerAgentPanel 是聊天抽屉里的客服配置面板：AI 总闸、接管范围、出站 MCP 工具与能力档位。
// 每张卡各自保存，权限与归属由聊天页的账号上下文承担。模型与密钥在接入与通知页维护。
const CustomerAgentPanel: React.FC<CustomerAgentPanelProps> = ({ onNavigate }) => {
  // featureState 是 Settings Hook 提供的状态与动作集合，scope=ai 只保存 AI 行为字段。
  const {
    settings, loading, loadError, saveError,
    loadSettings, handleSave, setSettings,
  } = useSettings('ai');

  // agent 是能力档位区块的草稿与保存状态；是否运行仍由 AI 总闸统一决定。
  const {
    settings: agentSettings, loading: agentLoading, loadError: agentLoadError,
    saving: agentSaving, saveMessage: agentSaveMessage,
    load: loadAgentSettings, updateDraft: updateAgentDraft, submit: submitAgentSettings, resetSaveMessage: resetAgentSaveMessage,
  } = useCustomerAgent();

  // baseline 是最近一次已加载或已保存的配置快照，用于判断哪张卡被改脏；null 表示尚未取得基准。
  const [baseline, setBaseline] = useState<SystemSettings | null>(null);
  // skillSummaries 是动线 L1 摘要；null 表示读取中，空数组表示服务端没有动线。
  const [skillSummaries, setSkillSummaries] = useState<AgentSkillSummary[] | null>(null);
  // skillLoadFailed 表示动线摘要读取失败；为 true 时展示重试提示而不是「未配置」。
  const [skillLoadFailed, setSkillLoadFailed] = useState(false);

  // 动线摘要是一次性只读加载：失败不阻断配置面板，只在该区块内提示。
  useEffect(/* 当前 effect 在挂载时读取动线摘要并在卸载时取消。 */ () => {
    // controller 用于卸载时取消未完成的请求，避免过期响应写回。
    const controller = new AbortController();
    listAgentSkillSummaries({ signal: controller.signal })
      .then(/* 当前回调把成功的摘要写入状态；已取消的请求直接丢弃。 */ list => {
        if (controller.signal.aborted) return;
        setSkillSummaries(list);
        setSkillLoadFailed(false);
      })
      .catch(/* 当前回调在非取消场景记录失败，保留读取态文案。 */ (err: unknown) => {
        if (controller.signal.aborted) {
          return;
        }
        void err;
        setSkillLoadFailed(true);
      });
    return /* 当前回调取消在途请求。 */ () => controller.abort();
  }, []);
  // savingCard 是正在提交的卡片标识；同一时刻只允许一张卡提交，避免并发覆盖。
  const [savingCard, setSavingCard] = useState<ConfigCardID | null>(null);
  // cardResult 是最近一次卡片保存结果；成功提示展示 2 秒后清空。
  const [cardResult, setCardResult] = useState<CardSaveResult | null>(null);

  // 首次拿到配置、且加载结束后确立脏基准；刷新会把它置空以重新确立。
  useEffect(/* 当前副作用在配置就绪时确立卡片脏基准。 */ () => {
    if (!baseline && settings && !loading) setBaseline(settings);
  }, [baseline, settings, loading]);

  // isCardDirty 判断某张卡的内容是否与基准不同；无基准时一律视为未改。
  const isCardDirty = useCallback(/* 当前回调按键集合判断卡片是否被改脏。 */ (id: ConfigCardID): boolean => {
    if (!settings || !baseline) return false;
    // current 和 saved 是草稿与基准的按键视图，避免对联合类型做字符串下标。
    const current = settings as Record<string, unknown>;
    // saved 是基准快照的按键视图。
    const saved = baseline as Record<string, unknown>;
    return CONFIG_CARD_KEYS[id].some(/* key 是当前比对的配置键。 */ key => current[key] !== saved[key]);
  }, [settings, baseline]);

  // saveCard 只提交该卡自己的配置键，成功后把该卡的基准推进到当前草稿。
  const saveCard = useCallback(/* 当前回调提交单张卡的配置并刷新脏基准。 */ async (id: ConfigCardID): Promise<void> => {
    if (!settings || savingCard) return;
    setSavingCard(id);
    setCardResult(null);
    // saved 是本次提交是否成功；失败时该卡保存条常驻并提供重试。
    const saved = await handleSave({ silentSuccess: true, onlyKeys: CONFIG_CARD_KEYS[id] });
    setCardResult({ id, ok: saved });
    if (saved) {
      setBaseline(/* 只推进本卡的基准，其他卡保持脏状态。 */ previous => (
        previous ? { ...previous, ...pickSettingsKeys(settings, CONFIG_CARD_KEYS[id]) } : settings
      ));
    }
    setSavingCard(null);
  }, [settings, savingCard, handleSave]);

  // settleCard 在成功提示展示满 2 秒后清空该卡结果，让保存条回落为空闲。
  const settleCard = useCallback(/* 当前回调清空最近一次卡片保存结果。 */ () => setCardResult(null), []);

  // cardSaveBar 渲染卡片级保存条：未改且无反馈时不占位，改脏后才出现。
  const cardSaveBar = (id: ConfigCardID, label: string): React.ReactNode => {
    // state 是该卡保存条的四态：保存中优先，其次沿用最近一次提交结果。
    const state: SaveBarState = savingCard === id ? 'saving' : (cardResult?.id === id ? (cardResult.ok ? 'success' : 'error') : 'idle');
    if (state === 'idle' && !isCardDirty(id)) return null;
    return (
      <SaveBar
        state={state}
        onSave={/* 点击主按钮或失败态重试都重新提交本卡配置。 */ () => void saveCard(id)}
        label={label}
        scopeLabel={`${label}有未保存修改`}
        successMessage="已保存"
        errorMessage={/* 使用 Hook 捕获的具体失败原因，未取到时回落到通用文案。 */ saveError || '保存失败'}
        sticky={false}
        onSettled={settleCard}
      />
    );
  };

  // agentSaveBarState 是能力档位区块保存条的四态：保存中优先，其次沿用最近一次提交结果。
  const agentSaveBarState: SaveBarState = agentSaving
    ? 'saving'
    : agentSaveMessage?.type === 'error'
      ? 'error'
      : agentSaveMessage?.type === 'success'
        ? 'success'
        : 'idle';

  // settleAgentSaveBar 在成功提示停留结束后清空结果，让区块保存条回到待提交态。
  const settleAgentSaveBar = useCallback(/* 当前回调把能力档位保存条从成功态复位为空闲。 */ () => resetAgentSaveMessage(), [resetAgentSaveMessage]);

  if (!settings) {
    return (
      <div className="p-8 text-center text-gray-400 space-y-3">
        {loadError || (loading ? '加载配置中...' : '暂无配置')}
        {!loading && loadError && (
          <div>
            <button type="button" className="ios-btn-primary px-4 py-2 rounded-xl" onClick={loadSettings}>重新加载</button>
          </div>
        )}
      </div>
    );
  }

  return (
    <div className="space-y-3">
      {/* 设置区是附属配件：全部默认收起，展开后才占用空间。 */}
        <SettingsDisclosure
          icon={Sparkles}
          title="模型与凭据"
          description="按本地用户归属，已迁移到接入与通知页"
          tone="brand"
        >
          <div className="flex flex-col gap-3 rounded-xl bg-brand-50 p-4 sm:flex-row sm:items-center sm:justify-between">
            <p className="text-sm leading-6 text-brand-900">
              AI 模型与 API Key 由当前用户的共享凭据提供；修改后立即对当前用户的全部闲鱼账号生效。
            </p>
            <button
              type="button"
              onClick={/* 点击跳转到接入与通知页维护模型与密钥。 */ () => onNavigate?.('connectors')}
              className="ios-btn-primary whitespace-nowrap rounded-xl px-4 py-2 font-bold"
            >
              前往接入与通知页
            </button>
          </div>
        </SettingsDisclosure>

        {/* AI 客服可配置接管范围：边界/语料/策略三层 JSON，改完随 AI 配置保存即时生效。 */}
        <AIConfigEditor
          settings={settings}
          onChange={/* patch 是 AI 客服配置编辑区写回的字段，合并进当前草稿。 */ patch => setSettings({ ...settings, ...patch })}
          footer={cardSaveBar('scope', '保存接管范围')}
        />

        {/* AI 总闸：全局唯一总开关，关闭后所有账号的 AI 回复立即停止，不需要逐账号操作。 */}
        <SettingsDisclosure
          icon={Zap}
          title="AI 总闸"
          description="关闭后所有账号的 AI 回复立即停止，无需逐账号操作"
          tone="brand"
        >
          <label className="flex items-start gap-3 rounded-xl border border-brand-200 bg-brand-50 p-4 cursor-pointer">
            <input
              type="checkbox"
              className="mt-1"
              aria-label="启用 AI 自动回复"
              // 总闸未配置时按开启展示，与后端「缺省即开」的语义保持一致。
              checked={settings.ai_master_enabled !== false}
              onChange={/* 勾选变化更新 AI 总闸草稿；关闭后引擎对所有账号停止 AI 回复。 */ event => setSettings({ ...settings, ai_master_enabled: event.target.checked })}
            />
            <span>
              <span className="block text-sm font-bold text-brand-900">启用 AI 自动回复</span>
              <span className="mt-1 block text-xs leading-5 text-brand-800">
                关闭后所有账号的 AI 回复立即停止，无需逐账号操作；账号各自的开关值与砍价策略都会保留，重新打开总闸后按原设置恢复。
              </span>
            </span>
          </label>
          {cardSaveBar('master', '保存 AI 总闸')}
        </SettingsDisclosure>

        {/* MCP 服务器列表：名称 + 服务地址行编辑，序列化到 mcp.servers JSON 字符串。 */}
        <MCPServerList
          settings={settings}
          onChange={/* patch 是 MCP 列表写回的字段，合并进当前草稿。 */ patch => setSettings({ ...settings, ...patch })}
          footer={cardSaveBar('mcp', '保存 MCP 工具')}
        />

        {/* 能力档位：租户默认档位，未单独覆盖的账号按此生效；保存只提交档位本身。 */}
        <SettingsDisclosure
          icon={Bot}
          title="能力档位"
          description="无人监督、作用域锁定单个账号；是否运行随 AI 总闸统一生效"
          tone="brand"
        >
          <div className="space-y-5">
            {!agentSettings ? (
              <div className="p-6 text-center text-gray-400 space-y-3">
                {agentLoadError || (agentLoading ? '加载配置中...' : '暂无配置')}
                {!agentLoading && agentLoadError && (
                  <div>
                    <button type="button" className="ios-btn-primary px-4 py-2 rounded-xl" onClick={loadAgentSettings}>重新加载</button>
                  </div>
                )}
              </div>
            ) : (
              <>
                <div className="rounded-xl bg-brand-50 p-4">
                  <div className="font-bold text-gray-900">Agent 随 AI 统一开关生效</div>
                  <div className="text-xs text-gray-600 mt-1">
                    客服 Agent 不再有独立开关：AI 总闸与账号 AI 开关的组合结果，同时决定 AI 回复与客服 Agent 是否运行。
                    需要整体停用时关闭上方「AI 总闸」即可。
                  </div>
                </div>

                <div className="space-y-3">
                  <div className="text-sm font-bold text-gray-800">能力档位</div>
                  <div className="grid gap-3 md:grid-cols-3">
                    {agentSettings.presets.map(/* option 是服务端下发的当前档位选项。 */ option => (
                      <button
                        key={option.value}
                        type="button"
                        aria-pressed={agentSettings.preset === option.value}
                        onClick={/* 选中当前档位并写回草稿。 */ () => updateAgentDraft({ preset: option.value })}
                        className={`rounded-xl border p-4 text-left transition-colors ${agentSettings.preset === option.value ? 'border-brand-400 bg-brand-50' : 'border-gray-200 hover:border-gray-300'}`}
                      >
                        <span className="block text-sm font-bold text-gray-900">{option.label}</span>
                        <span className="mt-1 block text-xs leading-5 text-gray-600">{option.description}</span>
                      </button>
                    ))}
                  </div>
                  {agentSettings.presets.length === 0 && (
                    <p className="text-xs text-warning-700">服务端未下发档位名单，暂时无法切换档位，请确认服务端版本与本页面匹配。</p>
                  )}
                  <p className="text-xs leading-5 text-gray-500">
                    这里设置的是租户默认档位。单个卖家账号可在账号列表里单独覆盖，未覆盖的账号按此默认生效。
                    档位与能力内核一一对应，界面不另外维护一份工具清单。
                  </p>
                </div>

                <div className="space-y-3">
                  <div className="text-sm font-bold text-gray-800">技能与动线</div>
                  <p className="text-xs leading-5 text-gray-500">
                    动线是客服 Agent 可复用的处置流程。这里只列出名称与用途；具体步骤由 Agent 在需要时自行加载，不在界面展示。
                  </p>
                  {skillLoadFailed ? (
                    <p className="text-xs text-warning-700">动线列表读取失败，不影响上方配置，刷新页面可重试。</p>
                  ) : skillSummaries === null ? (
                    <p className="text-xs text-gray-500">读取中…</p>
                  ) : skillSummaries.length === 0 ? (
                    <p className="text-xs text-gray-500">当前版本未内置动线。</p>
                  ) : (
                    <ul className="space-y-2">
                      {skillSummaries.map(/* 当前回调渲染一条动线摘要，只含名称与用途。 */ summary => (
                        <li key={summary.name} className="rounded-xl border border-gray-200 p-3">
                          <span className="block text-sm font-medium text-gray-900">{summary.name}</span>
                          <span className="mt-1 block text-xs leading-5 text-gray-600">{summary.description}</span>
                        </li>
                      ))}
                    </ul>
                  )}
                </div>

                <SaveBar
                  state={agentSaveBarState}
                  onSave={/* 提交租户默认档位。 */ () => void submitAgentSettings()}
                  label="保存"
                  scopeLabel="保存客服 Agent 配置"
                  successMessage={agentSaveMessage?.type === 'success' ? agentSaveMessage.text : '客服 Agent 配置已保存'}
                  errorMessage={agentSaveMessage?.type === 'error' ? agentSaveMessage.text : '保存客服 Agent 配置失败'}
                  sticky={false}
                  onSettled={settleAgentSaveBar}
                />
              </>
            )}
          </div>
        </SettingsDisclosure>
    </div>
  );
};

export default CustomerAgentPanel;
