// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import { createProductProfile, listProductProfiles, updateProductProfile } from '../api';
import type { ProductProfile } from '../models';
import ProductProfiles from './ProductProfiles';

vi.mock('../api', /* productProfilesApiMockFactory 提供页面列表与创建请求替身。 */ () => ({
  bindProductProfileItem: vi.fn(),
  createProductProfile: vi.fn(),
  deleteProductProfile: vi.fn(),
  listProductProfiles: vi.fn(),
  unbindProductProfileItem: vi.fn(),
  updateProductProfile: vi.fn(),
}));

// listMock 是列表读取接口的可控替身。
const listMock = vi.mocked(listProductProfiles);
// createMock 是创建接口的可控替身。
const createMock = vi.mocked(createProductProfile);
// updateMock 是更新接口的可控替身。
const updateMock = vi.mocked(updateProductProfile);

// sampleProfile 是列表渲染用的稳定档案。
const sampleProfile: ProductProfile = {
  id: 7,
  code: 'sku-1',
  name: '测试货品',
  specs_json: '{"构成":"全 12 集"}',
  delivery_json: '{"发货":"百度网盘"}',
  after_sales: '7 天补发',
  min_price_mode: 'percent',
  min_price_value: 20,
  enabled: true,
};

// 每个用例前重置替身，避免调用记录跨用例污染。
beforeEach(/* 用例前置重置替身 */ () => {
  vi.clearAllMocks();
  listMock.mockResolvedValue([sampleProfile]);
});

afterEach(/* 卸载页面并清理 DOM。 */ () => {
  cleanup();
});

describe('ProductProfiles 页面', /* 货品档案页面的渲染与创建行为。 */ () => {
  test('列表展示档案名与底价策略', /* 断言档案摘要按策略格式化。 */ async () => {
    render(<ProductProfiles />);
    expect((await screen.findAllByText('测试货品')).length).toBeGreaterThan(0);
    expect(screen.getByText(/最多优惠 20%/)).toBeTruthy();
  });

  test('嵌入聊天抽屉时使用紧凑标题与单列表单', /* 断言 embedded 模式适配窄容器。 */ async () => {
    render(<ProductProfiles embedded />);
    await screen.findAllByText('测试货品');
    // 抽屉内标题降为小号，不占用 4xl 大标题空间。
    expect(screen.getByText('货品档案').className).toContain('text-lg');
    expect(screen.getByText('货品档案').className).not.toContain('text-4xl');
  });

  test('新建表单默认 percent/20 并能提交', /* 断言默认策略与创建调用。 */ async () => {
    createMock.mockResolvedValue(9);
    render(<ProductProfiles />);
    await screen.findAllByText('测试货品');
    fireEvent.click(screen.getByText('新建档案'));
    // 默认策略取值应为 20。
    const valueInput = screen.getByLabelText('策略取值') as HTMLInputElement;
    expect(valueInput.value).toBe('20');
    // 填写名称后保存。
    fireEvent.change(screen.getByLabelText('货品名称'), { target: { value: '新货品' } });
    fireEvent.click(screen.getByText('保存'));
    await waitFor(/* 等待创建接口被调用。 */ () => expect(createMock).toHaveBeenCalledTimes(1));
    expect(createMock.mock.calls[0][0].min_price_mode).toBe('percent');
    expect(createMock.mock.calls[0][0].min_price_value).toBe(20);
  });

  test('编辑 A 后在绑定区选中 B 再保存仍写入 A', /* 断言编辑目标与绑定选择互不影响。 */ async () => {
    // secondProfile 是列表里的第二条档案，用作绑定下拉的干扰项。
    const secondProfile: ProductProfile = { ...sampleProfile, id: 8, code: 'sku-2', name: '第二货品' };
    listMock.mockResolvedValue([sampleProfile, secondProfile]);
    updateMock.mockResolvedValue(undefined);
    render(<ProductProfiles />);
    await screen.findAllByText('测试货品');
    // 打开第一条档案的编辑表单。
    fireEvent.click(screen.getAllByText('编辑')[0]);
    fireEvent.change(screen.getByLabelText('货品名称'), { target: { value: '改名后' } });
    // 在绑定区改选第二条档案：该操作只影响绑定目标，不得改写编辑目标。
    fireEvent.change(screen.getByLabelText('绑定档案'), { target: { value: '8' } });
    fireEvent.click(screen.getByText('保存'));
    await waitFor(/* 等待更新接口被调用。 */ () => expect(updateMock).toHaveBeenCalledTimes(1));
    expect(updateMock.mock.calls[0][0]).toBe(7);
    expect(updateMock.mock.calls[0][1].name).toBe('改名后');
  });
});
