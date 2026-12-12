// knowledge_fusion.go 把关键词命中与向量召回融合成一组知识条目。
// 设计取舍：向量索引是派生缓存，条目正文是唯一事实源；embedding 不可用时只走关键词，结果只增不减。
package engine

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"math"
	"sort"
	"strings"
	"sync"
	"unicode/utf8"

	"xianyu-go/internal/db"
	"xianyu-go/internal/knowledge"
)

// rrfConstant 是 RRF 融合的平滑常数，取值与检索社区常用值一致。
const rrfConstant = 60

// knowledgeVectorCache 缓存条目正文到向量，避免每条消息重复调用 embedding。
var knowledgeVectorCache sync.Map

// fuseRRF 将关键词有序结果与向量结果按倒数排名融合，返回去重后的主键序列。
// keywordIDs 已按命中质量从高到低排序；vectorIDs 已按相似度从高到低排序。
func fuseRRF(keywordIDs []int64, vectorIDs []knowledge.ScoredID, k int) []int64 {
	if k <= 0 {
		return nil
	}
	// scores 是主键到 RRF 得分的映射。
	scores := make(map[int64]float64, len(keywordIDs)+len(vectorIDs))
	// id 是当前关键词结果主键；rank 是它的排名。
	for rank, id := range keywordIDs {
		scores[id] += 1 / float64(rrfConstant+rank+1)
	}
	// item 是当前向量结果；rank 是它的排名。
	for rank, item := range vectorIDs {
		scores[item.ID] += 1 / float64(rrfConstant+rank+1)
	}
	// ids 是所有候选主键。
	ids := make([]int64, 0, len(scores))
	// id 是当前候选主键。
	for id := range scores {
		ids = append(ids, id)
	}
	sort.Slice(ids /* 按融合得分降序、同分按主键升序 */, func(i, j int) bool {
		if scores[ids[i]] == scores[ids[j]] {
			return ids[i] < ids[j]
		}
		return scores[ids[i]] > scores[ids[j]]
	})
	if len(ids) > k {
		ids = ids[:k]
	}
	return ids
}

// WithKnowledgeVector 为回复器注入向量检索能力；embedder 或 store 为空时保持关键词-only。
func (a *AIReplierImpl) WithKnowledgeVector(embedder knowledge.Embedder, store knowledge.VectorStore) *AIReplierImpl {
	if a == nil {
		return a
	}
	a.knowledgeEmbedder = embedder
	a.knowledgeVectors = store
	return a
}

// loadKnowledgeHits 读取候选知识条目并按关键词与向量融合排序。
// userID 是条目归属；cookieID 是账号作用域标识；productID 是货品档案主键（0 表示无）。
func (a *AIReplierImpl) loadKnowledgeHits(ctx context.Context, userID int64, cookieID string, productID int64, text string) []*db.KnowledgeEntry {
	if a == nil || a.store == nil || a.store.KnowledgeEntries == nil {
		return nil
	}
	// candidates 是 global、account 与 product 三个作用域的启用条目。
	candidates := make([]*db.KnowledgeEntry, 0, 16)
	// globalEntries 是全局条目。
	globalEntries, err := a.store.KnowledgeEntries.SearchByScope(ctx, userID, "global", "")
	if err != nil {
		a.logger.Debug("读取全局知识条目失败，降级为不使用知识库", "err", err)
		return nil
	}
	candidates = append(candidates, globalEntries...)
	if strings.TrimSpace(cookieID) != "" {
		// accountEntries 是账号条目。
		accountEntries, accountErr := a.store.KnowledgeEntries.SearchByScope(ctx, userID, "account", cookieID)
		if accountErr == nil {
			candidates = append(candidates, accountEntries...)
		}
	}
	if productID > 0 {
		// productEntries 是货品条目。
		productEntries, productErr := a.store.KnowledgeEntries.SearchByScope(ctx, userID, "product", int64ToString(productID))
		if productErr == nil {
			candidates = append(candidates, productEntries...)
		}
	}
	if len(candidates) == 0 {
		return nil
	}
	// keywordIDs 是关键词命中主键，按命中质量排序。
	keywordIDs := keywordHitIDs(candidates, text)
	// vectorIDs 是向量召回结果；未配置 embedding 时为空。
	vectorIDs := a.vectorHitIDs(ctx, candidates, text)
	// fused 是融合后的主键序列。
	fused := fuseRRF(keywordIDs, vectorIDs, 5)
	if len(fused) == 0 {
		return nil
	}
	// byID 是主键到条目的映射。
	byID := make(map[int64]*db.KnowledgeEntry, len(candidates))
	// entry 是当前候选条目。
	for _, entry := range candidates {
		byID[entry.ID] = entry
	}
	// hits 是按融合顺序展开的条目。
	hits := make([]*db.KnowledgeEntry, 0, len(fused))
	// id 是按融合顺序取出的主键。
	for _, id := range fused {
		// entry、ok 是命中条目与存在标记。
		if entry, ok := byID[id]; ok {
			hits = append(hits, entry)
		}
	}
	// 作用域优先级高于融合得分：货品专属事实不能被全局条目挤到后面。
	sort.SliceStable(hits /* 按作用域优先级排序 */, func(i, j int) bool {
		return knowledgeScopeRank(hits[i].Scope) < knowledgeScopeRank(hits[j].Scope)
	})
	return hits
}

// knowledgeKeywordMinRatio 是关键词命中要求覆盖查询双字片段的最低比例。
//
// 双字切分下，条目只要含「发货」「商品」这类通用词就会命中一个片段；若直接视为命中，
// 长句里的低质量命中会把旧语料 FAQ 挤出注入段（单一事实源只保留知识条目）。
// 取 25% 用于保留「多久能发货」这类短查询（4 个片段命中 1 个即视为相关），
// 同时拒绝「请问你们什么时候发货呢」这类只共享单个通用词的长查询（8 个片段命中 1 个）。
const knowledgeKeywordMinRatio = 0.25

// keywordHitThreshold 返回本查询要求的最低双字命中数，至少为 1。
// trimmed 是去空白后的查询文本，口径与 matchWeight 的双字切分保持一致。
func keywordHitThreshold(trimmed string) int {
	// grams 是查询可切出的双字片段数。
	grams := utf8.RuneCountInString(trimmed) - 1
	if grams < 1 {
		return 1
	}
	// threshold 按比例向上取整；不足一个片段时保底为 1，保证短查询仍可命中。
	threshold := int(math.Ceil(float64(grams) * knowledgeKeywordMinRatio))
	if threshold < 1 {
		return 1
	}
	return threshold
}

// keywordHitIDs 按标题与正文的子串命中返回主键，命中越长排名越靠前。
// 命中片段数低于 keywordHitThreshold 的条目不算命中，避免单个通用双字挤掉旧语料 FAQ。
func keywordHitIDs(entries []*db.KnowledgeEntry, text string) []int64 {
	// trimmed 是去空白的查询文本；空查询不产生关键词命中。
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return nil
	}
	// threshold 是本查询要求的最低双字命中数。
	threshold := keywordHitThreshold(trimmed)
	// scored 是命中条目及其命中长度。
	scored := make([]struct {
		id     int64
		weight int
	}, 0, len(entries))
	// entry 是当前候选条目。
	for _, entry := range entries {
		// weight 是标题与正文的命中长度之和。
		weight := matchWeight(entry.Title, trimmed) + matchWeight(entry.Content, trimmed)
		if weight < threshold {
			continue
		}
		scored = append(scored, struct {
			id     int64
			weight int
		}{id: entry.ID, weight: weight})
	}
	sort.Slice(scored /* 按命中权重降序、同权按主键升序 */, func(i, j int) bool {
		if scored[i].weight == scored[j].weight {
			return scored[i].id < scored[j].id
		}
		return scored[i].weight > scored[j].weight
	})
	// ids 是按权重排序的主键。
	ids := make([]int64, 0, len(scored))
	// item 是当前命中条目。
	for _, item := range scored {
		ids = append(ids, item.id)
	}
	return ids
}

// matchWeight 返回 needle 在 haystack 中按双字切分后的命中数量，用于粗粒度相关度。
func matchWeight(haystack, needle string) int {
	if strings.TrimSpace(haystack) == "" {
		return 0
	}
	// runes 是查询文本的字符。
	runes := []rune(strings.TrimSpace(needle))
	if len(runes) < 2 {
		if strings.Contains(haystack, string(runes)) {
			return 1
		}
		return 0
	}
	// weight 是双字片段命中数。
	weight := 0
	// i 是双字片段起点。
	for i := 0; i+1 < len(runes); i++ {
		// gram 是当前双字片段。
		gram := string(runes[i : i+2])
		if strings.Contains(haystack, gram) {
			weight++
		}
	}
	return weight
}

// vectorHitIDs 用 embedding 召回候选条目；未配置或失败时返回空，调用方回落关键词。
func (a *AIReplierImpl) vectorHitIDs(ctx context.Context, entries []*db.KnowledgeEntry, text string) []knowledge.ScoredID {
	if a.knowledgeEmbedder == nil || a.knowledgeVectors == nil {
		return nil
	}
	// dim 是 embedding 维度；建立索引失败视为不可用。
	if err := a.knowledgeVectors.EnsureIndex(a.knowledgeEmbedder.Dim()); err != nil {
		return nil
	}
	// missing 是尚未缓存的条目。
	missing := make([]*db.KnowledgeEntry, 0, len(entries))
	// entry 是当前候选条目。
	for _, entry := range entries {
		// ok 表示该条目向量是否已缓存。
		if _, ok := knowledgeVectorCache.Load(vectorCacheKey(entry.ID, entry.Content)); !ok {
			missing = append(missing, entry)
		}
	}
	if len(missing) > 0 {
		// texts 是待向量化正文。
		texts := make([]string, 0, len(missing))
		// entry 是当前待向量化条目。
		for _, entry := range missing {
			texts = append(texts, entry.Title+"\n"+entry.Content)
		}
		// vectors、err 是条目向量与失败原因。
		vectors, err := a.knowledgeEmbedder.Embed(ctx, texts)
		if err != nil || len(vectors) != len(missing) {
			a.logger.Debug("知识条目向量化失败，降级为关键词检索", "err", err)
			return nil
		}
		// i、entry 是当前向量下标与条目。
		for i, entry := range missing {
			knowledgeVectorCache.Store(vectorCacheKey(entry.ID, entry.Content), vectors[i])
		}
	}
	// query 是查询向量。
	query, err := a.knowledgeEmbedder.Embed(ctx, []string{text})
	if err != nil || len(query) != 1 {
		return nil
	}
	// 把候选条目写入索引后做 KNN。
	for _, entry := range entries {
		// raw、ok 是缓存的原始值与命中标记。
		if raw, ok := knowledgeVectorCache.Load(vectorCacheKey(entry.ID, entry.Content)); ok {
			// vec、cast 是断言后的向量与成功标记。
			if vec, cast := raw.([]float32); cast {
				_ = a.knowledgeVectors.Put(entry.ID, vec)
			}
		}
	}
	// hits、err 是向量召回结果。
	hits, err := a.knowledgeVectors.Knn(query[0], 5)
	if err != nil {
		return nil
	}
	return hits
}

// vectorCacheKey 生成条目向量缓存键，正文变化时自动失效。
func vectorCacheKey(id int64, content string) string {
	// sum 是正文摘要。
	sum := sha256.Sum256([]byte(content))
	return int64ToString(id) + ":" + hex.EncodeToString(sum[:8])
}

// knowledgeScopeRank 返回作用域优先级；数值越小越优先。
func knowledgeScopeRank(scope string) int {
	switch scope {
	case "product":
		return 0
	case "account":
		return 1
	default:
		return 2
	}
}

// knowledgeEntryInstruction 是知识条目注入段的指令文案。
// 必须声明「优先于店铺通用说明」：条目是运营维护的结论式口径，通用话术会覆盖它。
const knowledgeEntryInstruction = "知识库条目（回答相关问题时以此为据，优先于店铺通用说明）"

// buildKnowledgeEntryContext 把知识条目拼成注入段落。
func buildKnowledgeEntryContext(entries []*db.KnowledgeEntry) string {
	// lines 是逐条知识。
	lines := make([]string, 0, len(entries))
	// entry 是当前知识条目。
	for _, entry := range entries {
		// content 是去空白后的正文。
		content := strings.TrimSpace(entry.Content)
		if content == "" {
			continue
		}
		lines = append(lines, "- "+content)
	}
	if len(lines) == 0 {
		return ""
	}
	return knowledgeEntryInstruction + "：\n" + strings.Join(lines, "\n")
}

// buildKnowledgeInjection 拼装本轮知识注入段，返回带空行分隔前缀的文本。
//
// 段落顺序固定为「确定事实 → 唯一知识源 → 在售清单与库存」：确定事实是该商品的结论，
// 必须压过通用话术；知识源在命中知识条目时只用条目，未命中才回落旧语料 FAQ，
// 保证同一问题不出现两段互相覆盖的答案（单一事实源）；清单与库存与原行为一致。
// 读旧语料失败时返回错误，由调用方按既有语义中止本次生成。
func (a *AIReplierImpl) buildKnowledgeInjection(ctx context.Context, m ChatMessage, live liveKnowledge) (string, error) {
	// knowledge 是旧语料配置（FAQ 与手工在售清单兼容字段）。
	knowledge, err := a.loadKnowledge(ctx)
	if err != nil {
		return "", err
	}
	// entryCtx、entryHit 是知识条目注入段与是否命中；命中即视为唯一知识源。
	entryCtx, entryHit := a.knowledgeEntryPromptWithHit(ctx, m)
	// sections 是候选段，顺序即注入顺序。
	sections := []string{knowledge.buildFactContext(live)}
	if entryHit {
		sections = append(sections, strings.TrimPrefix(entryCtx, "\n\n"))
	} else {
		sections = append(sections, knowledge.buildFAQContext(m.Text))
	}
	sections = append(sections, knowledge.buildCatalogContext(live))
	// out 是最终注入文本；空段跳过，非空段以空行分隔。
	var out strings.Builder
	// section 是当前待追加的知识段。
	for _, section := range sections {
		if strings.TrimSpace(section) == "" {
			continue
		}
		out.WriteString("\n\n")
		out.WriteString(section)
	}
	return out.String(), nil
}

// knowledgeEntryPromptWithHit 在返回注入段的同时报告是否命中条目。
// Reply 用它决定是否回落旧语料 FAQ：命中条目时不再注入旧 FAQ，保证单一事实源。
func (a *AIReplierImpl) knowledgeEntryPromptWithHit(ctx context.Context, m ChatMessage) (string, bool) {
	// 首条消息时按账号配置装配向量能力；未配置或失败时保持关键词-only。
	a.ensureKnowledgeVector(ctx)
	// ownerID、ownerErr 是账号所有者与读取失败原因。
	ownerID, ownerErr := a.store.Cookies.GetOwnerID(ctx, a.cookieID)
	if ownerErr != nil {
		return "", false
	}
	// profileID 是当前商品的货品档案主键；无档案时为 0。
	profileID := int64(0)
	// profile、findErr 是当前商品的档案与查询失败原因。
	if profile, findErr := a.store.ProductProfiles.FindByItem(ctx, a.cookieID, m.ItemID); findErr == nil && profile != nil {
		profileID = profile.ID
	}
	// hits 是融合后的知识条目。
	hits := a.loadKnowledgeHits(ctx, ownerID, a.cookieID, profileID, m.Text)
	if len(hits) == 0 {
		return "", false
	}
	return "\n\n" + buildKnowledgeEntryContext(hits), true
}
