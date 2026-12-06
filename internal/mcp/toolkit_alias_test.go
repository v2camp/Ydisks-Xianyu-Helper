package mcp

import (
	"errors"
	"testing"

	"xianyu-go/internal/toolkit"
)

// TestToolkitArgumentErrorClassified 验证 toolkit 入参错误被归一为 invalid_argument。
func TestToolkitArgumentErrorClassified(t *testing.T) {
	// class、message 是统一分类结果。
	class, message := Classify(toolkit.InvalidArgument("缺少必填参数 x"))
	if class != ClassInvalidArgument || message != "缺少必填参数 x" {
		t.Fatalf("分类结果错误: class=%q message=%q", class, message)
	}
	// target 是 errors.As 期望命中的共享入参错误类型。
	var target *toolkit.ArgumentError
	if !errors.As(toolkit.InvalidArgument("x"), &target) {
		t.Fatalf("ArgumentError 应可被 errors.As 命中")
	}
}
