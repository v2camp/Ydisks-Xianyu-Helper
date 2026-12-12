// Package market 实现市场情报的领域规则：标题聚类、机会评分、风险识别与利润测算。
// 本包只包含确定性纯函数，不访问数据库、平台或网络，便于表驱动测试。
package market

import (
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"strings"
	"unicode"
)

// titleNoiseWords 是从标题中剔除的营销噪音词，不承载商品身份。
var titleNoiseWords = []string{"全新", "秒发", "包更新", "永久有效", "自动发货", "现货", "特价", "低价"}

// similarityThreshold 是同款标题合并所需的最低相似度。
const similarityThreshold = 0.7

// ClusterItem 是参与聚类的最小商品事实。
type ClusterItem struct {
	// ItemID 是平台商品标识，簇内唯一。
	ItemID string
	// CategoryID 是平台类目标识，不同类目不合并。
	CategoryID string
	// Title 是商品标题原文。
	Title string
	// PriceCents 是商品标价，单位分。
	PriceCents int64
}

// Cluster 是同款商品簇及其价格参考。
type Cluster struct {
	// Key 是簇键，形如 "categoryID:minFingerprint"。
	Key string
	// MedianCents 是簇内价格中位数，单位分。
	MedianCents int64
	// ItemIDs 是簇内商品标识，按字典序排列。
	ItemIDs []string
}

// NormalizeTitle 归一化标题：转小写、去噪音词、去标点与多余空白，只保留字母、数字与 CJK 字符。
func NormalizeTitle(raw string) string {
	// lower 是转小写后的标题。
	lower := strings.ToLower(raw)
	// word 是当前待剔除的营销噪音词。
	for _, word := range titleNoiseWords {
		lower = strings.ReplaceAll(lower, word, " ")
	}
	// builder 收集保留字符；其余字符统一变成空格便于分词。
	var builder strings.Builder
	// r 是当前遍历到的标题字符。
	for _, r := range lower {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			builder.WriteRune(r)
			continue
		}
		builder.WriteRune(' ')
	}
	return strings.Join(strings.Fields(builder.String()), " ")
}

// TitleFingerprint 返回归一化标题的 SHA-256 前 16 位十六进制指纹。
func TitleFingerprint(normalized string) string {
	// sum 是归一化标题的摘要。
	sum := sha256.Sum256([]byte(normalized))
	return hex.EncodeToString(sum[:])[:16]
}

// TokenSimilarity 计算两段标题的字符集合 Jaccard 相似度，范围 0 到 1。
// 使用字符集合而非词集合，是因为中文标题没有稳定分词边界。
func TokenSimilarity(a, b string) float64 {
	// setA、setB 是两个标题的字符集合，忽略空格。
	setA := titleRuneSet(a)
	// setB 是第二个标题的字符集合，忽略空格。
	setB := titleRuneSet(b)
	if len(setA) == 0 || len(setB) == 0 {
		return 0
	}
	// intersection 是两个集合的交集大小。
	intersection := 0
	// r 是第一个集合中的当前字符。
	for r := range setA {
		// ok 指示该字符是否同时出现在第二个集合中。
		if _, ok := setB[r]; ok {
			intersection++
		}
	}
	// union 是两个集合的并集大小。
	union := len(setA) + len(setB) - intersection
	return float64(intersection) / float64(union)
}

// titleRuneSet 返回文本的字符集合，忽略空白。
func titleRuneSet(text string) map[rune]struct{} {
	// set 是字符集合。
	set := make(map[rune]struct{}, len(text))
	// r 是当前遍历到的文本字符，空白字符不进入集合。
	for _, r := range text {
		if unicode.IsSpace(r) {
			continue
		}
		set[r] = struct{}{}
	}
	return set
}

// clusterGroup 是聚类过程中按精确指纹分出的初始组。
type clusterGroup struct {
	// categoryID 是组所属类目。
	categoryID string
	// fingerprint 是组内标题的精确指纹。
	fingerprint string
	// normalized 是组代表标题的归一化文本，用于相似度比较。
	normalized string
	// items 是组内商品。
	items []ClusterItem
}

// ClusterListings 把商品按类目与标题相似度聚成同款簇，结果按簇键排序。
func ClusterListings(items []ClusterItem) []Cluster {
	if len(items) == 0 {
		return nil
	}
	// groups 是按类目与精确指纹分出的初始组。
	groups := make([]*clusterGroup, 0, len(items))
	// index 保存类目、指纹到组下标的映射。
	index := make(map[string]int, len(items))
	// item 是当前遍历到的待聚类商品。
	for _, item := range items {
		// normalized 是当前商品的归一化标题。
		normalized := NormalizeTitle(item.Title)
		// fingerprint 是精确分组键；空标题用商品标识隔离，避免空标题互相合并。
		fingerprint := TitleFingerprint(normalized)
		if normalized == "" {
			fingerprint = "item:" + item.ItemID
		}
		// key 是初始组键。
		key := item.CategoryID + "\x00" + fingerprint
		// position、ok 是命中组的下标与该组是否已存在。
		if position, ok := index[key]; ok {
			groups[position].items = append(groups[position].items, item)
			continue
		}
		index[key] = len(groups)
		groups = append(groups, &clusterGroup{
			categoryID: item.CategoryID, fingerprint: fingerprint,
			normalized: normalized, items: []ClusterItem{item},
		})
	}
	// parent 是并查集父指针，用于合并相似组。
	parent := make([]int, len(groups))
	// i 是当前待初始化父指针的组下标，初始时每组自成一类。
	for i := range parent {
		parent[i] = i
	}
	// find 返回下标所在集合的根。
	var find func(int) int
	find = func(i int) int {
		if parent[i] != i {
			parent[i] = find(parent[i])
		}
		return parent[i]
	}
	// union 合并两个下标所在集合。
	union := func(a, b int) {
		// rootA、rootB 是两个下标所在集合的根，根不同才需要合并。
		rootA, rootB := find(a), find(b)
		if rootA != rootB {
			parent[rootB] = rootA
		}
	}
	// i 是当前参与相似度比较的组下标。
	for i := 0; i < len(groups); i++ {
		// j 是位于 i 之后、与 i 比较相似度的组下标。
		for j := i + 1; j < len(groups); j++ {
			if groups[i].categoryID != groups[j].categoryID {
				continue
			}
			if groups[i].normalized == "" || groups[j].normalized == "" {
				continue
			}
			if TokenSimilarity(groups[i].normalized, groups[j].normalized) >= similarityThreshold {
				union(i, j)
			}
		}
	}
	// merged 是按根归并的簇成员。
	merged := make(map[int][]int, len(groups))
	// i 是当前待归并到根所在簇的组下标。
	for i := range groups {
		// root 是当前组经并查集压缩后的根下标。
		root := find(i)
		merged[root] = append(merged[root], i)
	}
	// clusters 是最终结果。
	clusters := make([]Cluster, 0, len(merged))
	// members 是一簇内全部初始组的下标。
	for _, members := range merged {
		// categoryID 是簇所属类目。
		categoryID := groups[members[0]].categoryID
		// minFingerprint 是组内字典序最小的指纹，作为稳定簇键。
		minFingerprint := groups[members[0]].fingerprint
		// clusterItems 是簇内全部商品。
		clusterItems := make([]ClusterItem, 0, len(members))
		// member 是簇内当前遍历到的初始组下标。
		for _, member := range members {
			clusterItems = append(clusterItems, groups[member].items...)
			if groups[member].fingerprint < minFingerprint {
				minFingerprint = groups[member].fingerprint
			}
		}
		// prices 是簇内价格，用于求中位数。
		prices := make([]int64, 0, len(clusterItems))
		// itemIDs 是簇内商品标识。
		itemIDs := make([]string, 0, len(clusterItems))
		// item 是簇内当前商品，用于收集价格与商品标识。
		for _, item := range clusterItems {
			prices = append(prices, item.PriceCents)
			itemIDs = append(itemIDs, item.ItemID)
		}
		sort.Slice(prices, func(i, j int) bool { return prices[i] < prices[j] })
		sort.Strings(itemIDs)
		clusters = append(clusters, Cluster{
			Key:         categoryID + ":" + minFingerprint,
			MedianCents: medianCents(prices),
			ItemIDs:     itemIDs,
		})
	}
	sort.Slice(clusters, func(i, j int) bool { return clusters[i].Key < clusters[j].Key })
	return clusters
}

// medianCents 返回有序价格的中位数；偶数个取中间两值之和的一半。
func medianCents(sortedPrices []int64) int64 {
	if len(sortedPrices) == 0 {
		return 0
	}
	// middle 是有序价格的中点下标，偶数个时取中间两值。
	middle := len(sortedPrices) / 2
	if len(sortedPrices)%2 == 1 {
		return sortedPrices[middle]
	}
	return (sortedPrices[middle-1] + sortedPrices[middle]) / 2
}
