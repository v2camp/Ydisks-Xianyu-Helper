// tools_proposals.go 注册运营 Agent 的维护提议工具：把人工答语沉淀为知识条目，
// 或回写货品档案的售后与发货口径。
//
// 安全边界：两个工具都是写入动作，走框架 confirm 门禁并登记 RiskWrite；
// 写入前统一过滤个案承诺（人名、订单号、个案让利），过滤说明随结果返回供人工复核。
// 知识条目一律以停用状态落库，必须由人工启用后才参与回答。
package mcp

import (
	"context"

	proposalapp "xianyu-go/internal/application/proposal"
	"xianyu-go/internal/toolkit"
)

// proposalResultDTO 是提议结果的运营视图。
type proposalResultDTO struct {
	// ID 是落库或更新的目标主键。
	ID int64 `json:"id"`
	// Sanitized 是过滤后实际写入的正文。
	Sanitized string `json:"sanitized_content"`
	// Removed 是被移除片段的说明；为空表示没有过滤任何内容。
	Removed []string `json:"removed"`
	// Pending 表示该提议仍需人工启用后才生效。
	Pending bool `json:"pending"`
	// Hint 是后续动作提示。
	Hint string `json:"hint"`
}

// RegisterProposalTools 保留 MCP 端点方法形态，转发到共享注册器实现。
func (e *Endpoint) RegisterProposalTools(proposals *proposalapp.Service) {
	RegisterProposalTools(e, proposals)
}

// RegisterProposalTools 把维护提议工具登记到任意注册器；服务缺失时跳过。
func RegisterProposalTools(r toolkit.Registrar, proposals *proposalapp.Service) {
	if proposals == nil {
		return
	}
	r.RegisterTools(
		ToolDef{
			Name: "propose_knowledge_entry",
			Description: "把人工答语或运营口径整理成知识条目草稿。写入前自动剔除人名、订单号与个案让利表述，" +
				"被剔除内容随结果返回供复核。草稿以停用状态落库，必须人工启用后才参与回答。" +
				"写入动作，需要 confirm=true。",
			Destructive: true,
			Args: []ArgSpec{
				{Name: "content", Type: ArgString, Required: true, Description: "条目正文；只写通用政策与结论式口径。"},
				{Name: "scope", Type: ArgString, Description: "作用域：global、account、product；默认 global。",
					Enum: []string{"global", "account", "product"}},
				{Name: "scope_id", Type: ArgString, Description: "作用域标识；account 填账号，product 填货品档案标识。"},
				{Name: "kind", Type: ArgString, Description: "条目类型：policy、answer、sop、method；默认 policy。",
					Enum: []string{"policy", "answer", "sop", "method"}},
				{Name: "title", Type: ArgString, Description: "条目标题，便于检索与人工复核。"},
			},
			Handler: func(ctx context.Context, identity *CallIdentity, args Arguments) (any, error) {
				// content 是待沉淀正文。
				content, err := args.String("content")
				if err != nil {
					return nil, err
				}
				// result、writeErr 是提议结果与写入失败原因。
				result, writeErr := proposals.ProposeKnowledge(ctx, identity.UserID, proposalapp.KnowledgeInput{
					Scope: args.OptionalString("scope", "global"), ScopeID: args.OptionalString("scope_id", ""),
					Kind: args.OptionalString("kind", "policy"), Title: args.OptionalString("title", ""),
					Content: content,
				})
				if writeErr != nil {
					return nil, writeErr
				}
				return proposalResultDTO{ID: result.ID, Sanitized: result.Sanitized, Removed: result.Removed,
					Pending: result.Pending,
					Hint:    "草稿已停用落库；请在知识库页面复核被剔除片段后手动启用。"}, nil
			},
		},
		ToolDef{
			Name: "propose_product_profile_update",
			Description: "回写货品档案的售后口径或发货口径。写入前自动剔除个案承诺，被剔除内容随结果返回。" +
				"只更新显式传入的字段，未传字段保持原值。写入动作，需要 confirm=true。",
			Destructive: true,
			Args: []ArgSpec{
				{Name: "profile_id", Type: ArgInteger, Required: true, Description: "目标货品档案标识。"},
				{Name: "after_sales", Type: ArgString, Description: "新的售后口径；只写通用规则。"},
				{Name: "delivery_json", Type: ArgString, Description: "新的发货口径，JSON 文本。"},
			},
			Handler: func(ctx context.Context, identity *CallIdentity, args Arguments) (any, error) {
				// profileID 是目标档案主键。
				profileID, err := args.Int("profile_id")
				if err != nil {
					return nil, err
				}
				// result、writeErr 是提议结果与写入失败原因。
				result, writeErr := proposals.ProposeProductProfile(ctx, identity.UserID, proposalapp.ProfileInput{
					ProfileID:    int64(profileID),
					AfterSales:   args.OptionalString("after_sales", ""),
					DeliveryJSON: args.OptionalString("delivery_json", ""),
				})
				if writeErr != nil {
					return nil, writeErr
				}
				return proposalResultDTO{ID: result.ID, Sanitized: result.Sanitized, Removed: result.Removed,
					Pending: result.Pending,
					Hint:    "货品档案已更新；建议用 get_product_profile 核对最终口径。"}, nil
			},
		},
	)
}
