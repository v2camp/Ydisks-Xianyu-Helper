import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, test } from 'vitest';
import YdisksLogo, { YdisksBrandIcon } from './YdisksLogo';

describe('YdisksLogo', /* 当前回调处理用户交互或异步状态变化。 */ () => {
  test('renders the blue kunpeng brand image', /* 当前回调处理用户交互或异步状态变化。 */ () => {
    // html 渲染后的 HTML。
    const html = renderToStaticMarkup(<YdisksLogo />);
    expect(html).toContain('src="/static/kunpeng-logo.png"');
    expect(html).toContain('alt="鲲鹏品牌标志"');
    expect(html).not.toContain('viewBox="0 0 256 256"');
  });

  test('renders the gradient squircle wrapper with white kunpeng image', /* 当前回调处理用户交互或异步状态变化。 */ () => {
    // html 渲染后的 HTML。
    const html = renderToStaticMarkup(<YdisksBrandIcon />);
    expect(html).toContain('viewBox="0 0 120 120"');
    expect(html).toContain('id="login-squircle-gradient"');
    expect(html).toContain('src="/static/kunpeng-logo-white.png"');
    expect(html).toContain('w-12 h-12');
  });
});
