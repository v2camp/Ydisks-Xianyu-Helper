package knowledgeadmin

import (
	"context"
	"errors"
	"testing"
)

// fakeRepository 是知识条目用例的内存替身。
type fakeRepository struct {
	// entries 保存内存条目。
	entries map[int64]Entry
	// err 是强制返回的错误。
	err error
}

// List 返回全部内存条目。
func (f *fakeRepository) List(context.Context, int64) ([]Entry, error) {
	if f.err != nil {
		return nil, f.err
	}
	// rows 是条目副本。
	rows := make([]Entry, 0, len(f.entries))
	// entry 是当前遍历到的内存条目。
	for _, entry := range f.entries {
		rows = append(rows, entry)
	}
	return rows, nil
}

// Create 写入内存条目并回填主键。
func (f *fakeRepository) Create(_ context.Context, entry *Entry) error {
	if f.err != nil {
		return f.err
	}
	entry.ID = 1
	f.entries[1] = *entry
	return nil
}

// Update 覆盖内存条目。
func (f *fakeRepository) Update(_ context.Context, entry *Entry) error {
	if f.err != nil {
		return f.err
	}
	// ok 表示该主键是否存在。
	if _, ok := f.entries[entry.ID]; !ok {
		return ErrNotFound
	}
	f.entries[entry.ID] = *entry
	return nil
}

// Delete 删除内存条目。
func (f *fakeRepository) Delete(_ context.Context, _ int64, entryID int64) error {
	if f.err != nil {
		return f.err
	}
	// ok 表示该主键是否存在。
	if _, ok := f.entries[entryID]; !ok {
		return ErrNotFound
	}
	delete(f.entries, entryID)
	return nil
}

// TestServiceCreateRequiresContent 空正文必须拒绝，创建成功回填主键与默认来源。
func TestServiceCreateRequiresContent(t *testing.T) {
	// svc 是被测用例服务。
	svc := NewService(&fakeRepository{entries: map[int64]Entry{}})
	// err 是空正文返回错误，期望 ErrInvalidInput。
	if _, err := svc.Create(context.Background(), 7, Entry{}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("空正文应拒绝: %v", err)
	}
	// id、err 是创建结果。
	// id、err 是创建结果与失败原因。
	id, err := svc.Create(context.Background(), 7, Entry{Content: "48 小时"})
	if err != nil || id != 1 {
		t.Fatalf("创建结果不符: id=%d err=%v", id, err)
	}
}

// TestServiceNotFoundMapping 更新与删除不存在条目必须映射 ErrNotFound。
func TestServiceNotFoundMapping(t *testing.T) {
	// svc 是被测用例服务。
	svc := NewService(&fakeRepository{entries: map[int64]Entry{}})
	// err 是更新返回错误，期望 ErrNotFound。
	if err := svc.Update(context.Background(), 7, 9, Entry{Content: "x"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("更新应 ErrNotFound: %v", err)
	}
	// err 是删除返回错误，期望 ErrNotFound。
	if err := svc.Delete(context.Background(), 7, 9); !errors.Is(err, ErrNotFound) {
		t.Fatalf("删除应 ErrNotFound: %v", err)
	}
}

// TestServiceInvalidInput 非法用户或主键必须拒绝。
func TestServiceInvalidInput(t *testing.T) {
	// svc 是被测用例服务。
	svc := NewService(&fakeRepository{entries: map[int64]Entry{}})
	// err 是非法用户返回错误，期望 ErrInvalidInput。
	if _, err := svc.List(context.Background(), 0); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("非法用户应拒绝: %v", err)
	}
	// err 是非法主键返回错误，期望 ErrInvalidInput。
	if err := svc.Delete(context.Background(), 7, 0); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("非法主键应拒绝: %v", err)
	}
}
