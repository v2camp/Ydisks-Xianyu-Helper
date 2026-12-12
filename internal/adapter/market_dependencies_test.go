package adapter

import (
	"testing"

	"xianyu-go/internal/db"
)

// TestNewMarketStoresWiresNarrowRepositories 验证市场仓储集合由同一个 Store 派生。
func TestNewMarketStoresWiresNarrowRepositories(t *testing.T) {
	if stores := NewMarketStores(nil); stores != nil {
		t.Fatalf("空 Store 应返回 nil，实际 %+v", stores)
	}
	store := db.NewStore(nil, db.DialectSQLite)
	stores := NewMarketStores(store)
	if stores == nil || stores.Settings == nil || stores.Listings == nil || stores.Candidates == nil || stores.Runs == nil {
		t.Fatalf("市场仓储未完整装配: %+v", stores)
	}
	if stores.Cookies == nil {
		t.Fatal("账号仓储未装配")
	}
}
