// knowledge_legacy.go 承载旧语料配置向知识条目的迁移与兼容投影。
//
// 迁移方向是单向的：ai_knowledge_config 的 FAQ 一次性转成 knowledge_entries 条目，
// 之后以知识条目为唯一事实源；旧键只保留读取兼容，不再新增条目。
// 投影仅在知识条目未命中时使用，用于升级期保持回答行为不变。
package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"xianyu-go/internal/db"
)

// legacyFAQTitleMaxRunes 是迁移条目标题的最大字符数，防止组合词爆长。
const legacyFAQTitleMaxRunes = 200

// MigrateLegacyFAQ 把指定用户的旧语料 FAQ 迁入知识条目，返回新增条数。
//
// 幂等键是「作用域 global + 类型 answer + 来源 human + 标题 + 正文」：任一同键条目已存在
// 即跳过，因此重复执行不会产生重复知识。答案为空或仅空白的 FAQ 直接跳过——它没有可注入内容。
// 迁移只读旧键、只写知识表，不改动旧配置本身，回滚只需删除新增条目。
func MigrateLegacyFAQ(ctx context.Context, store *db.Store, userID int64) (int, error) {
	if store == nil || store.KnowledgeEntries == nil {
		return 0, fmt.Errorf("知识条目仓储未装配")
	}
	// raw 是旧语料配置原文；读取失败直接返回错误，不静默跳过。
	raw, err := store.Settings.Get(ctx, settingAIKnowledgeKey)
	if err != nil {
		return 0, fmt.Errorf("读取旧语料配置失败: %w", err)
	}
	if strings.TrimSpace(raw) == "" {
		return 0, nil
	}
	// cfg 是解析出的旧语料配置。
	var cfg aiKnowledgeConfig
	// unmarshalErr 是旧语料 JSON 解析失败原因。
	if unmarshalErr := json.Unmarshal([]byte(raw), &cfg); unmarshalErr != nil {
		return 0, fmt.Errorf("解析旧语料配置失败: %w", unmarshalErr)
	}
	// existing 是已有的全部全局条目（含已禁用），用于幂等比对。
	// 必须包含禁用条目：管理员关闭某条迁移结果后再执行迁移，不得重建启用副本。
	existing, err := store.KnowledgeEntries.ListAllByScope(ctx, userID, "global", "")
	if err != nil {
		return 0, fmt.Errorf("读取既有知识条目失败: %w", err)
	}
	// seen 是「标题\x00正文」到存在性的索引。
	seen := make(map[string]struct{}, len(existing))
	// entry 是当前既有条目。
	for _, entry := range existing {
		seen[legacyDedupKey(entry.Title, entry.Content)] = struct{}{}
	}
	// created 是本次新增条数。
	created := 0
	// item 是当前待迁移的 FAQ。
	for _, item := range cfg.FAQ {
		// answer 是去空白后的答案；空答案没有可注入内容，跳过。
		answer := strings.TrimSpace(item.Answer)
		if answer == "" {
			continue
		}
		// title 是分类与命中词拼接的标题，保证人对得上原配置。
		title := legacyFAQTitle(item.Category, item.Match)
		// key 是幂等键。
		key := legacyDedupKey(title, answer)
		// exists 表示同键条目是否已存在。
		if _, exists := seen[key]; exists {
			continue
		}
		// entry 是待写入的知识条目：全局、answer 类型、人工来源。
		entry := &db.KnowledgeEntry{
			UserID: userID, Scope: "global", ScopeID: "", Kind: "answer",
			Title: title, Content: answer, Enabled: true, Source: "human",
		}
		// createErr 是写入知识条目的失败原因。
		if createErr := store.KnowledgeEntries.Create(ctx, entry); createErr != nil {
			return created, fmt.Errorf("迁移 FAQ 条目失败: %w", createErr)
		}
		seen[key] = struct{}{}
		created++
	}
	return created, nil
}

// legacyFAQTitle 生成迁移条目标题：分类与命中词以竖线拼接，超长按字符截断。
func legacyFAQTitle(category, match string) string {
	// parts 是标题组成片段，空片段忽略。
	parts := make([]string, 0, 2)
	// categoryText 是去空白后的分类名；空分类不参与标题。
	categoryText := strings.TrimSpace(category)
	if categoryText != "" {
		parts = append(parts, categoryText)
	}
	// matchText 是去空白后的命中词；空命中词不参与标题。
	matchText := strings.TrimSpace(match)
	if matchText != "" {
		parts = append(parts, matchText)
	}
	// title 是拼接后的标题。
	title := strings.Join(parts, "|")
	if title == "" {
		// 分类与命中词都为空时用固定前缀，避免空标题无法比对。
		title = "旧语料|未分类"
	}
	// runes 是标题字符序列，用于按字符截断。
	runes := []rune(title)
	if len(runes) > legacyFAQTitleMaxRunes {
		return string(runes[:legacyFAQTitleMaxRunes])
	}
	return title
}

// legacyDedupKey 生成幂等键：标题与正文以不可见分隔符连接。
func legacyDedupKey(title, content string) string {
	return title + "\x00" + content
}
