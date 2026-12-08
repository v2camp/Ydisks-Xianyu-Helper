import { Eye,EyeOff } from 'lucide-react';
import React from 'react';
import type { SystemSettings } from '../api';

// NotificationSmtpFieldsProps 描述当前用户 SMTP 发件配置内容的受控输入；卡片外壳与保存条由页面提供。
export interface NotificationSmtpFieldsProps {
  // smtp 是当前用户的集成配置草稿。
  smtp: SystemSettings;
  // setSmtp 更新 SMTP 配置字段。
  setSmtp: React.Dispatch<React.SetStateAction<SystemSettings>>;
  // showPassword 表示是否显示 SMTP 密码明文。
  showPassword: boolean;
  // setShowPassword 切换 SMTP 密码明文显示。
  setShowPassword: React.Dispatch<React.SetStateAction<boolean>>;
}

// NotificationSmtpFields 渲染当前用户 SMTP 发件服务器、账号与传输方式，不含卡片外壳。
export const NotificationSmtpFields: React.FC<NotificationSmtpFieldsProps> = ({ smtp, setSmtp, showPassword, setShowPassword }) => {
  // handleTextChange 更新 SMTP 文本字段。
  const handleTextChange = (event: React.ChangeEvent<HTMLInputElement>) => {
    // key 是文本输入框数据属性中的 SMTP 字段名。
    const key = event.currentTarget.dataset.field as 'smtp_server' | 'smtp_user' | 'smtp_from_name' | 'smtp_from_address' | undefined;
    if (!key) return;
    setSmtp(
      // nextSettingsUpdater 使用函数式更新避免覆盖并发输入。
      current => ({ ...current, [key]: event.target.value }),
    );
  };
  // handlePortChange 更新 SMTP 端口并在非法输入时回退默认端口。
  const handlePortChange = (event: React.ChangeEvent<HTMLInputElement>) => {
    setSmtp(
      // nextSettingsUpdater 使用函数式更新端口字段。
      current => ({ ...current, smtp_port: parseInt(event.target.value, 10) || 587 }),
    );
  };
  // handleTlsChange 切换 STARTTLS 并保持 TLS 与 SSL 互斥。
  const handleTlsChange = (event: React.ChangeEvent<HTMLInputElement>) => {
    setSmtp(
      // nextSettingsUpdater 使用函数式更新 TLS/SSL 互斥字段。
      current => ({ ...current, smtp_use_tls: event.target.checked, smtp_use_ssl: event.target.checked ? false : current.smtp_use_ssl }),
    );
  };
  // handleSslChange 切换直连 SSL 并保持 TLS 与 SSL 互斥。
  const handleSslChange = (event: React.ChangeEvent<HTMLInputElement>) => {
    setSmtp(
      // nextSettingsUpdater 使用函数式更新 SSL/TLS 互斥字段。
      current => ({ ...current, smtp_use_ssl: event.target.checked, smtp_use_tls: event.target.checked ? false : current.smtp_use_tls }),
    );
  };
  // handlePasswordChange 更新 SMTP 密码。
  const handlePasswordChange = (event: React.ChangeEvent<HTMLInputElement>) => {
    setSmtp(
      // nextSettingsUpdater 使用函数式更新密码字段。
      current => ({ ...current, smtp_password: event.target.value }),
    );
  };
  // handleTogglePassword 切换 SMTP 密码明文展示。
  const handleTogglePassword = () => setShowPassword(
    // nextPasswordState 使用函数式更新密码显示状态。
    value => !value,
  );
  // passwordConfigured 表示服务端已保存 SMTP 密码；归一后该标记为布尔。
  const passwordConfigured = smtp.smtp_password_configured === true;
  // tlsEnabled 是 STARTTLS 的有效状态：只有显式 false 才关闭，缺省沿用开启。
  const tlsEnabled = smtp.smtp_use_tls !== false;
  // sslEnabled 是 SSL 直连的有效状态：只有显式 true 才开启。
  const sslEnabled = smtp.smtp_use_ssl === true;
  // portValue 是端口输入框展示值；服务端可能以字符串返回，统一按数字消费。
  const portValue = typeof smtp.smtp_port === 'number' ? smtp.smtp_port : Number(smtp.smtp_port) || 587;

  return (
    <>
      <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
        <div className="space-y-2"><label className="block text-sm font-bold text-gray-800" htmlFor="smtp-server">SMTP 服务器</label><input id="smtp-server" data-field="smtp_server" type="text" value={typeof smtp.smtp_server === 'string' ? smtp.smtp_server : ''} onChange={handleTextChange} placeholder="smtp.qq.com" className="w-full ios-input px-4 py-3 rounded-xl text-sm" /></div>
        <div className="space-y-2"><label className="block text-sm font-bold text-gray-800" htmlFor="smtp-port">SMTP 端口</label><input id="smtp-port" type="number" value={portValue} onChange={handlePortChange} placeholder="587" className="w-full ios-input px-4 py-3 rounded-xl text-sm" /></div>
      </div>
      <div className="space-y-2"><label className="block text-sm font-bold text-gray-800" htmlFor="smtp-user">发件邮箱</label><input id="smtp-user" data-field="smtp_user" type="email" value={typeof smtp.smtp_user === 'string' ? smtp.smtp_user : ''} onChange={handleTextChange} placeholder="your-email@qq.com" className="w-full ios-input px-4 py-3 rounded-xl text-sm" /></div>
      <div className="space-y-2">
        <label className="block text-sm font-bold text-gray-800" htmlFor="smtp-password">邮箱密码 / 授权码</label>
        <div className="relative">
          <input id="smtp-password" type={showPassword ? 'text' : 'password'} value={typeof smtp.smtp_password === 'string' ? smtp.smtp_password : ''} onChange={handlePasswordChange} placeholder={passwordConfigured ? '已配置，如需替换请输入新密码' : '输入密码或授权码'} className="w-full ios-input px-4 py-3 pr-12 rounded-xl text-sm" />
          <button type="button" onClick={handleTogglePassword} className="absolute right-3 top-1/2 -translate-y-1/2 p-2 text-gray-400 hover:text-gray-600 transition-colors" title={showPassword ? '隐藏密码' : '显示密码'}>{showPassword ? <EyeOff className="w-4 h-4" /> : <Eye className="w-4 h-4" />}</button>
        </div>
        <p className="text-xs text-gray-500">{passwordConfigured ? '服务端已保存密码，页面不回显明文；留空保存表示保持原值。' : 'QQ 邮箱需使用授权码（QQ 邮箱设置 → 账号 → 开启 SMTP → 生成授权码）'}</p>
      </div>
      <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
        <div className="space-y-2"><label className="block text-sm font-bold text-gray-800" htmlFor="smtp-from-name">发件人显示名（可选）</label><input id="smtp-from-name" data-field="smtp_from_name" type="text" value={typeof smtp.smtp_from_name === 'string' ? smtp.smtp_from_name : ''} onChange={handleTextChange} placeholder="闲鱼自动回复系统" className="w-full ios-input px-4 py-3 rounded-xl text-sm" /></div>
        <div className="space-y-2"><label className="block text-sm font-bold text-gray-800" htmlFor="smtp-from-address">发件邮箱地址</label><input id="smtp-from-address" data-field="smtp_from_address" type="email" value={typeof smtp.smtp_from_address === 'string' ? smtp.smtp_from_address : (typeof smtp.smtp_user === 'string' ? smtp.smtp_user : '')} onChange={handleTextChange} placeholder="your-email@qq.com" className="w-full ios-input px-4 py-3 rounded-xl text-sm" /></div>
      </div>
      <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
        <label className="flex items-center gap-3 rounded-xl border border-gray-200 p-4 text-sm font-semibold text-gray-700"><input type="checkbox" aria-label="启用 STARTTLS" checked={tlsEnabled} onChange={handleTlsChange} />STARTTLS（常用于 587 端口）</label>
        <label className="flex items-center gap-3 rounded-xl border border-gray-200 p-4 text-sm font-semibold text-gray-700"><input type="checkbox" aria-label="启用 SSL 直连" checked={sslEnabled} onChange={handleSslChange} />SSL/TLS 直连（常用于 465 端口）</label>
      </div>
    </>
  );
};
