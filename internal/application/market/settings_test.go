package market

import (
	"context"
	"errors"
	"testing"
)

// fakeOwnership 是只判归属的端口替身。
type fakeOwnership struct {
	owns  bool
	calls int
}

// OwnsAccount 返回预置归属结果并统计调用次数。
func (f *fakeOwnership) OwnsAccount(context.Context, int64, string) (bool, error) {
	f.calls++
	return f.owns, nil
}

// TestSettingsGetReturnsDefaultsWhenMissing 验证无设置行时返回完整默认值。
func TestSettingsGetReturnsDefaultsWhenMissing(t *testing.T) {
	// service 使用无设置行的替身。
	service, err := NewSettingsService(&fakeSettings{found: false}, &fakeOwnership{})
	if err != nil {
		t.Fatalf("构建设置服务失败: %v", err)
	}
	// got、err 是默认设置。
	got, err := service.Get(context.Background(), 7)
	if err != nil {
		t.Fatalf("读取默认设置失败: %v", err)
	}
	if got.UserID != 7 || got.FeeRateBP != 160 || got.RefundRateBP != 500 || got.BargainRateBP != 800 {
		t.Fatalf("费率默认值不符: %+v", got)
	}
	if got.TargetDiscountBP != 9500 || got.DailyRequestBudget != 200 || got.DigestTime != "09:00" {
		t.Fatalf("折扣、预算或摘要时间默认值不符: %+v", got)
	}
	if !got.Enabled {
		t.Fatal("默认应启用市场采集")
	}
}

// TestSettingsUpdateValidatesRanges 验证越界参数被拒绝。
func TestSettingsUpdateValidatesRanges(t *testing.T) {
	// service、err 是被测设置服务与构造失败原因。
	service, err := NewSettingsService(&fakeSettings{found: true}, &fakeOwnership{owns: true})
	if err != nil {
		t.Fatalf("构建设置服务失败: %v", err)
	}
	// cases 是三个越界输入。
	cases := []Settings{
		{FeeRateBP: 5000},
		{TargetDiscountBP: 4000},
		{DailyRequestBudget: 0},
	}
	// i、input 是当前越界输入的下标与内容。
	for i, input := range cases {
		if // updateErr 是当前越界输入的更新错误。
		updateErr := func() error {
			// updateErr 是本次越界更新的错误，用于闭包外断言。
			_, updateErr := service.Update(context.Background(), 1, input)
			return updateErr
		}(); updateErr == nil {
			t.Fatalf("第 %d 个越界输入应被拒绝: %+v", i, input)
		}
	}
}

// TestSettingsUpdateRejectsUnownedSourceAccount 验证非归属采集账号被拒绝且不写入设置。
func TestSettingsUpdateRejectsUnownedSourceAccount(t *testing.T) {
	// settings 是已存在设置行的设置仓储替身。
	settings := &fakeSettings{found: true}
	// ownership 是判定账号不归属当前用户的归属端口替身。
	ownership := &fakeOwnership{owns: false}
	// service、err 是被测设置服务与构造失败原因。
	service, err := NewSettingsService(settings, ownership)
	if err != nil {
		t.Fatalf("构建设置服务失败: %v", err)
	}
	// _, updateErr 是更新结果与错误。
	_, updateErr := service.Update(context.Background(), 1, Settings{SourceCookieID: "acc-other", DigestTime: "09:00"})
	if !errors.Is(updateErr, ErrSourceAccountNotOwned) {
		t.Fatalf("非归属账号应返回 ErrSourceAccountNotOwned，实际 %v", updateErr)
	}
	if ownership.calls == 0 {
		t.Fatal("应调用归属校验")
	}
	if settings.value.SourceCookieID != "" {
		t.Fatalf("拒绝后不应写入设置: %+v", settings.value)
	}
}

// TestSettingsUpdateKeepsExistingWhenFieldsEmpty 验证留空字段保留旧值。
func TestSettingsUpdateKeepsExistingWhenFieldsEmpty(t *testing.T) {
	// settings 是带有旧账号与旧费率的设置仓储替身。
	settings := &fakeSettings{
		found: true,
		value: Settings{UserID: 1, SourceCookieID: "acc1", SourceSellerID: "seller-1", FeeRateBP: 160},
	}
	// ownership 是判定账号归属当前用户的归属端口替身。
	ownership := &fakeOwnership{owns: true}
	// service、err 是被测设置服务与构造失败原因。
	service, err := NewSettingsService(settings, ownership)
	if err != nil {
		t.Fatalf("构建设置服务失败: %v", err)
	}
	// updated、err 是更新结果。
	updated, err := service.Update(context.Background(), 1, Settings{FeeRateBP: 200, DailyRequestBudget: 100})
	if err != nil {
		t.Fatalf("更新设置失败: %v", err)
	}
	if updated.SourceCookieID != "acc1" || updated.SourceSellerID != "seller-1" {
		t.Fatalf("留空账号应保留旧值: %+v", updated)
	}
	if updated.FeeRateBP != 200 || updated.DailyRequestBudget != 100 {
		t.Fatalf("显式字段应更新: %+v", updated)
	}
	if ownership.calls != 0 {
		t.Fatalf("留空账号不应触发归属校验，实际 %d 次", ownership.calls)
	}
}
