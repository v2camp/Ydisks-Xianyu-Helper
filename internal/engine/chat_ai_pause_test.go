package engine

import (
	"testing"
	"time"
)

// TestChatAIPaused 覆盖未暂停、过期、未来与一直暂停四种取值。
func TestChatAIPaused(t *testing.T) {
	// now 是判定基准时间。
	now := time.Unix(1_000_000, 0).UTC()
	// cases 是三值语义到判定结果的全部映射。
	cases := []struct {
		until int64
		want  bool
	}{
		{0, false},
		{now.Unix() - 1, false},
		{now.Unix() + 60, true},
		{-1, true},
	}
	// c 是当前待校验的暂停取值。
	for _, c := range cases {
		// c 是当前待校验的暂停取值。
		if got := chatAIPaused(c.until, now); got != c.want {
			t.Fatalf("until=%d 判定 %v，期望 %v", c.until, got, c.want)
		}
	}
}
