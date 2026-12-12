package adapter

import (
	"testing"

	"xianyu-go/internal/db"
)

// TestNewMarketStoresWiresNarrowRepositories 验证市场仓储集合由同一个 Store 派生。
func TestNewMarketStoresWiresNarrowRepositories(t *testing.T) {
	// stores 是由空 Store 派生的市场仓储集合，此时应为 nil。
	if stores := NewMarketStores(nil); stores != nil {
		t.Fatalf("空 Store 应返回 nil，实际 %+v", stores)
	}
	// store 是仅提供方言、尚未连接数据库的存储聚合。
	store := db.NewStore(nil, db.DialectSQLite)
	// stores 是由同一 Store 派生的市场窄仓储集合。
	stores := NewMarketStores(store)
	if stores == nil || stores.Settings == nil || stores.Listings == nil || stores.Candidates == nil || stores.Runs == nil {
		t.Fatalf("市场仓储未完整装配: %+v", stores)
	}
	if stores.Cookies == nil {
		t.Fatal("账号仓储未装配")
	}
}
