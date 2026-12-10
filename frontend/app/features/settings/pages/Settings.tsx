import {
  Database,
  Eye,EyeOff,
  Hourglass,
  LockKeyhole,
  PlugZap,
  RefreshCw,
  Settings as SettingsIcon,
  ShieldCheck,
  UserRound,
} from 'lucide-react';
import React, { useCallback,useState } from 'react';
import { SaveBar } from '../../../../shared/ui/SaveBar';
import type { SaveBarState } from '../../../../shared/ui/SaveBar';
import type { SystemSettings } from '../api';
import { BACKUP_INTERVAL_OPTIONS, LOG_LEVELS } from '../constants';
import { DeliveryGuardCard } from '../components/DeliveryGuardCard';
import { DeliverySlaConfigCard } from '../components/DeliverySlaConfigCard';
import { MCPServiceCard } from '../components/MCPServiceCard';
import { useSettings } from '../hooks';

// Settings 展示系统配置与登录凭据编辑页面；对外 MCP 服务（入站）即时保存，AI 相关配置在客服 Agent 页。
const Settings: React.FC = () => {
  // featureState 是 Settings Hook 提供的状态与动作集合，scope=system 只保存系统白名单字段。
  const {
    settings, loading, loadError, saveError,
    showCaptchaSecret, showCurrentPassword, showNewPassword, credentialsSaving, credentialsMessage,
    credentials, loadSettings, handleSave, handleCredentialsSave,
    setSettings, setShowCaptchaSecret, setShowCurrentPassword,
    setShowNewPassword, setCredentials,
  } = useSettings('system');

  // saveBarState 是页级保存条的四态，由一次保存的结果驱动，成功提示展示完毕后回落为空闲。
  const [saveBarState, setSaveBarState] = useState<SaveBarState>('idle');

  // handlePageSave 提交系统配置草稿，用保存条替代成功弹窗，并把返回值映射为成功或失败态。
  const handlePageSave = useCallback(/* 当前回调把保存请求的进展映射为保存条状态。 */ async () => {
    setSaveBarState('saving');
    // saved 是本次保存是否成功；失败时保存条常驻并提供重试入口。
    const saved = await handleSave({ silentSuccess: true });
    setSaveBarState(saved ? 'success' : 'error');
  }, [handleSave]);

  // settleSaveBar 在成功提示展示满 2 秒后把保存条复位为空闲待提交。
  const settleSaveBar = useCallback(/* 当前回调在成功提示超时后把保存条复位为空闲。 */ () => setSaveBarState('idle'), []);

  // handleSlaPatch 稳定 SLA 卡的草稿补丁回调，避免父级每次渲染都重跑卡的非法原文修复 effect。
  const handleSlaPatch = useCallback(/* patch 以函数式更新合并进系统配置草稿，不读取闭包里的旧 settings。 */ (patch: Partial<SystemSettings>) => {
    setSettings(/* current 是当前系统配置草稿，只覆盖本次提交的补丁字段。 */ current => current ? { ...current, ...patch } : current);
  }, [setSettings]);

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
    <div className="max-w-6xl mx-auto space-y-8 animate-fade-in pb-24">
      {/* Header */}
      <div className="flex items-center justify-between">
        <div className="flex items-center gap-4">
          <div className="w-12 h-12 bg-gray-100 rounded-2xl flex items-center justify-center">
              <SettingsIcon className="w-6 h-6 text-gray-600" />
          </div>
          <div>
              <h2 className="text-3xl font-extrabold text-gray-900">系统设置</h2>
              <p className="text-gray-500 mt-1 text-sm font-medium">配置全局自动化规则与系统参数</p>
          </div>
        </div>
        <button
          onClick={loadSettings}
          className="px-4 py-2 bg-gray-100 hover:bg-gray-200 rounded-xl font-bold text-gray-700 flex items-center gap-2 transition-colors"
        >
          <RefreshCw className="w-4 h-4" />
          刷新
        </button>
      </div>

      {/* 两栏瀑布流：每栏内部卡片独立堆叠不互相拉伸，lg 以下退化为单列。 */}
      <div className="grid grid-cols-1 lg:grid-cols-2 gap-8 items-start">
        {/* Left Column */}
        <div className="space-y-8">
          {/* Basic Settings */}
          <section className="space-y-4">
            <h3 className="text-lg font-extrabold text-gray-800 flex items-center gap-2">
                <div className="p-1.5 rounded-lg bg-gray-100 text-gray-600">
                    <Database className="w-4 h-4" />
                </div>
                基础设置
            </h3>

            <div className="ios-card rounded-xl p-6 bg-white space-y-4">
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
                <div className="space-y-3">
                  <label className="block text-sm font-bold text-gray-800">日志输出等级</label>
                  <select
                    value={settings.log_level || 'info'}
                    onChange={/* 当前回调处理用户交互或异步状态变化。 */ event => setSettings({ ...settings, log_level: event.target.value })}
                    className="w-full ios-input px-4 py-3 rounded-xl"
                  >
                    {LOG_LEVELS.map(/* 当前回调处理集合中的单个元素。 */ level => (
                      <option key={level.value} value={level.value}>{level.label}</option>
                    ))}
                  </select>
                  <p className="text-xs text-gray-500">等级越低输出越详细，Debug 适合排查问题</p>
                </div>
                <div className="space-y-3">
                  <label className="block text-sm font-bold text-gray-800">日志输出格式</label>
                  <select
                    value={settings.log_format || 'text'}
                    onChange={/* 当前回调处理用户交互或异步状态变化。 */ event => setSettings({ ...settings, log_format: event.target.value })}
                    className="w-full ios-input px-4 py-3 rounded-xl"
                  >
                    <option value="text">Text</option>
                    <option value="json">JSON</option>
                  </select>
                  <p className="text-xs text-gray-500">JSON 适合接入集中式日志系统，保存后需重启服务生效</p>
                </div>
              </div>

              <div className="space-y-3">
                <label className="block text-sm font-bold text-gray-800">续期日志保留天数</label>
                <input
                  type="number"
                  value={settings.renewal_log_retention_days ?? 10}
                  onChange={/* 输入变化更新续期日志保留天数草稿，非数字回落不清理（0）。 */ (e) => setSettings({ ...settings, renewal_log_retention_days: parseInt(e.target.value) || 0 })}
                  className="w-full ios-input px-4 py-3 rounded-xl"
                  min="0"
                  max="365"
                />
                <p className="text-xs text-gray-500">0 表示不自动清理续期日志</p>
              </div>

              {/* 定时备份间隔：只备份卡密与自动化规则，档位与后端校验一致，0 表示关闭。 */}
              <div className="space-y-3">
                <label className="block text-sm font-bold text-gray-800 flex items-center gap-2">
                  <Hourglass className="w-4 h-4 text-gray-500" />
                  数据定时备份
                </label>
                <select
                  value={settings.backup_interval_hours || '24'}
                  onChange={/* 当前回调处理用户交互或异步状态变化。 */ event => setSettings({ ...settings, backup_interval_hours: event.target.value })}
                  className="w-full ios-input px-4 py-3 rounded-xl"
                >
                  {BACKUP_INTERVAL_OPTIONS.map(/* option 是当前遍历的间隔档位。 */ option => (
                    <option key={option.value} value={option.value}>{option.label}</option>
                  ))}
                </select>
                <p className="text-xs text-gray-500">按设定间隔把卡密与自动化规则快照保存到服务器数据目录 backups/ 下，保留最近 14 份</p>
              </div>

              <label className="flex items-start gap-3 rounded-xl border border-warning-200 bg-warning-50 p-4 cursor-pointer">
                <input type="checkbox" className="mt-1" checked={settings.outbound_http_public_only || false} onChange={/* 当前回调处理用户交互或异步状态变化。 */ event => setSettings({ ...settings, outbound_http_public_only: event.target.checked })} />
                <span>
                  <span className="block text-sm font-bold text-warning-900">限制用户配置的 HTTP 出站请求只能访问公网</span>
                  <span className="mt-1 block text-xs leading-5 text-warning-800">开启后会同时约束 API 发货、AI、HTTP 通知、远程图片和远程滑块服务；保存后立即生效，可能使内网服务不可用。</span>
                </span>
              </label>
            </div>
          </section>

          {/* 安全阀门：可在设置页调整的安全阈值，保存后均需在下次重启时生效（与原有环境变量语义一致）。 */}
          <section className="space-y-4">
            <h3 className="text-lg font-extrabold text-gray-800 flex items-center gap-2">
              <div className="p-1.5 rounded-lg bg-danger-500 text-white">
                <ShieldCheck className="w-4 h-4" />
              </div>
              安全阀门
            </h3>

            <div className="ios-card rounded-xl p-6 bg-white space-y-5">
              {/* 多账号全局日发送额度：数字输入，0 表示不限制。 */}
              <div className="space-y-3">
                <label className="block text-sm font-bold text-gray-800">多账号全局日发送额度</label>
                <input
                  type="number"
                  value={settings.global_send_daily_limit ?? 0}
                  onChange={/* 输入变化更新全局日发送额度草稿，非数字回落不限（0）。 */ (e) => setSettings({ ...settings, global_send_daily_limit: parseInt(e.target.value, 10) || 0 })}
                  className="w-full ios-input px-4 py-3 rounded-xl"
                  min="0"
                />
                <p className="text-xs text-gray-500">所有账号合计的每日发送条数上限；0 表示不限制。保存后需重启服务生效。</p>
              </div>

              {/* 业务静默告警阈值：数字输入，0 表示关闭看门狗。 */}
              <div className="space-y-3">
                <label className="block text-sm font-bold text-gray-800">业务静默告警阈值（分钟）</label>
                <input
                  type="number"
                  value={settings.silence_alert_minutes ?? 180}
                  onChange={/* 输入变化更新静默告警阈值草稿，非数字回落默认 180。 */ (e) => setSettings({ ...settings, silence_alert_minutes: parseInt(e.target.value, 10) || 0 })}
                  className="w-full ios-input px-4 py-3 rounded-xl"
                  min="0"
                />
                <p className="text-xs text-gray-500">业务表持续无事件超过该时长即告警；0 表示关闭看门狗。保存后需重启服务生效，未配置回落 180 分钟。</p>
              </div>
            </div>

            {/* 发货内容门禁配置卡：违禁词拒发与链接健康检查开关及额外违禁词，保存后随系统配置一起提交。 */}
            <DeliveryGuardCard settings={settings} onChange={/* patch 合并进系统配置草稿，由统一保存按钮提交。 */ patch => setSettings({ ...settings, ...patch })} />

            {/* 发货 SLA 配置卡：只回写草稿补丁，由页级保存条与系统配置一起提交。 */}
            <DeliverySlaConfigCard settings={settings} onChange={handleSlaPatch} />
          </section>
        </div>

        {/* Right Column */}
        <div className="space-y-8">
          <section className="space-y-4">
            <h3 className="text-lg font-extrabold text-gray-800 flex items-center gap-2">
              <div className="p-1.5 rounded-lg bg-warning-500 text-white">
                <ShieldCheck className="w-4 h-4" />
              </div>
              远程过滑块配置
            </h3>

            <div className="ios-card rounded-xl p-6 bg-white space-y-5">
              <div className="space-y-2">
                <label className="block text-sm font-bold text-gray-800">服务地址</label>
                <input
                  type="url"
                  value={settings['captcha.remote_service_url'] || ''}
                  onChange={/* 当前回调处理用户交互或异步状态变化。 */ event => setSettings({...settings, 'captcha.remote_service_url': event.target.value})}
                  className="w-full ios-input px-4 py-3 rounded-xl text-sm"
                  placeholder="https://example.com/internal/captcha/solve"
                />
              </div>

              <div className="space-y-2">
                <label className="block text-sm font-bold text-gray-800">服务秘钥</label>
                <div className="relative">
                  <input
                    type={showCaptchaSecret ? 'text' : 'password'}
                    value={settings['captcha.remote_secret_key'] || ''}
                    onChange={/* 当前回调处理用户交互或异步状态变化。 */ event => setSettings({...settings, 'captcha.remote_secret_key': event.target.value})}
                    className="w-full ios-input px-4 py-3 pr-12 rounded-xl font-mono text-sm"
                    autoComplete="off"
                    placeholder={settings['captcha.remote_secret_key_configured'] ? '已配置，如需替换请输入新密钥' : '请输入服务秘钥'}
                  />
                  <button
                    type="button"
                    onClick={/* 当前回调处理用户交互或异步状态变化。 */ () => setShowCaptchaSecret(!showCaptchaSecret)}
                    className="absolute right-3 top-1/2 -translate-y-1/2 p-2 text-gray-400 hover:text-gray-600"
                    title={showCaptchaSecret ? '隐藏秘钥' : '显示秘钥'}
                  >
                    {showCaptchaSecret ? <EyeOff className="w-4 h-4" /> : <Eye className="w-4 h-4" />}
                  </button>
                </div>
              </div>

              <label className="flex items-start gap-3 rounded-xl bg-warning-50 p-4 cursor-pointer">
                <input
                  type="checkbox"
                  checked={String(settings['captcha.remote_pass_cookies'] || '').toLowerCase() === 'true'}
                  onChange={/* 当前回调处理用户交互或异步状态变化。 */ event => setSettings({...settings, 'captcha.remote_pass_cookies': event.target.checked})}
                  className="mt-0.5 w-4 h-4 rounded border-gray-300"
                />
                <span>
                  <span className="block text-sm font-bold text-warning-900">允许向远程服务传递账号 Cookie</span>
                  <span className="block mt-1 text-xs text-warning-700">默认关闭。仅在信任远程服务且需要由其自动重取过期验证链接时开启。</span>
                </span>
              </label>

              <p className="text-xs text-gray-500">
                配置地址和秘钥后优先调用远程服务；只有网络不可用或超时才回退本机引擎，远程明确返回失败时不会重复触发本机验证。
              </p>
            </div>
          </section>

          <section className="space-y-4">
            <h3 className="text-lg font-extrabold text-gray-800 flex items-center gap-2">
              <div className="p-1.5 rounded-lg bg-gray-900 text-white">
                <LockKeyhole className="w-4 h-4" />
              </div>
              登录凭据
            </h3>

            <form onSubmit={handleCredentialsSave} className="ios-card rounded-xl p-6 bg-white space-y-5">
              <div className="space-y-2">
                <label className="block text-sm font-bold text-gray-800">登录用户名</label>
                <div className="relative">
                  <UserRound className="absolute left-4 top-1/2 -translate-y-1/2 w-4 h-4 text-gray-400" />
                  <input
                    type="text"
                    value={credentials.new_username}
                    onChange={/* 当前回调处理用户交互或异步状态变化。 */ event => setCredentials({...credentials, new_username: event.target.value})}
                    className="w-full ios-input pl-11 pr-4 py-3 rounded-xl text-sm"
                    autoComplete="username"
                  />
                </div>
              </div>

              <div className="space-y-2">
                <label className="block text-sm font-bold text-gray-800">当前密码</label>
                <div className="relative">
                  <input
                    type={showCurrentPassword ? 'text' : 'password'}
                    value={credentials.current_password}
                    onChange={/* 当前回调处理用户交互或异步状态变化。 */ event => setCredentials({...credentials, current_password: event.target.value})}
                    className="w-full ios-input px-4 py-3 pr-12 rounded-xl text-sm"
                    placeholder="用于确认当前身份"
                    autoComplete="current-password"
                  />
                  <button type="button" onClick={/* 当前回调处理用户交互或异步状态变化。 */ () => setShowCurrentPassword(!showCurrentPassword)} className="absolute right-3 top-1/2 -translate-y-1/2 p-2 text-gray-400 hover:text-gray-600" title={showCurrentPassword ? '隐藏密码' : '显示密码'}>
                    {showCurrentPassword ? <EyeOff className="w-4 h-4" /> : <Eye className="w-4 h-4" />}
                  </button>
                </div>
              </div>

              <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
                <div className="space-y-2">
                  <label className="block text-sm font-bold text-gray-800">新密码</label>
                  <div className="relative">
                    <input
                      type={showNewPassword ? 'text' : 'password'}
                      value={credentials.new_password}
                      onChange={/* 当前回调处理用户交互或异步状态变化。 */ event => setCredentials({...credentials, new_password: event.target.value})}
                      className="w-full ios-input px-4 py-3 pr-11 rounded-xl text-sm"
                      placeholder="不修改则留空"
                      autoComplete="new-password"
                    />
                    <button type="button" onClick={/* 当前回调处理用户交互或异步状态变化。 */ () => setShowNewPassword(!showNewPassword)} className="absolute right-2 top-1/2 -translate-y-1/2 p-2 text-gray-400 hover:text-gray-600" title={showNewPassword ? '隐藏密码' : '显示密码'}>
                      {showNewPassword ? <EyeOff className="w-4 h-4" /> : <Eye className="w-4 h-4" />}
                    </button>
                  </div>
                </div>
                <div className="space-y-2">
                  <label className="block text-sm font-bold text-gray-800">确认新密码</label>
                  <input
                    type={showNewPassword ? 'text' : 'password'}
                    value={credentials.confirm_password}
                    onChange={/* 当前回调处理用户交互或异步状态变化。 */ event => setCredentials({...credentials, confirm_password: event.target.value})}
                    className="w-full ios-input px-4 py-3 rounded-xl text-sm"
                    placeholder="再次输入新密码"
                    autoComplete="new-password"
                  />
                </div>
              </div>

              {credentialsMessage && (
                <div className={`flex items-start gap-2 rounded-xl px-3 py-2.5 text-sm font-medium ${credentialsMessage.type === 'success' ? 'bg-success-50 text-success-700' : 'bg-danger-50 text-danger-700'}`}>
                  <ShieldCheck className="w-4 h-4 mt-0.5 flex-shrink-0" />
                  <span>{credentialsMessage.text}</span>
                </div>
              )}

              <button
                type="submit"
                disabled={credentialsSaving || !credentials.new_username || !credentials.current_password}
                className="w-full bg-gray-900 hover:bg-black text-white px-5 py-3 rounded-xl font-bold text-sm flex items-center justify-center gap-2 transition-colors disabled:opacity-40"
              >
                <LockKeyhole className="w-4 h-4" />
                {credentialsSaving ? '正在更新...' : '更新登录凭据'}
              </button>
            </form>
          </section>

          {/* 对外 MCP 服务（入站）：与客服 Agent 页的外部 MCP 工具（出站）方向相反；卡片操作即时保存，不随本页草稿提交。 */}
          <section className="space-y-4">
            <h3 className="text-lg font-extrabold text-gray-800 flex items-center gap-2">
              <div className="p-1.5 rounded-lg bg-accent-500 text-white">
                <PlugZap className="w-4 h-4" />
              </div>
              对外 MCP 服务（入站）
            </h3>
            <p className="text-xs leading-5 text-gray-500">操作即时保存；出站外部工具在客服 Agent 页。</p>
            <MCPServiceCard />
          </section>

          {/* SMTP 配置与平台凭据已移至「接入与通知」页面 */}
        </div>
      </div>

      {/* 页级保存条：系统配置只有一份草稿，提交动作与成功/失败反馈都在这里，不再用悬浮按钮或模态弹窗。 */}
      <SaveBar
        state={saveBarState}
        onSave={/* 点击主按钮或失败态重试都重新提交同一份系统配置草稿。 */ () => void handlePageSave()}
        label="保存系统配置"
        errorMessage={/* 使用 Hook 捕获的具体失败原因，未取到时回落到保存条默认文案。 */ saveError || undefined}
        successMessage="系统配置已保存"
        sticky
        onSettled={settleSaveBar}
      />
    </div>
  );
};

export default Settings;
