package adapter

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	accountapp "xianyu-go/internal/application/account"
	"xianyu-go/internal/db"
)

// fakeCredentialPort 是平台凭证读取端口的测试替身。
type fakeCredentialPort struct {
	detail *accountapp.CredentialDetail
	err    error
}

// LoadPlatformDetail 返回预置凭证视图或错误。
func (f *fakeCredentialPort) LoadPlatformDetail(context.Context, string) (*accountapp.CredentialDetail, error) {
	return f.detail, f.err
}

// newCredentialSource 用预置端口构造市场凭证适配器。
func newCredentialSource(t *testing.T, port *fakeCredentialPort) *MarketCredentialSource {
	t.Helper()
	// service、err 是平台凭证服务的构造结果与构造失败原因。
	service, err := accountapp.NewPlatformCredentialService(port)
	if err != nil {
		t.Fatalf("构造凭证服务失败: %v", err)
	}
	return NewMarketCredentialSource(service)
}

// TestMarketCredentialSourceMapsOwnershipErrors 验证不存在与越权都归一为 owned=false。
func TestMarketCredentialSourceMapsOwnershipErrors(t *testing.T) {
	// missing 是账号不存在的场景。
	missing := newCredentialSource(t, &fakeCredentialPort{err: accountapp.ErrCredentialNotFound})
	// value、owned、err 是缺失账号的读取结果。
	value, owned, err := missing.LoadOwnedValue(context.Background(), 7, "acc-1")
	if err != nil || owned || value != "" {
		t.Fatalf("缺失账号应归一为 owned=false: value=%q owned=%v err=%v", value, owned, err)
	}
	// foreign 是账号属于他人的场景。
	foreign := newCredentialSource(t, &fakeCredentialPort{detail: &accountapp.CredentialDetail{ID: "acc-1", UserID: 8, Value: "secret"}})
	// owned、err 是他人名下账号的归属判断结果。
	if _, owned, err := foreign.LoadOwnedValue(context.Background(), 7, "acc-1"); err != nil || owned {
		t.Fatalf("越权账号应归一为 owned=false: owned=%v err=%v", owned, err)
	}
	// empty 是账号归属正确但凭证为空的场景。
	empty := newCredentialSource(t, &fakeCredentialPort{detail: &accountapp.CredentialDetail{ID: "acc-1", UserID: 7}})
	// value、owned、err 是空凭证账号的读取结果。
	if value, owned, err := empty.LoadOwnedValue(context.Background(), 7, "acc-1"); err != nil || !owned || value != "" {
		t.Fatalf("空凭证应保留归属标志: value=%q owned=%v err=%v", value, owned, err)
	}
}

// TestMarketCredentialSourceReturnsOwnedValue 验证归属成立时返回凭证明文与 owned=true。
func TestMarketCredentialSourceReturnsOwnedValue(t *testing.T) {
	// ownedSource 是账号归属正确且凭证非空的场景。
	ownedSource := newCredentialSource(t, &fakeCredentialPort{detail: &accountapp.CredentialDetail{ID: "acc-1", UserID: 7, Value: "secret-cookie"}})
	// value、owned、err 是归属成立时的读取结果。
	value, owned, err := ownedSource.LoadOwnedValue(context.Background(), 7, "acc-1")
	if err != nil || !owned || value != "secret-cookie" {
		t.Fatalf("归属成立应返回凭证: value=%q owned=%v err=%v", value, owned, err)
	}
}

// TestMarketCredentialSourcePropagatesOtherErrors 验证未知错误原样返回。
func TestMarketCredentialSourcePropagatesOtherErrors(t *testing.T) {
	// broken 是底层读取失败场景。
	broken := newCredentialSource(t, &fakeCredentialPort{err: errors.New("数据库不可用")})
	// _, owned、err 是失败结果。
	_, owned, err := broken.LoadOwnedValue(context.Background(), 7, "acc-1")
	if err == nil || owned {
		t.Fatalf("未知错误应原样返回: owned=%v err=%v", owned, err)
	}
}

// TestMarketAccountOwnershipDoesNotReadCredential 验证归属适配器只查归属。
func TestMarketAccountOwnershipDoesNotReadCredential(t *testing.T) {
	// ctx 用于打开测试数据库。
	ctx := context.Background()
	// database、dialect、openErr 是测试数据库实例、方言与打开失败原因。
	database, dialect, openErr := db.Open(ctx, filepath.Join(t.TempDir(), "ownership.db"))
	if openErr != nil {
		t.Fatalf("打开数据库失败: %v", openErr)
	}
	defer database.Close()
	// store 是测试数据库上的仓储聚合，账号与 Cookie 都经它读写。
	store := db.NewStore(database, dialect)
	if // ok、err 是用户创建结果。
	ok, err := store.Users.Create(ctx, "owner", "owner@example.com", "pw"); err != nil || !ok {
		t.Fatalf("创建用户失败: ok=%v err=%v", ok, err)
	}
	if // ok、err 是另一个用户的创建结果。
	ok, err := store.Users.Create(ctx, "other", "other@example.com", "pw"); err != nil || !ok {
		t.Fatalf("创建第二个用户失败: ok=%v err=%v", ok, err)
	}
	// owner 是待测账号归属的所有者用户。
	owner, _ := store.Users.GetByUsername(ctx, "owner")
	// other 是与该账号无关的另一个用户，用于验证越权不命中。
	other, _ := store.Users.GetByUsername(ctx, "other")
	// err 是写入待测账号 Cookie 的失败原因。
	if err := store.Cookies.Save(ctx, "acc-own", "secret-cookie", owner.ID); err != nil {
		t.Fatalf("保存账号失败: %v", err)
	}
	// ownership 是被测的账号归属适配器，只查归属不读凭证明文。
	ownership := NewMarketAccountOwnership(store.Cookies)
	// owns、err 是归属用户查询结果。
	owns, err := ownership.OwnsAccount(ctx, owner.ID, "acc-own")
	if err != nil || !owns {
		t.Fatalf("归属用户应命中: owns=%v err=%v", owns, err)
	}
	// foreign、foreignErr 是他人查询结果。
	foreign, foreignErr := ownership.OwnsAccount(ctx, other.ID, "acc-own")
	if foreignErr != nil || foreign {
		t.Fatalf("他人不应命中: owns=%v err=%v", foreign, foreignErr)
	}
}
