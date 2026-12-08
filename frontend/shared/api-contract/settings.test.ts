import { describe,expect,test } from 'vitest';
import { normalizeUserIntegrationSettingsResponse,normalizeUserIntegrationSettingsUpdate } from './settings';

describe('用户集成配置的类型归一', /* 当前测试组验证服务端字符串设置被转换成页面可判定的布尔与数值。 */ () => {
  test('configured 标记、布尔键与端口被归一为布尔和数字', /* 当前测试验证「保存后状态丢失」的根因已被传输层修正。 */ () => {
    // raw 是服务端 /api/v1/settings/user/integrations 实际返回的形态：全部值为字符串。
    const raw = {
      ai_api_key_configured: 'true',
      qqbot_app_alias: 'ignored',
      'qqbot.app_id': '1905749846',
      'qqbot.app_secret_configured': 'true',
      'qqbot.commands_enabled': 'false',
      smtp_port: '587',
      smtp_use_ssl: 'false',
      smtp_use_tls: 'true',
    };
    // normalized 是归一后的草稿，布尔与数值类型应可直接判定。
    const normalized = normalizeUserIntegrationSettingsResponse(raw);
    expect(normalized.ai_api_key_configured).toBe(true);
    expect(normalized['qqbot.app_secret_configured']).toBe(true);
    expect(normalized['qqbot.commands_enabled']).toBe(false);
    expect(normalized.smtp_use_ssl).toBe(false);
    expect(normalized.smtp_use_tls).toBe(true);
    expect(normalized.smtp_port).toBe(587);
    // 非布尔/数值键保持原样，避免把字符串配置误转成数字。
    expect(normalized['qqbot.app_id']).toBe('1905749846');
  });

  test('非法端口与空响应不会产出 NaN 或抛错', /* 当前测试验证边界输入回落为空结果。 */ () => {
    expect(normalizeUserIntegrationSettingsResponse({ smtp_port: 'abc' })).toEqual({});
    expect(normalizeUserIntegrationSettingsResponse(null)).toEqual({});
    expect(normalizeUserIntegrationSettingsResponse(undefined)).toEqual({});
  });

  test('保存载荷只保留用户集成白名单键并分流敏感命令', /* 当前测试验证归一后的草稿能正确回到三态命令结构。 */ () => {
    // payload 是把归一后的草稿转回保存请求的结果。
    const payload = normalizeUserIntegrationSettingsUpdate({
      ai_api_key: 'sk-new',
      smtp_password: '',
      'qqbot.app_secret_configured': true,
      'ops.auto_approve': false,
      smtp_use_tls: false,
    });
    expect(payload).toEqual({
      values: { smtp_use_tls: false },
      secrets: { ai_api_key: { action: 'replace', value: 'sk-new' }, smtp_password: { action: 'clear' } },
    });
  });
});
