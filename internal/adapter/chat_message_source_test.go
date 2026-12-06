package adapter

import "testing"

// TestEngineReplySourceToPersisted 覆盖引擎五级来源与未知取值的映射。
func TestEngineReplySourceToPersisted(t *testing.T) {
	// cases 是引擎取值到持久化取值的全部映射关系。
	cases := []struct {
		engine    string
		persisted string
	}{
		{"API", "api"},
		{"关键词", "keyword"},
		{"PLUGIN", "plugin"},
		{"AI", "ai"},
		{"默认", "default"},
		{"", "unknown"},
		{"ai", "unknown"},
	}
	// c 是当前待校验的映射关系。
	for _, c := range cases {
		// got 是本条映射的实际结果。
		if got := engineReplySourceToPersisted(c.engine); got != c.persisted {
			t.Fatalf("映射 %q 得到 %q，期望 %q", c.engine, got, c.persisted)
		}
	}
}
