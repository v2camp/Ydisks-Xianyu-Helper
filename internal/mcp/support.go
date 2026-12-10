// support.go 提供 MCP 传输包内部共用的小型辅助函数：守卫配置、限流键与入参形态归一。

package mcp

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"
)

// errGuardConfigMissing 生成守卫构造期的缺依赖错误；name 标识缺失的依赖名称，不含任何敏感配置。
func errGuardConfigMissing(name string) error {
	return fmt.Errorf("MCP 守卫缺少必需依赖: %s", name)
}

// sourceKey 返回用于限流的来源键：TCP 对端 IP 字符串；无法解析时使用固定未知键，避免空键绕过计数。
func sourceKey(r *http.Request) string {
	// ip 是请求的 TCP 来源 IP。
	ip := remoteIP(r)
	if ip == nil {
		return "unknown"
	}
	return ip.String()
}

// retryAfterSeconds 把封禁剩余时长向上取整为秒，供 Retry-After 头使用。
func retryAfterSeconds(d time.Duration) string {
	// seconds 是向上取整后的等待秒数，保证至少 1 秒。
	seconds := int((d + time.Second - 1) / time.Second)
	if seconds < 1 {
		seconds = 1
	}
	return strconv.Itoa(seconds)
}

// normalizeObjectArrayArg 把数组入参中的对象 JSON 字符串元素归一为对象，其余元素原样保留。
// 兼容模型沿用旧字符串形态提交对象数组；返回替换后的入参副本，绝不修改原始映射，
// 保证审计记录仍是模型提交原样。非数组或缺省时原样返回，由后续解码层给出既有类型错误。
func normalizeObjectArrayArg(args Arguments, key, invalidMessage string) (Arguments, error) {
	// raw、ok 是目标入参原文及其存在性；空值交回解码层处理。
	raw, ok := args[key]
	if !ok || raw == nil {
		return args, nil
	}
	// array、isArray 是数组形态的目标入参及其类型判断。
	array, isArray := raw.([]any)
	if !isArray {
		return args, nil
	}
	// normalized 是归一化后的元素列表。
	normalized := make([]any, 0, len(array))
	// element 是当前数组元素。
	for _, element := range array {
		// text、isText 是字符串形态元素及其类型判断；已是对象的元素直接保留。
		if text, isText := element.(string); isText {
			// object 是字符串解码出的对象。
			var object map[string]any
			// decodeErr 是解码错误；解码失败或解出 null 都按非法元素拒绝并返回中文原因。
			if decodeErr := json.Unmarshal([]byte(text), &object); decodeErr != nil || object == nil {
				return nil, InvalidArgument(invalidMessage)
			}
			normalized = append(normalized, object)
			continue
		}
		normalized = append(normalized, element)
	}
	// copied 是替换目标入参后的入参副本，避免改写调用方的原始参数。
	copied := make(Arguments, len(args))
	// name、value 是原始入参中的当前键值。
	for name, value := range args {
		copied[name] = value
	}
	copied[key] = normalized
	return copied, nil
}
