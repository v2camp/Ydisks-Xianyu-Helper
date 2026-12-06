package toolkit

import (
	"fmt"
	"strings"
)

// ValidateArguments 按工具声明严格校验模型入参。
// 未声明的键、缺失必填、类型不符、枚举越界或数组元素类型不符都返回中文参数错误；
// 严格校验保证待确认动作的审计参数不会夹带模型臆造的敏感键。
func ValidateArguments(def ToolDef, args map[string]any) error {
	// declared 是入参名到声明的索引，用于拒绝未知键。
	declared := make(map[string]ArgSpec, len(def.Args))
	// spec 是当前遍历到的入参声明。
	for _, spec := range def.Args {
		declared[spec.Name] = spec
	}
	// name 是模型提交的入参名。
	for name := range args {
		// ok 表示入参名是否已在工具声明中。
		if _, ok := declared[name]; !ok {
			return InvalidArgument("参数 " + name + " 未在工具声明中")
		}
	}
	// spec 是当前待校验的声明。
	for _, spec := range def.Args {
		// value、ok 是入参值及其存在性。
		value, ok := args[spec.Name]
		if !ok {
			if spec.Required {
				return InvalidArgument("缺少必填参数 " + spec.Name)
			}
			continue
		}
		// err 是单个入参的校验错误。
		if err := validateArgValue(spec, value); err != nil {
			return err
		}
	}
	return nil
}

// validateArgValue 校验单个入参值的 JSON 形态。
func validateArgValue(spec ArgSpec, value any) error {
	switch spec.Type {
	case ArgString:
		// text 是字符串形态的入参值。
		text, ok := value.(string)
		if !ok {
			return InvalidArgument("参数 " + spec.Name + " 必须是字符串")
		}
		if len(spec.Enum) > 0 && !containsString(spec.Enum, text) {
			return InvalidArgument("参数 " + spec.Name + " 必须是 " + strings.Join(spec.Enum, "、") + " 之一")
		}
	case ArgBoolean:
		// ok 是布尔类型断言结果。
		if _, ok := value.(bool); !ok {
			return InvalidArgument("参数 " + spec.Name + " 必须是布尔值")
		}
	case ArgInteger:
		// err 是整数归一错误。
		if _, err := numericArgument(spec.Name, value); err != nil {
			return err
		}
	case ArgNumber:
		if !isNumeric(value) {
			return InvalidArgument("参数 " + spec.Name + " 必须是数字")
		}
	case ArgArray:
		// items 是数组形态的入参值。
		items, ok := value.([]any)
		if !ok {
			return InvalidArgument("参数 " + spec.Name + " 必须是数组")
		}
		// item 是当前数组元素。
		for _, item := range items {
			if !matchesArgType(spec.ItemType, item) {
				return InvalidArgument(fmt.Sprintf("参数 %s 的元素类型必须是 %s", spec.Name, spec.ItemType))
			}
		}
	case ArgObject:
		// ok 是对象类型断言结果。
		if _, ok := value.(map[string]any); !ok {
			return InvalidArgument("参数 " + spec.Name + " 必须是对象")
		}
	default:
		return InvalidArgument("参数 " + spec.Name + " 的类型不受支持")
	}
	return nil
}

// numericArgument 把 JSON 数字归一为整数，拒绝小数与溢出。
func numericArgument(name string, value any) (int, error) {
	// number 是当前数字形态的入参值。
	switch number := value.(type) {
	case float64:
		// truncated 是取整后的整数。
		truncated := int(number)
		if float64(truncated) != number {
			return 0, InvalidArgument("参数 " + name + " 必须是整数")
		}
		return truncated, nil
	case int:
		return number, nil
	case int64:
		return int(number), nil
	default:
		return 0, InvalidArgument("参数 " + name + " 必须是整数")
	}
}

// isNumeric 报告值是否为 JSON 数字。
func isNumeric(value any) bool {
	switch value.(type) {
	case float64, int, int64:
		return true
	default:
		return false
	}
}

// matchesArgType 报告值是否符合声明的 JSON 类型。
func matchesArgType(argType ArgType, value any) bool {
	switch argType {
	case "", ArgString:
		// ok 是字符串类型断言结果。
		_, ok := value.(string)
		return ok
	case ArgBoolean:
		// ok 是布尔类型断言结果。
		_, ok := value.(bool)
		return ok
	case ArgInteger:
		// err 是整数归一错误；无错误即符合整数类型。
		_, err := numericArgument("element", value)
		return err == nil
	case ArgNumber:
		return isNumeric(value)
	case ArgObject:
		// ok 是对象类型断言结果。
		_, ok := value.(map[string]any)
		return ok
	default:
		return false
	}
}

// containsString 报告枚举是否包含目标值。
func containsString(values []string, target string) bool {
	// value 是当前枚举值。
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}
