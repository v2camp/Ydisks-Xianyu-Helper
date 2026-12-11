// Package proposal 承接运营 Agent 的维护提议：先过滤个案承诺，再写入待人工启用的草稿。
//
// 设计原则：Agent 不直接改动线上生效口径。知识条目一律以 agent_proposed + 停用状态落库，
// 由人工复核后启用；货品档案的售后与发货口径允许回写，但必须经 MCP 的 confirm 门禁。
package proposal

import (
	"context"
	"errors"
	"strings"

	knowledgeadminapp "xianyu-go/internal/application/knowledgeadmin"
	productprofileapp "xianyu-go/internal/application/productprofile"
	"xianyu-go/internal/quality"
)

// ErrInvalidInput 表示提议入参不满足最小约束。
var ErrInvalidInput = errors.New("提议参数非法")

// ErrNotFound 表示目标档案不存在或不属于当前用户。
var ErrNotFound = errors.New("目标不存在")

// KnowledgeInput 是一条知识条目提议的入参。
type KnowledgeInput struct {
	// Scope 是作用域：global/account/product。
	Scope string
	// ScopeID 是作用域标识。
	ScopeID string
	// Kind 是条目类型：policy/answer/sop/method。
	Kind string
	// Title 是条目标题。
	Title string
	// Content 是条目正文；落库前会被过滤个案承诺。
	Content string
}

// ProfileInput 是货品档案口径提议的入参；空字段表示不修改该字段。
type ProfileInput struct {
	// ProfileID 是目标档案主键。
	ProfileID int64
	// AfterSales 是新的售后口径。
	AfterSales string
	// DeliveryJSON 是新的发货口径 JSON。
	DeliveryJSON string
}

// Result 是提议结果：落库标识、过滤后的正文与被移除片段说明。
type Result struct {
	// ID 是落库或更新的目标主键。
	ID int64 `json:"id"`
	// Sanitized 是过滤后实际写入的正文。
	Sanitized string `json:"sanitized_content"`
	// Removed 是被移除片段的说明。
	Removed []string `json:"removed"`
	// Pending 表示该提议仍需人工启用后才生效。
	Pending bool `json:"pending"`
}

// Service 是维护提议的应用服务。
type Service struct {
	// knowledge 是知识条目用例。
	knowledge *knowledgeadminapp.Service
	// profiles 是货品档案用例。
	profiles *productprofileapp.Service
}

// NewService 构造提议服务；任一依赖缺失时对应提议返回 ErrInvalidInput。
func NewService(knowledge *knowledgeadminapp.Service, profiles *productprofileapp.Service) *Service {
	return &Service{knowledge: knowledge, profiles: profiles}
}

// ProposeKnowledge 过滤个案承诺后写入一条停用的 agent_proposed 知识条目。
func (s *Service) ProposeKnowledge(ctx context.Context, userID int64, input KnowledgeInput) (Result, error) {
	if s.knowledge == nil || userID <= 0 || strings.TrimSpace(input.Content) == "" {
		return Result{}, ErrInvalidInput
	}
	// cleaned、removed 是过滤后的正文与被移除片段。
	cleaned, removed := quality.SanitizeProposal(input.Content)
	if strings.TrimSpace(cleaned) == "" {
		return Result{}, ErrInvalidInput
	}
	// id、err 是新条目主键与写入失败原因。
	id, err := s.knowledge.Create(ctx, userID, knowledgeadminapp.Entry{
		Scope: input.Scope, ScopeID: input.ScopeID, Kind: input.Kind,
		Title: input.Title, Content: cleaned, Enabled: false, Source: "agent_proposed",
	})
	if err != nil {
		return Result{}, err
	}
	return Result{ID: id, Sanitized: cleaned, Removed: removed, Pending: true}, nil
}

// ProposeProductProfile 过滤个案承诺后回写档案的售后与发货口径。
// 只更新显式提供的字段，未提供的保持原值；返回过滤后的说明供人工复核。
func (s *Service) ProposeProductProfile(ctx context.Context, userID int64, input ProfileInput) (Result, error) {
	if s.profiles == nil || userID <= 0 || input.ProfileID <= 0 {
		return Result{}, ErrInvalidInput
	}
	if input.AfterSales == "" && input.DeliveryJSON == "" {
		return Result{}, ErrInvalidInput
	}
	// profile、err 是当前档案与读取失败原因。
	profile, err := s.profiles.Get(ctx, userID, input.ProfileID)
	if err != nil {
		if errors.Is(err, productprofileapp.ErrNotFound) {
			return Result{}, ErrNotFound
		}
		return Result{}, err
	}
	// removed 是被移除片段说明。
	removed := make([]string, 0, 4)
	// sanitized 是最终写入的售后口径。
	sanitized := profile.AfterSales
	if input.AfterSales != "" {
		// cleaned、fragments 是过滤后的售后口径与被移除片段。
		cleaned, fragments := quality.SanitizeProposal(input.AfterSales)
		removed = append(removed, fragments...)
		sanitized = cleaned
		profile.AfterSales = cleaned
	}
	if input.DeliveryJSON != "" {
		// cleaned、fragments 是过滤后的发货口径与被移除片段。
		cleaned, fragments := quality.SanitizeProposal(input.DeliveryJSON)
		removed = append(removed, fragments...)
		profile.DeliveryJSON = cleaned
	}
	// err 是回写失败原因；未找到需映射为本包哨兵。
	if err := s.profiles.Update(ctx, userID, input.ProfileID, profile); err != nil {
		if errors.Is(err, productprofileapp.ErrNotFound) {
			return Result{}, ErrNotFound
		}
		return Result{}, err
	}
	return Result{ID: input.ProfileID, Sanitized: sanitized, Removed: removed, Pending: false}, nil
}
