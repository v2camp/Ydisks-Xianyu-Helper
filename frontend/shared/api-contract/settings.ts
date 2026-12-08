// settings 只公开 OpenAPI 生成的设置传输类型和跨 feature 共用的更新契约；表单状态属于各自 feature。
import type { components } from './generated/schema';

/** SystemSettingsTransport 表示受约束动态键的设置响应。 */
export type SystemSettingsTransport = components['schemas']['SystemSettingsResponse'];
/** AIModelsTransport 表示生成的模型发现响应。 */
export type AIModelsTransport = components['schemas']['AIModelsResponse'];

/** 敏感系统设置的显式三态变更命令。 */
export type SensitiveSettingChange = {
  /** 敏感值的保存策略。 */
  action: 'retain' | 'replace' | 'clear';
  /** replace 策略需要保存的新值，只存在于提交请求中。 */
  value?: string;
};

/** 系统设置更新请求，将普通配置与敏感命令分开传输。 */
export type SystemSettingsUpdate = {
  /** 非敏感配置字段。 */
  values?: Record<string, string | number | boolean>;
  /** 由服务端解释的敏感值变更命令。 */
  secrets?: Record<string, SensitiveSettingChange>;
};

/** SENSITIVE_SYSTEM_SETTING_KEYS 标识不得写入普通 values 的实例级秘密键。 */
export const SENSITIVE_SYSTEM_SETTING_KEYS = new Set([
  'qq_reply_secret_key',
  'captcha.remote_secret_key',
]);

/** USER_INTEGRATION_SETTING_KEYS 是允许经用户集成接口写入的键；这些键一律不接受系统设置写入。 */
export const USER_INTEGRATION_SETTING_KEYS = new Set([
  'ai_api_url',
  'ai_base_url',
  'ai_model',
  'ai_api_key',
  'smtp_server',
  'smtp_port',
  'smtp_user',
  'smtp_password',
  'smtp_from_name',
  'smtp_from_address',
  'smtp_use_tls',
  'smtp_use_ssl',
  'qqbot.app_id',
  'qqbot.app_secret',
  'qqbot.commands_enabled',
  'qqbot.command_openids',
  'qqbot.agent_conversation',
]);

/** SENSITIVE_USER_INTEGRATION_SETTING_KEYS 是用户集成配置中必须走三态命令的秘密键。 */
export const SENSITIVE_USER_INTEGRATION_SETTING_KEYS = new Set([
  'ai_api_key',
  'smtp_password',
  'qqbot.app_secret',
]);

/** BOOLEAN_USER_INTEGRATION_SETTING_KEYS 是服务端以字符串存储、UI 必须按布尔消费的用户集成键。 */
export const BOOLEAN_USER_INTEGRATION_SETTING_KEYS = new Set([
  'smtp_use_tls',
  'smtp_use_ssl',
  'qqbot.commands_enabled',
  'qqbot.agent_conversation',
]);

/** NUMBER_USER_INTEGRATION_SETTING_KEYS 是服务端以字符串存储、UI 必须按数字消费的用户集成键。 */
export const NUMBER_USER_INTEGRATION_SETTING_KEYS = new Set(['smtp_port']);

/** isUserIntegrationSettingKey 判断设置键是否属于用户集成配置。 */
export const isUserIntegrationSettingKey = (key: string): boolean => USER_INTEGRATION_SETTING_KEYS.has(key);

/**
 * toSettingBoolean 把服务端可能返回的字符串、数字或布尔值统一判定为布尔。
 * 只有 true、1、"true"、"1" 视为开启；其余（含空串与 "false"）一律视为关闭。
 */
const toSettingBoolean = (value: unknown): boolean => value === true || value === 1 || value === '1' || String(value).toLowerCase() === 'true';

/**
 * normalizeUserIntegrationSettingsResponse 把用户集成配置响应归一为 UI 可直接判定的类型。
 * 服务端该接口把全部设置值编码为字符串，若直接透传，`configured === true`、
 * `smtp_use_tls !== false` 一类判定会在回显时全部落空，表现为「保存后状态丢失」。
 * 归一范围：`*_configured` 派生标记、声明的布尔键、声明的数值键；其余键保持原样。
 */
export const normalizeUserIntegrationSettingsResponse = (
  raw: Record<string, string | number | boolean> | null | undefined,
): Record<string, string | number | boolean> => {
  // normalized 是不修改原始响应的结果副本。
  const normalized: Record<string, string | number | boolean> = {};
  for (const /* key、value 是当前待归一的设置键与原始值。 */ [key, value] of Object.entries(raw ?? {})) {
    if (value === null || value === undefined) continue;
    if (key.endsWith('_configured')) {
      normalized[key] = toSettingBoolean(value);
      continue;
    }
    if (BOOLEAN_USER_INTEGRATION_SETTING_KEYS.has(key)) {
      normalized[key] = toSettingBoolean(value);
      continue;
    }
    if (NUMBER_USER_INTEGRATION_SETTING_KEYS.has(key)) {
      // port 是归一后的端口号；非法值不落成 NaN，直接丢弃以便 UI 使用默认值。
      const port = Number(value);
      if (Number.isFinite(port) && port > 0) normalized[key] = port;
      continue;
    }
    normalized[key] = value;
  }
  return normalized;
};

// QQ 连接器就绪判定使用的设置键：连接器注册表仍是接入与通知页的 UI 权威，这里只公开跨 feature 的只读判定。
export const QQ_CONNECTOR_READY_KEYS = {
  /** appId 是 QQ 机器人 AppID 的设置键。 */
  appId: 'qqbot.app_id',
  /** appSecretConfigured 是 AppSecret 是否已配置的状态键，服务端只回传布尔状态而不回传明文。 */
  appSecretConfigured: 'qqbot.app_secret_configured',
} as const;

/** isQQConnectorReady 判断 QQ 机器人凭据是否足以启用运营 Agent：AppID 去空白后非空，且 AppSecret 已配置。 */
export const isQQConnectorReady = (settings: Record<string, unknown>): boolean => {
  // appId 是去除首尾空白后的 AppID；非字符串或纯空白都等同于未配置。
  const appId = typeof settings[QQ_CONNECTOR_READY_KEYS.appId] === 'string' ? String(settings[QQ_CONNECTOR_READY_KEYS.appId]).trim() : '';
  // secretConfigured 只认布尔 true；字符串 'true' 已由设置适配层在归一阶段转成布尔值。
  const secretConfigured = settings[QQ_CONNECTOR_READY_KEYS.appSecretConfigured] === true;
  return appId !== '' && secretConfigured;
};

/** 将各 feature 的设置草稿转换为服务端要求的普通值与敏感命令结构。 */
export const normalizeSystemSettingsUpdate = (settings: Record<string, string | number | boolean | undefined> | SystemSettingsUpdate): SystemSettingsUpdate => {
  if ('values' in settings || 'secrets' in settings) return settings as SystemSettingsUpdate;
  // values 保存普通设置，永不容纳秘密文本。
  const values: Record<string, string | number | boolean> = {};
  // secrets 保存服务端需要独立处理的敏感设置命令。
  const secrets: Record<string, SensitiveSettingChange> = {};
  for (const /* key、value 是当前待分流的设置键和值。 */ [key, value] of Object.entries(settings)) {
    if (value === undefined || value === null) continue;
    if (SENSITIVE_SYSTEM_SETTING_KEYS.has(key)) {
      secrets[key] = value === '' ? { action: 'clear' } : { action: 'replace', value: String(value) };
      continue;
    }
    if (typeof value === 'string' || typeof value === 'number' || typeof value === 'boolean') values[key] = value;
  }
  return Object.keys(secrets).length > 0 ? { values, secrets } : values;
};

/** 将用户集成配置草稿转换为普通值与敏感命令结构；秘密键按用户集成白名单分流。 */
export const normalizeUserIntegrationSettingsUpdate = (settings: Record<string, string | number | boolean | undefined> | SystemSettingsUpdate): SystemSettingsUpdate => {
  if ('values' in settings || 'secrets' in settings) return settings as SystemSettingsUpdate;
  // values 保存普通集成配置，永不容纳秘密文本。
  const values: Record<string, string | number | boolean> = {};
  // secrets 保存服务端需要独立处理的敏感命令。
  const secrets: Record<string, SensitiveSettingChange> = {};
  for (const /* key、value 是当前待分流的用户集成设置键和值。 */ [key, value] of Object.entries(settings)) {
    if (value === undefined || value === null) continue;
    // 服务端只接受用户集成白名单键；configured 派生标记等只读字段不得回传。
    if (!USER_INTEGRATION_SETTING_KEYS.has(key)) continue;
    if (SENSITIVE_USER_INTEGRATION_SETTING_KEYS.has(key)) {
      secrets[key] = value === '' ? { action: 'clear' } : { action: 'replace', value: String(value) };
      continue;
    }
    if (typeof value === 'string' || typeof value === 'number' || typeof value === 'boolean') values[key] = value;
  }
  return Object.keys(secrets).length > 0 ? { values, secrets } : values;
};
