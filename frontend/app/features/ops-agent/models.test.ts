import { describe, expect, test } from 'vitest';
import { EMPTY_OPS_PUSH_SETTINGS, toOpsPushSettings, toOpsPushSettingsJSON } from './models';

describe('ops agent push settings', /* 当前测试组验证推送绑定的容错解析与序列化。 */ () => {
  test('空白与非法 JSON 回落到默认值', /* 当前测试验证脏数据不会让页面崩溃。 */ () => {
    expect(toOpsPushSettings('')).toEqual(EMPTY_OPS_PUSH_SETTINGS);
    expect(toOpsPushSettings('{not-json')).toEqual(EMPTY_OPS_PUSH_SETTINGS);
    expect(toOpsPushSettings('"text"')).toEqual(EMPTY_OPS_PUSH_SETTINGS);
  });

  test('过滤非法渠道主键并读取类别开关', /* 当前测试验证主键归一与布尔读取。 */ () => {
    // parsed 是含非法主键的配置。
    const parsed = toOpsPushSettings('{"push_channels":[3,0,-1,9,"5"],"push_reply":true,"push_actions":false,"push_failures":true}');
    expect(parsed.pushChannelIDs).toEqual([3, 9, 5]);
    expect(parsed.pushReply).toBe(true);
    expect(parsed.pushActions).toBe(false);
    expect(parsed.pushFailures).toBe(true);
  });

  test('序列化使用服务端字段名并可回读', /* 当前测试验证写入与读取口径一致。 */ () => {
    // settings 是待保存的绑定。
    const settings = { pushChannelIDs: [7], pushReply: true, pushActions: true, pushFailures: false };
    // raw 是序列化结果。
    const raw = toOpsPushSettingsJSON(settings);
    expect(raw).toContain('"push_channels"');
    expect(toOpsPushSettings(raw)).toEqual(settings);
  });
});
