package productprofile

import (
	"context"
	"errors"
	"testing"
)

// fakeRepository 是货品档案用例的内存替身，记录调用并返回可控结果。
type fakeRepository struct {
	// profiles 保存内存中的档案，键为主键。
	profiles map[int64]Profile
	// created 表示是否发生过创建。
	created bool
	// cardOwned 控制卡券归属校验结果。
	cardOwned bool
	// err 是强制返回的错误。
	err error
}

// List 返回全部内存档案。
func (f *fakeRepository) List(context.Context, int64) ([]Profile, error) {
	if f.err != nil {
		return nil, f.err
	}
	// rows 是内存档案副本。
	rows := make([]Profile, 0, len(f.profiles))
	// profile 是当前遍历到的内存档案。
	for _, profile := range f.profiles {
		rows = append(rows, profile)
	}
	return rows, nil
}

// Get 按主键返回内存档案。
func (f *fakeRepository) Get(_ context.Context, _ int64, profileID int64) (Profile, error) {
	if f.err != nil {
		return Profile{}, f.err
	}
	// profile、ok 是命中结果。
	// profile、ok 是命中结果。
	profile, ok := f.profiles[profileID]
	if !ok {
		return Profile{}, ErrNotFound
	}
	return profile, nil
}

// Create 写入内存档案并回填主键。
func (f *fakeRepository) Create(_ context.Context, profile *Profile) error {
	if f.err != nil {
		return f.err
	}
	f.created = true
	profile.ID = 1
	f.profiles[1] = *profile
	return nil
}

// Update 覆盖内存档案。
func (f *fakeRepository) Update(_ context.Context, profile *Profile) error {
	if f.err != nil {
		return f.err
	}
	// ok 表示该主键是否存在。
	if _, ok := f.profiles[profile.ID]; !ok {
		return ErrNotFound
	}
	f.profiles[profile.ID] = *profile
	return nil
}

// Delete 删除内存档案。
func (f *fakeRepository) Delete(_ context.Context, _ int64, profileID int64) error {
	if f.err != nil {
		return f.err
	}
	// ok 表示该主键是否存在。
	if _, ok := f.profiles[profileID]; !ok {
		return ErrNotFound
	}
	delete(f.profiles, profileID)
	return nil
}

// BindItem 记录绑定，内存替身不保存绑定细节。
func (f *fakeRepository) BindItem(context.Context, Binding) error { return f.err }

// UnbindItem 记录解绑，内存替身不保存绑定细节。
func (f *fakeRepository) UnbindItem(context.Context, int64, string, string) error { return f.err }

// CardOwnedByUser 默认返回 true；测试可用 cardOwned 覆盖。
func (f *fakeRepository) CardOwnedByUser(context.Context, int64, int64) (bool, error) {
	if f.err != nil {
		return false, f.err
	}
	return f.cardOwned, nil
}

// TestServiceCreateAndGet 覆盖创建后读取，并断言归属用户被写入。
func TestServiceCreateAndGet(t *testing.T) {
	// repo 是内存替身。
	repo := &fakeRepository{profiles: map[int64]Profile{}}
	// svc 是被测用例服务。
	svc := NewService(repo)
	// id、err 是创建结果。
	id, err := svc.Create(context.Background(), 7, Profile{Name: "货品"})
	if err != nil || id != 1 {
		t.Fatalf("创建结果不符: id=%d err=%v", id, err)
	}
	if !repo.created || repo.profiles[1].UserID != 7 {
		t.Fatalf("归属用户未写入: %+v", repo.profiles[1])
	}
	// got 是读回的档案。
	// got、err 是读回的档案与失败原因。
	got, err := svc.Get(context.Background(), 7, 1)
	if err != nil || got.Name != "货品" {
		t.Fatalf("读取结果不符: %+v err=%v", got, err)
	}
}

// TestServiceRejectsEmptyName 空名称必须拒绝。
func TestServiceRejectsEmptyName(t *testing.T) {
	// svc 是被测用例服务。
	svc := NewService(&fakeRepository{profiles: map[int64]Profile{}})
	// err 是创建返回错误，期望 ErrInvalidInput。
	if _, err := svc.Create(context.Background(), 7, Profile{}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("空名称应拒绝，got=%v", err)
	}
}

// TestServiceNotFoundMapping 仓储 ErrNotFound 必须映射为用例 ErrNotFound。
func TestServiceNotFoundMapping(t *testing.T) {
	// svc 是被测用例服务。
	svc := NewService(&fakeRepository{profiles: map[int64]Profile{}})
	// err 是读取返回错误，期望 ErrNotFound。
	if _, err := svc.Get(context.Background(), 7, 99); !errors.Is(err, ErrNotFound) {
		t.Fatalf("应映射 ErrNotFound，got=%v", err)
	}
	// err 是删除返回错误，期望 ErrNotFound。
	if err := svc.Delete(context.Background(), 7, 99); !errors.Is(err, ErrNotFound) {
		t.Fatalf("删除应映射 ErrNotFound，got=%v", err)
	}
}

// TestServiceBindRequiresExistingProfile 绑定前必须校验档案归属。
func TestServiceBindRequiresExistingProfile(t *testing.T) {
	// svc 是被测用例服务。
	svc := NewService(&fakeRepository{profiles: map[int64]Profile{}})
	// err 是绑定返回错误，期望 ErrNotFound。
	if err := svc.Bind(context.Background(), 7, 99, Binding{CookieID: "c", ItemID: "i"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("不存在的档案应拒绝绑定，got=%v", err)
	}
	// err 是空绑定返回错误，期望 ErrInvalidInput。
	if err := svc.Bind(context.Background(), 7, 1, Binding{}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("空绑定应拒绝，got=%v", err)
	}
}

// TestServiceInvalidInput 非法用户或主键必须拒绝。
func TestServiceInvalidInput(t *testing.T) {
	// svc 是被测用例服务。
	svc := NewService(&fakeRepository{profiles: map[int64]Profile{}})
	// err 是非法用户返回错误，期望 ErrInvalidInput。
	if _, err := svc.List(context.Background(), 0); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("非法用户应拒绝，got=%v", err)
	}
	// err 是非法主键返回错误，期望 ErrInvalidInput。
	if _, err := svc.Get(context.Background(), 7, 0); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("非法主键应拒绝，got=%v", err)
	}
}

// TestServiceRejectsInvalidPricePolicy 无界策略必须拒绝，避免价格守卫被绕过。
func TestServiceRejectsInvalidPricePolicy(t *testing.T) {
	// cases 是非法策略组合。
	cases := []Profile{
		{Name: "x", MinPriceMode: "percent", MinPriceValue: 0},
		{Name: "x", MinPriceMode: "percent", MinPriceValue: 101},
		{Name: "x", MinPriceMode: "amount", MinPriceValue: 0},
		{Name: "x", MinPriceMode: "fixed", MinPriceValue: -1},
		{Name: "x", MinPriceMode: "weird", MinPriceValue: 10},
	}
	// profile 是当前非法策略用例。
	for _, profile := range cases {
		// svc 是被测用例服务。
		svc := NewService(&fakeRepository{profiles: map[int64]Profile{}, cardOwned: true})
		// err 是创建返回错误，期望 ErrInvalidInput。
		if _, err := svc.Create(context.Background(), 7, profile); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("非法策略应拒绝: %+v err=%v", profile, err)
		}
	}
}

// TestServiceRejectsForeignCard 挂到他人卡券必须拒绝。
func TestServiceRejectsForeignCard(t *testing.T) {
	// svc 的仓储明确报告卡券不属于该用户。
	svc := NewService(&fakeRepository{profiles: map[int64]Profile{}, cardOwned: false})
	// err 是创建返回错误，期望 ErrInvalidInput。
	if _, err := svc.Create(context.Background(), 7, Profile{Name: "x", CardID: 9, MinPriceMode: "percent", MinPriceValue: 20}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("他人卡券应拒绝: %v", err)
	}
}
