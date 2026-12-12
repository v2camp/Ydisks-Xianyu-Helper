package db

import (
	"context"
	"testing"
)

// TestCookiesOwnsIsUserScoped 验证归属查询只按账号与用户判断，不读取凭证值。
func TestCookiesOwnsIsUserScoped(t *testing.T) {
	// target 是当前遍历到的数据库方言测试目标。
	for _, target := range allTestTargets(t) {
		t.Run(target.name, func(t *testing.T) {
			defer target.cleanup()
			// ctx 只用于当前测试的归属查询。
			ctx := context.Background()
			// ownerID 是账号归属用户；otherID 是另一个用户。
			ownerID, cookieID := seedAccount(t, target.store)
			// otherID 是与该账号无关的另一个用户主键。
			otherID := seedMarketUser(t, target.store, "owns-other")
			// owns、err 是归属用户视角的查询结果。
			owns, err := target.store.Cookies.Owns(ctx, cookieID, ownerID)
			if err != nil || !owns {
				t.Fatalf("归属用户应命中: owns=%v err=%v", owns, err)
			}
			// foreign、foreignErr 是他人视角的查询结果。
			foreign, foreignErr := target.store.Cookies.Owns(ctx, cookieID, otherID)
			if foreignErr != nil {
				t.Fatalf("跨用户查询不应报错: %v", foreignErr)
			}
			if foreign {
				t.Fatal("跨用户不应命中")
			}
			// missing、missingErr 是不存在账号的查询结果。
			missing, missingErr := target.store.Cookies.Owns(ctx, "missing-account", ownerID)
			if missingErr != nil || missing {
				t.Fatalf("不存在账号不应命中: owns=%v err=%v", missing, missingErr)
			}
		})
	}
}
