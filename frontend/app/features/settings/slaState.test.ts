import { describe, expect, test } from 'vitest';
import { DEFAULT_DELIVERY_SLA_CONFIG, parseDeliverySlaConfig, serializeDeliverySlaConfig } from './slaState';

describe('parseDeliverySlaConfig', /* 当前测试组验证 delivery_sla_config JSON 的解析与非法回退。 */ () => {
  test('缺失或空白按默认关闭展示且不告警', /* 当前测试验证未配置场景的默认回退。 */ () => {
    expect(parseDeliverySlaConfig(undefined)).toEqual({ config: DEFAULT_DELIVERY_SLA_CONFIG, invalid: false });
    expect(parseDeliverySlaConfig('   ')).toEqual({ config: DEFAULT_DELIVERY_SLA_CONFIG, invalid: false });
  });
  test('合法 JSON 解析默认分钟数与账号覆盖', /* 当前测试验证合法配置的字段读取。 */ () => {
    expect(parseDeliverySlaConfig(JSON.stringify({ default_minutes: 30, per_account: { acc1: 45, acc2: 0 } }))).toEqual({
      config: { default_minutes: 30, per_account: { acc1: 45, acc2: 0 } }, invalid: false,
    });
  });
  test('非法 JSON 与非对象回退默认并要求提示', /* 当前测试验证非法原文的回退与告警标记。 */ () => {
    expect(parseDeliverySlaConfig('{not json')).toEqual({ config: DEFAULT_DELIVERY_SLA_CONFIG, invalid: true });
    expect(parseDeliverySlaConfig('[1,2]')).toEqual({ config: DEFAULT_DELIVERY_SLA_CONFIG, invalid: true });
  });
  test('非法分钟数回退默认并丢弃非法覆盖条目', /* 当前测试验证数值字段的容错归一。 */ () => {
    expect(parseDeliverySlaConfig(JSON.stringify({ default_minutes: -5, per_account: { good: 20, bad: 'x' } }))).toEqual({
      config: { default_minutes: 0, per_account: { good: 20 } }, invalid: false,
    });
  });
  test('序列化往返保持默认分钟数与账号覆盖', /* 当前测试验证保存与读取的往返一致性。 */ () => {
    // config 是待往返的 SLA 配置：默认 60 分钟并含两个账号的分钟数覆盖。
    const config = { default_minutes: 60, per_account: { acc1: 0, acc2: 90 } };
    expect(JSON.parse(serializeDeliverySlaConfig(config))).toEqual(config);
  });
});
