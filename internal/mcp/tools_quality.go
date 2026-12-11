// tools_quality.go 注册运营 Agent 的客服质量只读工具：会话信号、质量指标、
// 单会话明细、货品档案与知识库条目读取。
//
// 安全边界：全部为只读查询，返回值不含 Cookie、令牌、卡密正文与 API 密钥；
// 会话正文按原样返回给运营 Agent 用于判断，但仅在管理员身份下可读。
package mcp

import (
	"context"
	"strings"

	knowledgeadminapp "xianyu-go/internal/application/knowledgeadmin"
	productprofileapp "xianyu-go/internal/application/productprofile"
	qualityinsightapp "xianyu-go/internal/application/qualityinsight"
	"xianyu-go/internal/toolkit"
)

// conversationSignalDTO 是一条会话质量信号的运营视图。
type conversationSignalDTO struct {
	// AccountID 是账号标识。
	AccountID string `json:"account_id"`
	// ChatID 是会话标识。
	ChatID string `json:"chat_id"`
	// Verdict 是主信号标签。
	Verdict string `json:"verdict"`
	// Verdicts 是命中的全部标签。
	Verdicts []string `json:"verdicts"`
	// BuyerText 是最近一条买家文本。
	BuyerText string `json:"buyer_text,omitempty"`
	// SellerText 是最近一条卖家文本。
	SellerText string `json:"seller_text,omitempty"`
	// SentAt 是最近一条消息时间（Unix 毫秒）。
	SentAt int64 `json:"sent_at"`
	// MessageCount 是会话消息条数。
	MessageCount int `json:"message_count"`
}

// conversationSignalResult 是信号列表响应。
type conversationSignalResult struct {
	// Days 是实际生效的时间窗天数。
	Days int `json:"days"`
	// Total 是过滤后的总数。
	Total int `json:"total"`
	// Page 是当前页号。
	Page int `json:"page"`
	// PageSize 是单页条数。
	PageSize int `json:"page_size"`
	// Signals 是当前页信号。
	Signals []conversationSignalDTO `json:"signals"`
}

// qualityMetricsDTO 是质量指标概览。
type qualityMetricsDTO struct {
	// Days 是实际生效的时间窗天数。
	Days int `json:"days"`
	// Total 是会话总数。
	Total int `json:"total"`
	// Counts 是标签到数量的映射。
	Counts map[string]int `json:"counts"`
	// Note 是口径说明，提醒通过率不可当作质量分数。
	Note string `json:"note"`
}

// conversationDetailDTO 是单会话明细。
type conversationDetailDTO struct {
	// AccountID 是账号标识。
	AccountID string `json:"account_id"`
	// ChatID 是会话标识。
	ChatID string `json:"chat_id"`
	// Messages 是按时间升序的消息。
	Messages []conversationMessageDTO `json:"messages"`
}

// conversationMessageDTO 是单条会话消息。
type conversationMessageDTO struct {
	// Direction 是消息方向。
	Direction string `json:"direction"`
	// Source 是回复来源。
	Source string `json:"source"`
	// Content 是消息正文。
	Content string `json:"content"`
	// SentAt 是消息时间（Unix 毫秒）。
	SentAt int64 `json:"sent_at"`
}

// productProfileDTO 是货品档案的运营视图。
type productProfileDTO struct {
	// ID 是档案主键。
	ID int64 `json:"profile_id"`
	// Code 是货品编码。
	Code string `json:"code"`
	// Name 是货品名称。
	Name string `json:"name"`
	// CardID 是关联卡券主键；0 表示未关联。
	CardID int64 `json:"card_id,omitempty"`
	// SpecsJSON 是构成与属性 JSON 原文。
	SpecsJSON string `json:"specs_json,omitempty"`
	// DeliveryJSON 是发货与售后 JSON 原文。
	DeliveryJSON string `json:"delivery_json,omitempty"`
	// AfterSales 是售后口径。
	AfterSales string `json:"after_sales,omitempty"`
	// MinPriceMode 是底价策略模式。
	MinPriceMode string `json:"min_price_mode"`
	// MinPriceValue 是策略取值：percent 为百分比，amount/fixed 为分。
	MinPriceValue int `json:"min_price_value"`
	// Enabled 表示档案是否参与注入。
	Enabled bool `json:"enabled"`
}

// knowledgeEntryDTO 是知识条目的运营视图。
type knowledgeEntryDTO struct {
	// ID 是条目主键。
	ID int64 `json:"entry_id"`
	// Scope 是作用域：global/account/product。
	Scope string `json:"scope"`
	// ScopeID 是作用域标识。
	ScopeID string `json:"scope_id,omitempty"`
	// Kind 是条目类型：policy/answer/sop/method。
	Kind string `json:"kind"`
	// Title 是条目标题。
	Title string `json:"title"`
	// Content 是条目正文。
	Content string `json:"content"`
	// Enabled 表示条目是否参与检索。
	Enabled bool `json:"enabled"`
	// Source 是条目来源：human/agent_proposed。
	Source string `json:"source"`
}

// RegisterQualityTools 保留 MCP 端点方法形态，转发到共享注册器实现。
func (e *Endpoint) RegisterQualityTools(quality *qualityinsightapp.Service, profiles *productprofileapp.Service, knowledge *knowledgeadminapp.Service) {
	RegisterQualityTools(e, quality, profiles, knowledge)
}

// RegisterQualityTools 把质量与事实源只读工具登记到任意注册器；MCP 与运营 Agent 共用。
// 任一端口为 nil 时跳过对应工具，支持部分能力装配。
func RegisterQualityTools(r toolkit.Registrar, quality *qualityinsightapp.Service, profiles *productprofileapp.Service, knowledge *knowledgeadminapp.Service) {
	if quality == nil && profiles == nil && knowledge == nil {
		return
	}
	registerQualitySignalTools(r, quality)
	registerQualityProfileTools(r, profiles)
	registerQualityKnowledgeTools(r, knowledge)
}

// registerQualitySignalTools 注册会话信号、质量指标与单会话明细三个只读工具。
func registerQualitySignalTools(r toolkit.Registrar, quality *qualityinsightapp.Service) {
	if quality == nil {
		return
	}
	// daysArg 是时间窗参数定义。
	daysArg := ArgSpec{Name: "days", Type: ArgInteger, Description: "时间窗天数，默认 7，上限 90。"}
	// pageArg 是页号参数定义。
	pageArg := ArgSpec{Name: "page", Type: ArgInteger, Description: "页号，从 1 开始，默认 1。"}
	// pageSizeArg 是单页条数参数定义。
	pageSizeArg := ArgSpec{Name: "page_size", Type: ArgInteger, Description: "单页条数，默认 20，上限 200。"}
	// accountArg 是账号过滤参数定义。
	accountArg := ArgSpec{Name: "account_id", Type: ArgString, Description: "只取指定账号（cookie_id）；省略表示全部账号。"}
	r.RegisterTools(
		ToolDef{
			Name: "list_conversation_signals",
			Description: "列出客服会话质量信号：auto-failed、human-correction、delivery-deflection、repeat-ask、baseline。" +
				"按严重程度排序，是启发式初筛，进入优化动作前必须人工确认。只读。",
			Args: []ArgSpec{daysArg, pageArg, pageSizeArg, accountArg,
				{Name: "verdict", Type: ArgString, Description: "只看某个标签，例如 human-correction；省略表示全部。"}},
			Handler: func(ctx context.Context, identity *CallIdentity, args Arguments) (any, error) {
				// page、pageSize 是分页参数。
				page, pageSize := args.OptionalInt("page", 1), args.OptionalInt("page_size", 20)
				// rows、total、err 是当前页信号、过滤后总数与失败原因。
				rows, total, err := quality.ListSignals(ctx, identity.UserID, args.OptionalString("account_id", ""),
					args.OptionalInt("days", 0), page, pageSize, args.OptionalString("verdict", ""))
				if err != nil {
					return nil, err
				}
				// items 是 MCP 视图切片。
				items := make([]conversationSignalDTO, 0, len(rows))
				// row 是当前信号。
				for _, row := range rows {
					items = append(items, conversationSignalDTO{
						AccountID: row.CookieID, ChatID: row.ChatID, Verdict: row.Verdict, Verdicts: row.Verdicts,
						BuyerText: row.BuyerText, SellerText: row.SellerText,
						SentAt: row.SentAtMillis, MessageCount: row.MessageCount,
					})
				}
				return conversationSignalResult{Days: args.OptionalInt("days", 7), Total: total,
					Page: page, PageSize: pageSize, Signals: items}, nil
			},
		},
		ToolDef{
			Name: "get_ai_quality_metrics",
			Description: "返回客服质量指标概览：时间窗内各信号标签的会话数量。" +
				"通过率不可当作质量分数，本工具只暴露计数与口径说明。只读。",
			Args: []ArgSpec{daysArg, accountArg},
			Handler: func(ctx context.Context, identity *CallIdentity, args Arguments) (any, error) {
				// metrics、err 是概览与失败原因。
				metrics, err := quality.Metrics(ctx, identity.UserID, args.OptionalString("account_id", ""), args.OptionalInt("days", 0))
				if err != nil {
					return nil, err
				}
				return qualityMetricsDTO{Days: metrics.Days, Total: metrics.Total, Counts: metrics.Counts,
					Note: "计数是启发式初筛结果，用于定位问题会话；不得作为质量分数或通过率对外汇报。"}, nil
			},
		},
		ToolDef{
			Name: "get_conversation_detail",
			Description: "读取单会话最近消息明细（方向、来源、正文、时间），用于人工判断信号是否成立。" +
				"不返回任何凭证字段。只读。",
			Args: []ArgSpec{
				{Name: "account_id", Type: ArgString, Required: true, Description: "账号标识（cookie_id）。"},
				{Name: "chat_id", Type: ArgString, Required: true, Description: "会话标识。"},
				{Name: "limit", Type: ArgInteger, Description: "返回最近多少条，默认 50，上限 200。"},
			},
			Handler: func(ctx context.Context, identity *CallIdentity, args Arguments) (any, error) {
				// accountID、chatID 是必填定位参数。
				accountID, err := args.String("account_id")
				if err != nil {
					return nil, err
				}
				// chatID、err 是会话标识与读取失败原因。
				chatID, err := args.String("chat_id")
				if err != nil {
					return nil, err
				}
				// conversation、detailErr 是会话明细与失败原因。
				conversation, detailErr := quality.Conversation(ctx, identity.UserID, accountID, chatID, args.OptionalInt("limit", 0))
				if detailErr != nil {
					return nil, detailErr
				}
				// messages 是 MCP 视图切片。
				messages := make([]conversationMessageDTO, 0, len(conversation.Messages))
				// message 是当前会话消息。
				for _, message := range conversation.Messages {
					messages = append(messages, conversationMessageDTO{
						Direction: message.Direction, Source: message.Source,
						Content: message.Content, SentAt: message.SentAtMillis,
					})
				}
				return conversationDetailDTO{AccountID: conversation.CookieID, ChatID: conversation.ChatID, Messages: messages}, nil
			},
		},
	)
}

// registerQualityProfileTools 注册货品档案只读工具：列表与单档案详情。
func registerQualityProfileTools(r toolkit.Registrar, profiles *productprofileapp.Service) {
	if profiles == nil {
		return
	}
	r.RegisterTools(
		ToolDef{
			Name: "list_product_profiles",
			Description: "列出货品档案：编码、名称、关联卡券、构成与属性、发货与售后、底价策略。" +
				"货品档案是客服回答的稳定事实源，不随货架商品上下架变化。只读。",
			Handler: func(ctx context.Context, identity *CallIdentity, _ Arguments) (any, error) {
				// rows、err 是档案列表与失败原因。
				rows, err := profiles.List(ctx, identity.UserID)
				if err != nil {
					return nil, err
				}
				// items 是 MCP 视图切片。
				items := make([]productProfileDTO, 0, len(rows))
				// row 是当前档案。
				for _, row := range rows {
					items = append(items, profileDTOFromApp(row))
				}
				return map[string]any{"total": len(items), "profiles": items}, nil
			},
		},
		ToolDef{
			Name:        "get_product_profile",
			Description: "读取单个货品档案的完整事实与底价策略。只读。",
			Args:        []ArgSpec{{Name: "profile_id", Type: ArgInteger, Required: true, Description: "货品档案标识。"}},
			Handler: func(ctx context.Context, identity *CallIdentity, args Arguments) (any, error) {
				// id 是档案主键。
				id, err := args.Int("profile_id")
				if err != nil {
					return nil, err
				}
				// profile、getErr 是档案与失败原因。
				profile, getErr := profiles.Get(ctx, identity.UserID, int64(id))
				if getErr != nil {
					return nil, getErr
				}
				return profileDTOFromApp(profile), nil
			},
		},
	)
}

// registerQualityKnowledgeTools 注册知识库只读工具：列表与关键词检索。
func registerQualityKnowledgeTools(r toolkit.Registrar, knowledge *knowledgeadminapp.Service) {
	if knowledge == nil {
		return
	}
	r.RegisterTools(
		ToolDef{
			Name: "list_knowledge_entries",
			Description: "列出知识库条目：作用域、类型、标题、正文与启停状态。" +
				"条目按作用域优先级参与客服回答，货品 > 账号 > 全局。只读。",
			Args: []ArgSpec{
				{Name: "scope", Type: ArgString, Description: "只看某个作用域：global、account、product。"},
				{Name: "kind", Type: ArgString, Description: "只看某个类型：policy、answer、sop、method。"},
			},
			Handler: func(ctx context.Context, identity *CallIdentity, args Arguments) (any, error) {
				// rows、err 是条目列表与失败原因。
				rows, err := knowledge.List(ctx, identity.UserID)
				if err != nil {
					return nil, err
				}
				// items 是按作用域与类型过滤后的视图。
				items := filterKnowledgeEntries(rows, args.OptionalString("scope", ""), args.OptionalString("kind", ""))
				return map[string]any{"total": len(items), "entries": items}, nil
			},
		},
		ToolDef{
			Name: "search_knowledge",
			Description: "在知识库条目中按关键词检索（标题与正文包含匹配），返回命中的启用条目。" +
				"用于确认某条口径是否已有沉淀，避免重复新增。只读。",
			Args: []ArgSpec{{Name: "query", Type: ArgString, Required: true, Description: "检索关键词，至少一个字符。"}},
			Handler: func(ctx context.Context, identity *CallIdentity, args Arguments) (any, error) {
				// query 是检索关键词。
				query, err := args.String("query")
				if err != nil {
					return nil, err
				}
				// rows、err 是条目列表与失败原因。
				rows, listErr := knowledge.List(ctx, identity.UserID)
				if listErr != nil {
					return nil, listErr
				}
				// items 是命中条目。
				items := searchKnowledgeEntries(rows, strings.TrimSpace(query))
				return map[string]any{"total": len(items), "entries": items}, nil
			},
		},
	)
}

// filterKnowledgeEntries 按作用域与类型过滤并转成 MCP 视图；空条件表示不过滤。
func filterKnowledgeEntries(rows []knowledgeadminapp.Entry, scope, kind string) []knowledgeEntryDTO {
	// items 是过滤结果。
	items := make([]knowledgeEntryDTO, 0, len(rows))
	// row 是当前知识条目。
	for _, row := range rows {
		if scope != "" && row.Scope != scope {
			continue
		}
		if kind != "" && row.Kind != kind {
			continue
		}
		items = append(items, entryDTOFromApp(row))
	}
	return items
}

// searchKnowledgeEntries 在启用的条目里按标题与正文做包含匹配。
func searchKnowledgeEntries(rows []knowledgeadminapp.Entry, query string) []knowledgeEntryDTO {
	// items 是命中结果。
	items := make([]knowledgeEntryDTO, 0, 8)
	if query == "" {
		return items
	}
	// row 是当前知识条目。
	for _, row := range rows {
		if !row.Enabled {
			continue
		}
		if !strings.Contains(row.Title, query) && !strings.Contains(row.Content, query) {
			continue
		}
		items = append(items, entryDTOFromApp(row))
	}
	return items
}

// profileDTOFromApp 把货品档案应用模型转成 MCP 视图。
func profileDTOFromApp(profile productprofileapp.Profile) productProfileDTO {
	return productProfileDTO{
		ID: profile.ID, Code: profile.Code, Name: profile.Name, CardID: profile.CardID,
		SpecsJSON: profile.SpecsJSON, DeliveryJSON: profile.DeliveryJSON, AfterSales: profile.AfterSales,
		MinPriceMode: profile.MinPriceMode, MinPriceValue: profile.MinPriceValue, Enabled: profile.Enabled,
	}
}

// entryDTOFromApp 把知识条目应用模型转成 MCP 视图。
func entryDTOFromApp(entry knowledgeadminapp.Entry) knowledgeEntryDTO {
	return knowledgeEntryDTO{
		ID: entry.ID, Scope: entry.Scope, ScopeID: entry.ScopeID, Kind: entry.Kind,
		Title: entry.Title, Content: entry.Content, Enabled: entry.Enabled, Source: entry.Source,
	}
}
