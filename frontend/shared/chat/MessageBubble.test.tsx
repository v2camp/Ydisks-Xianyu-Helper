// @vitest-environment jsdom
import { cleanup, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, test } from 'vitest';
import { MessageBubble } from './MessageBubble';

afterEach(/* 每个用例结束后卸载渲染树，避免跨用例的 DOM 残留。 */ () => cleanup());

describe('MessageBubble', /* 用例组验证三种消息方向、元信息与 bare 内容渲染。 */ () => {
  test('incoming 左对齐并渲染作者、头像、时间与状态', /* 验证对方消息保留头像与元信息行。 */ () => {
    render(
      <MessageBubble
        role="incoming"
        author="买家"
        avatar={<span data-testid="peer-avatar">头像</span>}
        timestamp="10:00"
        status={<span data-testid="peer-status">已读</span>}
        testId="incoming-bubble"
      >
        你好
      </MessageBubble>,
    );
    // bubble 是气泡最外层，用于断言方向对齐。
    const bubble = screen.getByTestId('incoming-bubble');
    expect(bubble.className).toContain('justify-start');
    expect(screen.getByText('买家')).toBeTruthy();
    expect(screen.getByTestId('peer-avatar')).toBeTruthy();
    expect(screen.getByText('10:00')).toBeTruthy();
    expect(screen.getByTestId('peer-status')).toBeTruthy();
    expect(screen.getByText('你好').className).toContain('bg-white');
  });

  test('tone=ai 使用 AI 语义色且保持右对齐', /* 验证 AI 回复与人工回复的配色区分。 */ () => {
    render(
      <MessageBubble role="outgoing" tone="ai" testId="ai-bubble">
        亲，这款已经是活动价啦
      </MessageBubble>,
    );
    // bubble 是 AI 回复气泡的最外层容器。
    const bubble = screen.getByTestId('ai-bubble');
    expect(bubble.className).toContain('justify-end');
    // body 是气泡正文，用于断言语义色替换。
    const body = screen.getByText('亲，这款已经是活动价啦');
    expect(body.className).toContain('bg-accent-100');
    expect(body.className).not.toContain('bg-brand-500');
  });

  test('outgoing 右对齐并使用品牌色气泡', /* 验证本人消息靠右且气泡配色区分方向。 */ () => {
    render(
      <MessageBubble
        role="outgoing"
        author="我"
        avatar={<span data-testid="self-avatar">我</span>}
        timestamp="10:01"
        status={<span data-testid="send-status">已发送</span>}
        testId="outgoing-bubble"
      >
        收到
      </MessageBubble>,
    );
    // bubble 是气泡最外层，用于断言方向对齐。
    const bubble = screen.getByTestId('outgoing-bubble');
    expect(bubble.className).toContain('justify-end');
    expect(screen.getByTestId('self-avatar')).toBeTruthy();
    expect(screen.getByTestId('send-status')).toBeTruthy();
    expect(screen.getByText('收到').className).toContain('bg-brand-500');
  });

  test('system 居中并使用灰色提示样式', /* 验证系统提示不带头像且文字居中。 */ () => {
    render(
      <MessageBubble role="system" timestamp="10:02" testId="system-bubble">
        订单状态已更新
      </MessageBubble>,
    );
    // bubble 是系统提示最外层，用于断言居中布局。
    const bubble = screen.getByTestId('system-bubble');
    expect(bubble.className).toContain('justify-center');
    // content 是系统提示的内容容器，用于断言灰底与居中文本。
    const content = screen.getByText('订单状态已更新');
    expect(content.className).toContain('bg-slate-100');
    expect(content.className).toContain('text-center');
    expect(screen.getByText('10:02')).toBeTruthy();
  });

  test('bare 时只渲染对齐外壳与内容，不套气泡背景', /* 验证图片、视频与卡片可自带视觉样式。 */ () => {
    render(
      <MessageBubble
        role="outgoing"
        bare
        contentClassName="media-wrapper"
        author="我"
        timestamp="10:03"
        testId="bare-bubble"
      >
        <img data-testid="bare-media" alt="聊天图片" src="https://example.com/1.png" />
      </MessageBubble>,
    );
    // media 是 bare 模式下的自定义内容节点。
    const media = screen.getByTestId('bare-media');
    expect(media).toBeTruthy();
    // wrapper 是 bare 模式下包裹内容的容器，用于断言不附加气泡背景。
    const wrapper = media.parentElement as HTMLElement;
    expect(wrapper.className).toContain('media-wrapper');
    expect(wrapper.className).not.toContain('bg-brand-500');
    expect(wrapper.className).not.toContain('rounded-2xl');
    expect(screen.getByTestId('bare-bubble').className).toContain('justify-end');
    expect(screen.getByText('我')).toBeTruthy();
    expect(screen.getByText('10:03')).toBeTruthy();
  });
});
