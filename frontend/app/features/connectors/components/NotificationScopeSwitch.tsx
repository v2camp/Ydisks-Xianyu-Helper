import { Bell,ShieldAlert } from 'lucide-react';
import React from 'react';

/** NotificationScope 表示通知中心内的作用域：tenant 为当前用户的账号事件，system 为实例级系统告警。 */
export type NotificationScope = 'tenant' | 'system';

/** NotificationScopeSwitchProps 描述作用域切换器的当前值与切换回调。 */
export interface NotificationScopeSwitchProps {
  /** value 是当前选中的作用域。 */
  value: NotificationScope;
  /** onChange 在用户切换作用域时接收新的作用域。 */
  onChange: (scope: NotificationScope) => void;
  /** isAdmin 表示当前会话是否为管理员，只有管理员可见并切换到系统作用域。 */
  isAdmin: boolean;
}

// scopeOptions 定义作用域切换器的展示顺序与视觉标识：铃铛对应租户、盾牌对应系统。
const scopeOptions = [
  { value: 'tenant', label: '我的通知', icon: Bell, activeClass: 'bg-brand text-white', idleClass: 'text-gray-600 hover:bg-gray-100' },
  { value: 'system', label: '系统告警', icon: ShieldAlert, activeClass: 'bg-slate-700 text-white', idleClass: 'text-gray-600 hover:bg-gray-100' },
] as const;

// NotificationScopeSwitch 渲染租户与系统两个作用域的分段切换器，系统作用域仅管理员可见。
export const NotificationScopeSwitch: React.FC<NotificationScopeSwitchProps> = ({ value, onChange, isAdmin }) => (
  <div className="inline-flex flex-wrap gap-1 rounded-2xl bg-gray-100/80 p-1" role="tablist" aria-label="通知作用域">
    {scopeOptions.filter(/* option 是当前待渲染的作用域选项。 */ option => option.value === 'tenant' || isAdmin).map(
      // option 是当前作用域选项的定义。
      option => {
        // Icon 是当前选项的语义图标。
        const Icon = option.icon;
        // active 表示当前选项是否被选中。
        const active = value === option.value;
        return (
          <button
            key={option.value}
            type="button"
            role="tab"
            aria-selected={active}
            onClick={/* 点击后切换到该作用域。 */ () => onChange(option.value)}
            className={`inline-flex items-center gap-2 rounded-xl px-4 py-2 text-sm font-bold transition-colors ${active ? option.activeClass : option.idleClass}`}
          >
            <Icon className="h-4 w-4" />
            {option.label}
            {option.value === 'system' && <span className="rounded-full bg-white/70 px-1.5 py-0.5 text-[10px] font-extrabold text-slate-600">管理员</span>}
          </button>
        );
      },
    )}
  </div>
);

export default NotificationScopeSwitch;
