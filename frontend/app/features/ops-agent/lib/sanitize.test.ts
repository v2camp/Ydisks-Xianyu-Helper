import { describe, expect, test } from 'vitest';
import { sanitizeOpsContent } from './sanitize';

describe('sanitizeOpsContent', /* 当前测试组验证运营消息净化的标记删除与空白归一。 */ () => {
  test('删除完整工具标记块与其参数原文', /* 当前测试验证块内参数不会漏到界面上。 */ () => {
    // raw 是夹杂原生工具调用标记与参数原文的正文。
    const raw = '已核对。\n<｜｜DSML｜｜ calls>\n<｜｜DSML｜｜ invoke name="item_get">\n<｜｜DSML｜｜ parameter name="item_id">SN001</｜｜DSML｜｜ parameter>\n</｜｜DSML｜｜ invoke>\n</｜｜DSML｜｜ calls>';
    // got 是净化后的正文。
    const got = sanitizeOpsContent(raw);
    expect(got).toBe('已核对。');
    expect(got).not.toContain('｜DSML｜');
    expect(got).not.toContain('SN001');
  });

  test('删除残留与特殊 token', /* 当前测试验证截断标记与 <|…|> 形态 token。 */ () => {
    expect(sanitizeOpsContent('结论如下。<｜｜DSML｜｜ invoke name="item_get">')).toBe('结论如下。');
    expect(sanitizeOpsContent('结论如下。\n<｜｜DSML｜｜ cal')).toBe('结论如下。');
    expect(sanitizeOpsContent('结论如下。<|｜DSML｜|>')).toBe('结论如下。');
    expect(sanitizeOpsContent('结论如下。<|endoftext|>')).toBe('结论如下。');
  });

  test('压掉多余空行并去掉首尾空白', /* 当前测试验证空白归一。 */ () => {
    expect(sanitizeOpsContent('\n\n第一行\n\n\n\n第二行   \n\n')).toBe('第一行\n\n第二行');
  });

  test('只含普通文本的正文保持不变', /* 当前测试验证净化不会误删正常内容。 */ () => {
    // raw 是不含模型标记的普通正文。
    const raw = '订单 <100 元的商品已全部发货。\n第 2 行与 `代码` 保持不变。';
    expect(sanitizeOpsContent(raw)).toBe(raw);
  });

  test('纯数字尖括号片段与比较符号不被误删', /* 当前测试验证特殊 token 正则不会误伤编号与比较符号。 */ () => {
    // raw 是含纯数字尖括号片段与比较符号的正文。
    const raw = '编号 <|5|> 与阈值 <|9|> 都要保留，比较 3<4 也不能变。';
    expect(sanitizeOpsContent(raw)).toBe(raw);
  });

  test('净化结果幂等', /* 当前测试验证重复净化不再变化。 */ () => {
    // raw 是同时含块、特殊 token 与正常正文的脏回复。
    const raw = '已核对。\n\n\n<｜｜DSML｜｜ calls>\n<｜｜DSML｜｜ invoke name="item_get">\n</｜｜DSML｜｜ invoke>\n</｜｜DSML｜｜ calls>\n<|endoftext|>\n结果：3 条待处理。';
    // once 是首次净化结果。
    const once = sanitizeOpsContent(raw);
    expect(sanitizeOpsContent(once)).toBe(once);
    expect(once).toContain('结果：3 条待处理。');
  });
});
