// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import { createKnowledgeEntry, listKnowledgeEntries } from '../api';
import type { KnowledgeEntry } from '../models';
import Knowledge from './Knowledge';

vi.mock('../api', /* knowledgeApiMockFactory 提供页面列表与创建请求替身。 */ () => ({
  createKnowledgeEntry: vi.fn(),
  deleteKnowledgeEntry: vi.fn(),
  listKnowledgeEntries: vi.fn(),
  rebuildKnowledgeIndex: vi.fn(),
  updateKnowledgeEntry: vi.fn(),
}));

// listMock 是列表读取接口的可控替身。
const listMock = vi.mocked(listKnowledgeEntries);
// createMock 是创建接口的可控替身。
const createMock = vi.mocked(createKnowledgeEntry);

// sampleEntry 是列表渲染用的稳定条目。
const sampleEntry: KnowledgeEntry = {
  id: 3,
  scope: 'global',
  scope_id: '',
  kind: 'policy',
  title: '发货时效',
  content: '48 小时内发出',
  enabled: true,
  source: 'human',
};

// 每个用例前重置替身。
beforeEach(/* 用例前置重置替身 */ () => {
  vi.clearAllMocks();
  listMock.mockResolvedValue([sampleEntry]);
});

afterEach(/* 卸载页面并清理 DOM。 */ () => {
  cleanup();
});

describe('Knowledge 页面', /* 知识库页面的渲染与创建行为。 */ () => {
  test('列表展示条目标题与正文', /* 断言条目摘要渲染。 */ async () => {
    render(<Knowledge />);
    expect((await screen.findAllByText('发货时效')).length).toBeGreaterThan(0);
    expect(screen.getByText('48 小时内发出')).toBeTruthy();
  });

  test('嵌入聊天抽屉时使用紧凑标题', /* 断言 embedded 模式适配窄容器。 */ async () => {
    render(<Knowledge embedded />);
    await screen.findAllByText('发货时效');
    expect(screen.getByText('知识库').className).toContain('text-lg');
    expect(screen.getByText('知识库').className).not.toContain('text-4xl');
  });

  test('新建表单默认全局政策并能提交', /* 断言默认作用域与创建调用。 */ async () => {
    createMock.mockResolvedValue(9);
    render(<Knowledge />);
    await screen.findAllByText('发货时效');
    fireEvent.click(screen.getByText('新建条目'));
    // 默认作用域应为全局。
    expect((screen.getByLabelText('作用域') as HTMLSelectElement).value).toBe('global');
    fireEvent.change(screen.getByLabelText('正文'), { target: { value: '新政策内容' } });
    fireEvent.click(screen.getByText('保存'));
    await waitFor(/* 等待创建接口被调用。 */ () => expect(createMock).toHaveBeenCalledTimes(1));
    expect(createMock.mock.calls[0][0].scope).toBe('global');
  });
});
