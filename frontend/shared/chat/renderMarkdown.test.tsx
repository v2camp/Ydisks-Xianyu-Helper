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
});
