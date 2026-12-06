package toolkit

import (
	"errors"
	"testing"
)

// TestArgumentsReadHelpers 验证类型化读取的正常与错误分支。
func TestArgumentsReadHelpers(t *testing.T) {
	// args 是覆盖全部读取方法的入参视图。
	args := Arguments{
		"text": "值", "flag": true, "count": float64(3), "page": float64(2), "page_size": float64(10),
		"items": []any{"a", "b"},
	}
	// value、err 是字符串读取结果及其错误。
	if value, err := args.String("text"); err != nil || value != "值" {
		t.Fatalf("String 失败: %q %v", value, err)
	}
	// value、err 是布尔读取结果及其错误。
	if value, err := args.Bool("flag"); err != nil || !value {
		t.Fatalf("Bool 失败: %v %v", value, err)
	}
	// value、err 是整数读取结果及其错误。
	if value, err := args.Int("count"); err != nil || value != 3 {
		t.Fatalf("Int 失败: %d %v", value, err)
	}
	// limit 是单页条数；offset 是分页偏移量。
	limit, offset := args.Page()
	if limit != 10 || offset != 10 {
		t.Fatalf("Page 计算错误: limit=%d offset=%d", limit, offset)
	}
	// values、err 是字符串数组读取结果及其错误。
	if values, err := args.StringArray("items"); err != nil || len(values) != 2 {
		t.Fatalf("StringArray 失败: %v %v", values, err)
	}
	// err 是读取缺失必填参数时的错误。
	if _, err := args.String("missing"); err == nil {
		t.Fatalf("缺失参数应返回错误")
	}
	// argErr 用于断言错误类型是 ArgumentError。
	var argErr *ArgumentError
	// err 是类型不匹配时返回的参数错误。
	if _, err := args.Int("text"); !errors.As(err, &argErr) {
		t.Fatalf("类型错误应返回 ArgumentError，实际=%T", err)
	}
}
