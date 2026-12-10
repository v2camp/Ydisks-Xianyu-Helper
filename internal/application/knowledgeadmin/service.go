// Package knowledgeadmin 定义知识库条目管理用例，不依赖 HTTP 或数据库 DTO。
package knowledgeadmin

import (
	"context"
	"errors"
	"strings"
)

// ErrInvalidInput 表示调用方没有提供有效的用户、条目或仓储依赖。
var ErrInvalidInput = errors.New("知识条目参数无效")

// ErrNotFound 表示条目不存在或不属于当前用户。
var ErrNotFound = errors.New("知识条目不存在")

// Entry 是脱离数据库与 HTTP 的知识条目应用模型。
type Entry struct {
	// ID 是条目主键。
	ID int64
	// UserID 是条目归属用户；仅用于持久化。
	UserID int64
	// Scope 是作用域：global / account / product。
	Scope string
	// ScopeID 是作用域标识。
	ScopeID string
	// Kind 是条目类型。
	Kind string
	// Title 是条目标题。
	Title string
	// Content 是条目正文。
	Content string
	// Enabled 表示条目是否参与检索。
	Enabled bool
	// Source 是来源：human / agent_proposed。
	Source string
}

// Repository 是知识条目用例需要的最小持久化能力，由适配器实现。
type Repository interface {
	// List 列出某用户全部条目。
	List(ctx context.Context, userID int64) ([]Entry, error)
	// Create 写入条目并回填主键。
	Create(ctx context.Context, entry *Entry) error
	// Update 覆盖写入条目可变字段。
	Update(ctx context.Context, entry *Entry) error
	// Delete 按主键与归属删除条目。
	Delete(ctx context.Context, userID, entryID int64) error
}

// Service 编排知识条目用例。
type Service struct {
	// repository 提供条目持久化能力。
	repository Repository
}

// NewService 构造知识条目应用服务。
func NewService(repository Repository) *Service {
	return &Service{repository: repository}
}

// List 列出当前用户的全部条目。
func (s *Service) List(ctx context.Context, userID int64) ([]Entry, error) {
	if s == nil || s.repository == nil || userID <= 0 {
		return nil, ErrInvalidInput
	}
	return s.repository.List(ctx, userID)
}

// Create 新建条目并返回主键。
func (s *Service) Create(ctx context.Context, userID int64, entry Entry) (int64, error) {
	if s == nil || s.repository == nil || userID <= 0 {
		return 0, ErrInvalidInput
	}
	if strings.TrimSpace(entry.Content) == "" {
		return 0, ErrInvalidInput
	}
	// row 是待写入条目。
	row := entry
	row.UserID = userID
	if row.Source == "" {
		row.Source = "human"
	}
	// err 是创建失败原因。
	if err := s.repository.Create(ctx, &row); err != nil {
		return 0, err
	}
	return row.ID, nil
}

// Update 覆盖写入条目。
func (s *Service) Update(ctx context.Context, userID, entryID int64, entry Entry) error {
	if s == nil || s.repository == nil || userID <= 0 || entryID <= 0 {
		return ErrInvalidInput
	}
	if strings.TrimSpace(entry.Content) == "" {
		return ErrInvalidInput
	}
	// row 是待写入条目。
	row := entry
	row.UserID = userID
	row.ID = entryID
	// err 是更新失败原因。
	if err := s.repository.Update(ctx, &row); err != nil {
		if errors.Is(err, ErrNotFound) {
			return ErrNotFound
		}
		return err
	}
	return nil
}

// Delete 删除条目。
func (s *Service) Delete(ctx context.Context, userID, entryID int64) error {
	if s == nil || s.repository == nil || userID <= 0 || entryID <= 0 {
		return ErrInvalidInput
	}
	// err 是删除失败原因。
	if err := s.repository.Delete(ctx, userID, entryID); err != nil {
		if errors.Is(err, ErrNotFound) {
			return ErrNotFound
		}
		return err
	}
	return nil
}
