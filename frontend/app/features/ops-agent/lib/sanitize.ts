/**
 * sanitize.ts 在渲染前净化运营消息中的模型工具标记。
 *
 * 部分模型会把工具调用直接写成正文标记（<｜｜DSML｜｜ calls> 等），历史消息里已存在
 * 这类脏数据。后端读取侧会清洗，这里再做一层前端兜底：即使接口或缓存漏出原始
 * 标记，界面也只展示自然语言，块内的参数原文同样不会外泄。
 * 语义与 Go 侧 opschat.SanitizeContent 保持一致，便于两侧断言同一份样本。
 */

/** SANITIZE_MAX_ROUNDS 是删除标记的最大轮数；嵌套标记被删掉外层后内层才会露出成对形态。 */
const SANITIZE_MAX_ROUNDS = 8;

/**
 * MARKUP_BLOCK_PATTERN 匹配一对完整的工具标记块：开标签到其后第一个闭标签。
 * 区间整体删除，避免块内参数原文漏出；标签体限定在同一行内，防止被截断的开标签吞掉后文。
 */
const MARKUP_BLOCK_PATTERN = /<\s*[｜|]+\s*｜DSML｜\s*[｜|]+[^>\n]*>[\s\S]*?<\s*\/\s*[｜|]+\s*｜DSML｜\s*[｜|]+[^>\n]*>/gi;

/** MARKUP_TAG_PATTERN 匹配单个带 `>` 的标记标签，兼容全角与半角竖线以及畸形多余竖线。 */
const MARKUP_TAG_PATTERN = /<\s*\/?\s*[｜|]+\s*｜DSML｜\s*[｜|]+[^>\n]*>/gi;

/** MARKUP_RESIDUE_PATTERN 匹配被截断的标记开头，并吞掉紧随其后的半截标签名。 */
const MARKUP_RESIDUE_PATTERN = /<\s*\/?\s*[｜|]+\s*｜DSML｜\s*[｜|]+[ \t]*[A-Za-z_]*/gi;

/**
 * SPECIAL_TOKEN_PATTERN 匹配 <|…|> 形态的特殊 token，例如 <|endoftext|>。
 * 名字必须至少含一个 ASCII 字母：纯数字的 <|5|> 更像人工编号，
 * 保留它可以避免把编号与阈值比较符号误删。
 */
const SPECIAL_TOKEN_PATTERN = /<\s*[｜|]+\s*[A-Za-z0-9_]*[A-Za-z][A-Za-z0-9_]*\s*[｜|]+\s*>/gi;

/** BLANK_LINE_PATTERN 匹配三个及以上连续换行，用于把多余空行压成一个空行。 */
const BLANK_LINE_PATTERN = /(?:\r?\n){3,}/g;

/**
 * sanitizeOpsContent 清除正文中的模型工具标记块与残留 token，
 * 把三个及以上连续换行压成一个空行，并去掉首尾空白。
 * 对不含标记的纯文本只做空行与首尾空白归一，结果可安全重复调用（幂等）。
 */
export const sanitizeOpsContent = (content: string): string => {
  /** text 是逐轮删除标记后的正文。 */
  let text = content;
  /** round 是当前的删除轮次，用于给畸形嵌套标记设收敛上限。 */
  let round = 0;
  while (round < SANITIZE_MAX_ROUNDS) {
    /** cleaned 是本轮删掉块、标签、残留 token 与特殊 token 后的正文。 */
    const cleaned = text
      .replace(MARKUP_BLOCK_PATTERN, '')
      .replace(MARKUP_TAG_PATTERN, '')
      .replace(MARKUP_RESIDUE_PATTERN, '')
      .replace(SPECIAL_TOKEN_PATTERN, '');
    /** 本轮没有变化说明标记已删干净，后续轮次只会重复同样的替换。 */
    if (cleaned === text) break;
    text = cleaned;
    round += 1;
  }
  return text.replace(BLANK_LINE_PATTERN, '\n\n').trim();
};
