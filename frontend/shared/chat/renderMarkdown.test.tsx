// @vitest-environment jsdom
import { cleanup,render } from '@testing-library/react';
import { afterEach,describe,expect,test } from 'vitest';
import { renderMarkdown } from './renderMarkdown';

afterEach(/* 当前回调隔离每个用例创建的 DOM。 */ () => cleanup());

describe('renderMarkdown', /* 当前测试组验证极简 Markdown 渲染的范围与安全边界。 */ () => {
  test('渲染列表、粗体与行内代码', /* 当前测试验证三种最常用的行内与块级语法。 */ () => {
    // container 是渲染结果容器。
    const { container } = render(<div>{renderMarkdown('- **A** 项\n- `b` 项')}</div>);
    expect(container.querySelectorAll('li')).toHaveLength(2);
    expect(container.querySelector('strong')?.textContent).toBe('A');
    expect(container.querySelector('code')?.textContent).toBe('b');
  });

  test('HTML 标签按纯文本输出', /* 当前测试验证不注入 HTML，避免 XSS。 */ () => {
    // container 是渲染结果容器。
    const { container } = render(<div>{renderMarkdown('<img src=x onerror=alert(1)>')}</div>);
    expect(container.querySelector('img')).toBeNull();
    expect(container.textContent).toContain('<img');
  });

  test('围栏代码块内的 Markdown 不被解析', /* 当前测试验证代码块优先级高于行内语法。 */ () => {
    // container 是渲染结果容器。
    const { container } = render(<div>{renderMarkdown('```\n**not bold**\n```')}</div>);
    expect(container.querySelector('pre code')?.textContent).toContain('**not bold**');
    expect(container.querySelector('strong')).toBeNull();
  });

  test('渲染标题与有序列表', /* 当前测试验证块级结构识别。 */ () => {
    // container 是渲染结果容器。
    const { container } = render(<div>{renderMarkdown('## 标题\n1. 第一\n2. 第二')}</div>);
    expect(container.querySelector('h2')?.textContent).toBe('标题');
    expect(container.querySelectorAll('ol li')).toHaveLength(2);
  });

  test('空文本返回空节点', /* 当前测试验证空输入不产生空段落。 */ () => {
    // container 是渲染结果容器。
    const { container } = render(<div>{renderMarkdown('')}</div>);
    expect(container.textContent).toBe('');
  });

  test('渲染 GFM 管道表格并解析单元格行内语法', /* 当前测试验证运营 Agent 常用的指标表格不再输出竖线原文。 */ () => {
    // tableText 是运营 Agent 输出的指标表格原文，含表头、分隔行、数据行与粗体。
    const tableText = '| 指标 | 值 |\n|---|---|\n| 订单 | 17 单 |\n| 收益 | **29.30 元** |';
    // container 是渲染结果容器。
    const { container } = render(<div>{renderMarkdown(tableText)}</div>);
    expect(container.querySelectorAll('table')).toHaveLength(1);
    expect([...container.querySelectorAll('th')].map(/* 表头文本提取器。 */ node => node.textContent)).toEqual(['指标', '值']);
    expect(container.querySelectorAll('tbody tr')).toHaveLength(2);
    expect(container.querySelector('td strong')?.textContent).toBe('29.30 元');
    expect(container.textContent).not.toContain('---');
  });

  test('表格分隔行的冒号映射为列对齐', /* 当前测试验证左中右对齐标记不落到正文里。 */ () => {
    // tableText 是带三种对齐标记的两列表格。
    const tableText = '| 左 | 中 | 右 |\n| :--- | :---: | ---: |\n| a | b | c |';
    // container 是渲染结果容器。
    const { container } = render(<div>{renderMarkdown(tableText)}</div>);
    // headers 是按列顺序取出的表头节点。
    const headers = [...container.querySelectorAll('th')];
    expect(headers[0].className).toContain('text-left');
    expect(headers[1].className).toContain('text-center');
    expect(headers[2].className).toContain('text-right');
    expect(container.textContent).not.toContain(':---');
  });

  test('普通含竖线文本不被误判为表格', /* 当前测试验证没有分隔行时竖线仍按原文输出。 */ () => {
    // container 是渲染结果容器。
    const { container } = render(<div>{renderMarkdown('区间 a | b 的说明')}</div>);
    expect(container.querySelector('table')).toBeNull();
    expect(container.textContent).toContain('a | b');
  });

  test('分隔行列数与表头不一致时保持原文', /* 当前测试验证残缺表格不会被拆成错误结构。 */ () => {
    // tableText 是表头两列但分隔行仅一列的残缺表格。
    const tableText = '| 指标 | 值 |\n|---|\n| 订单 | 17 单 |';
    // container 是渲染结果容器。
    const { container } = render(<div>{renderMarkdown(tableText)}</div>);
    expect(container.querySelector('table')).toBeNull();
    expect(container.textContent).toContain('| 指标 | 值 |');
  });

  test('表格前后的段落各自独立', /* 当前测试验证表格不被相邻段落吞并。 */ () => {
    // tableText 是段落、表格、段落交替的正文。
    const tableText = '今日预测\n| 指标 | 值 |\n|---|---|\n| 订单 | 17 单 |\n近期日走势';
    // container 是渲染结果容器。
    const { container } = render(<div>{renderMarkdown(tableText)}</div>);
    expect(container.querySelectorAll('p')).toHaveLength(2);
    expect(container.querySelectorAll('table')).toHaveLength(1);
    expect(container.querySelectorAll('tbody tr')).toHaveLength(1);
  });
});
