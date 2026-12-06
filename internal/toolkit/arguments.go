package toolkit

const (
	// defaultPageSize 是列表工具未指定 page_size 时的默认条数。
	defaultPageSize = 20
	// maxPageSize 是列表工具单页最大条数。
	maxPageSize = 200
)

// ArgumentError 是工具入参错误，携带可直接展示的中文摘要。
type ArgumentError struct {
	// Message 是中文可操作提示，不含内部细节。
	Message string
}

// Error 实现 error 接口。
func (e *ArgumentError) Error() string {
	return e.Message
}

// InvalidArgument 构造一个工具入参错误。
func InvalidArgument(message string) *ArgumentError {
	return &ArgumentError{Message: message}
}

// Arguments 包装工具入参并提供带中文错误的类型化读取方法。
type Arguments map[string]any

// String 读取必填字符串入参；缺失或类型错误时返回中文参数错误。
func (a Arguments) String(name string) (string, error) {
	// value、ok 是原始入参值及其存在性。
	value, ok := a[name]
	if !ok {
		return "", InvalidArgument("缺少必填参数 " + name)
	}
	// text 是字符串形态的值。
	text, ok := value.(string)
	if !ok {
		return "", InvalidArgument("参数 " + name + " 必须是字符串")
	}
	if text == "" {
		return "", InvalidArgument("参数 " + name + " 不能为空")
	}
	return text, nil
}

// OptionalString 读取可选字符串入参；缺失时返回默认值。
func (a Arguments) OptionalString(name, fallback string) string {
	// value、ok 是原始入参值及其存在性。
	value, ok := a[name]
	if !ok {
		return fallback
	}
	// text 是字符串形态的值；类型不符时回落默认值。
	text, ok := value.(string)
	if !ok {
		return fallback
	}
	return text
}

// Bool 读取必填布尔入参。
func (a Arguments) Bool(name string) (bool, error) {
	// value、ok 是原始入参值及其存在性。
	value, ok := a[name]
	if !ok {
		return false, InvalidArgument("缺少必填参数 " + name)
	}
	// flag 是布尔形态的值。
	flag, ok := value.(bool)
	if !ok {
		return false, InvalidArgument("参数 " + name + " 必须是布尔值 true 或 false")
	}
	return flag, nil
}

// OptionalBool 读取可选布尔入参；缺失时返回默认值。
func (a Arguments) OptionalBool(name string, fallback bool) bool {
	// value、ok 是原始入参值及其存在性。
	value, ok := a[name]
	if !ok {
		return fallback
	}
	// flag 是布尔形态的值。
	flag, ok := value.(bool)
	if !ok {
		return fallback
	}
	return flag
}

// Int 读取必填整数入参；JSON 数字以 float64 到达，拒绝非整数。
func (a Arguments) Int(name string) (int, error) {
	// value、ok 是原始入参值及其存在性。
	value, ok := a[name]
	if !ok {
		return 0, InvalidArgument("缺少必填参数 " + name)
	}
	return asInt(name, value)
}

// OptionalInt 读取可选整数入参；缺失时返回默认值。
func (a Arguments) OptionalInt(name string, fallback int) int {
	// value、ok 是原始入参值及其存在性。
	value, ok := a[name]
	if !ok {
		return fallback
	}
	// number、err 是整数化结果；可选项类型非法时回落默认值。
	number, err := asInt(name, value)
	if err != nil {
		return fallback
	}
	return number
}

// Page 从 page 与 page_size 入参归一为分页大小与偏移量；入参从 1 开始计数。
func (a Arguments) Page() (limit int, offset int) {
	// size 是页大小，做上下限收敛。
	size := a.OptionalInt("page_size", defaultPageSize)
	if size <= 0 {
		size = defaultPageSize
	}
	if size > maxPageSize {
		size = maxPageSize
	}
	// page 是从 1 开始的页码；非法值回落第一页。
	page := a.OptionalInt("page", 1)
	if page < 1 {
		page = 1
	}
	return size, (page - 1) * size
}

// StringArray 读取字符串数组入参；非数组或元素非字符串时返回中文错误。
func (a Arguments) StringArray(name string) ([]string, error) {
	// value、ok 是原始入参值及其存在性。
	value, ok := a[name]
	if !ok {
		return nil, InvalidArgument("缺少必填参数 " + name)
	}
	// raw 是数组形态的通用值切片。
	raw, ok := value.([]any)
	if !ok {
		return nil, InvalidArgument("参数 " + name + " 必须是字符串数组")
	}
	// items 收集类型化后的字符串元素。
	items := make([]string, 0, len(raw))
	// element 是当前数组元素。
	for _, element := range raw {
		// text 是字符串元素。
		text, ok := element.(string)
		if !ok {
			return nil, InvalidArgument("参数 " + name + " 的每个元素都必须是字符串")
		}
		items = append(items, text)
	}
	return items, nil
}

// OptionalStringArray 读取可选字符串数组；缺失时返回空切片。
func (a Arguments) OptionalStringArray(name string) []string {
	// value、ok 是原始入参值及其存在性。
	value, ok := a[name]
	if !ok {
		return []string{}
	}
	// raw 是数组形态。
	raw, ok := value.([]any)
	if !ok {
		return []string{}
	}
	// items 收集字符串元素。
	items := make([]string, 0, len(raw))
	// element 是当前数组元素。
	for _, element := range raw {
		// text、ok 是元素的字符串值及其类型断言结果。
		if text, ok := element.(string); ok {
			items = append(items, text)
		}
	}
	return items
}

// asInt 把 JSON 反序列化产生的数字值安全转换为整数。
func asInt(name string, value any) (int, error) {
	// number、ok 是 JSON 数字值及其类型断言结果。
	number, ok := value.(float64)
	if !ok {
		return 0, InvalidArgument("参数 " + name + " 必须是整数")
	}
	// truncated 是取整后的整数。
	truncated := int(number)
	if float64(truncated) != number {
		return 0, InvalidArgument("参数 " + name + " 必须是整数")
	}
	return truncated, nil
}
