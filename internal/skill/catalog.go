package skill

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"xianyu-go/internal/capability"
)

// skillNamePattern 是动线标识的合法格式：小写字母开头，允许小写字母、数字与 . _ -。
var skillNamePattern = regexp.MustCompile(`^[a-z][a-z0-9._-]*$`)

// Catalog 是动线声明的只读注册表。
//
// 装配期一次性构建后不再变更，可被多个消费方并发读取而无需加锁。
// 注册期即校验：名称合法且唯一、每条动线引用的能力都已登记在能力目录中。
// 校验失败直接报错而不静默跳过——未登记的动线会「看似存在但永远加载不到」，
// 排查成本远高于装配期失败。
type Catalog struct {
	// skills 是按名称索引的动线声明，构建完成后只读。
	skills map[string]Skill
	// names 是按字典序排列的动线名，保证摘要输出稳定。
	names []string
}

// NewCatalog 用给定动线与能力目录构建注册表。
// capabilities 用于校验每条动线引用的能力名是否真实登记；为 nil 时跳过能力校验。
func NewCatalog(capabilities *capability.Catalog, skills ...Skill) (*Catalog, error) {
	// table 是构建中的名称索引。
	table := make(map[string]Skill, len(skills))
	// skill 是当前待登记的动线。
	for _, skill := range skills {
		// err 是单条动线声明校验失败原因。
		if err := validateSkill(skill, capabilities); err != nil {
			return nil, err
		}
		// exists 表示同名动线是否已被占用。
		if _, exists := table[skill.Name]; exists {
			return nil, fmt.Errorf("动线名重复，无法登记：%q", skill.Name)
		}
		table[skill.Name] = skill
	}
	// names 是按字典序排列的动线名。
	names := make([]string, 0, len(table))
	// name 是当前动线名。
	for name := range table {
		names = append(names, name)
	}
	sort.Strings(names)
	return &Catalog{skills: table, names: names}, nil
}

// Summaries 返回全部动线的 L1 元数据，按名称字典序排列，不含 Procedure。
func (c *Catalog) Summaries() []Summary {
	if c == nil {
		return nil
	}
	// result 是动线摘要列表。
	result := make([]Summary, 0, len(c.names))
	// name 是当前动线名。
	for _, name := range c.names {
		result = append(result, Summary{Name: name, Description: c.skills[name].Description})
	}
	return result
}

// Procedure 返回指定动线的 L2 流程正文；未登记时返回明确错误。
func (c *Catalog) Procedure(name string) (string, error) {
	if c == nil {
		return "", fmt.Errorf("动线注册表未装配")
	}
	// skill、ok 是命中的动线与命中标志。
	skill, ok := c.skills[name]
	if !ok {
		return "", fmt.Errorf("动线未登记：%s", name)
	}
	return skill.Procedure, nil
}

// Capabilities 返回指定动线引用的能力名副本；未登记时返回 nil。
// 消费方用它计算动线的档位要求，只读返回副本避免外部修改注册表内部切片。
func (c *Catalog) Capabilities(name string) []string {
	if c == nil {
		return nil
	}
	// skill、ok 是命中的动线与命中标志。
	skill, ok := c.skills[name]
	if !ok {
		return nil
	}
	return append([]string(nil), skill.Capabilities...)
}

// CapabilityUnion 返回全部动线引用能力的去重并集，按字典序排列。
//
// 消费方用它决定「注册表里的动线需要哪些工具」：动线只有把能力暴露给模型才能真正执行，
// 因此工具源必须按并集放行，而不是各自维护一份白名单。排序保证输出稳定。
func (c *Catalog) CapabilityUnion() []string {
	if c == nil {
		return nil
	}
	// set 是去重后的能力名集合。
	set := make(map[string]struct{}, len(c.skills)*2)
	// name 是当前动线名。
	for _, name := range c.names {
		// capName 是当前动线引用的能力名。
		for _, capName := range c.skills[name].Capabilities {
			set[capName] = struct{}{}
		}
	}
	// result 是排序后的并集。
	result := make([]string, 0, len(set))
	// capName 是当前能力名。
	for capName := range set {
		result = append(result, capName)
	}
	sort.Strings(result)
	return result
}

// validateSkill 校验单条动线声明自洽且引用的能力已登记。
func validateSkill(skill Skill, capabilities *capability.Catalog) error {
	if !skillNamePattern.MatchString(skill.Name) {
		return fmt.Errorf("动线名非法，必须小写字母开头且只含小写字母、数字与 . _ -：%q", skill.Name)
	}
	if strings.TrimSpace(skill.Description) == "" {
		return fmt.Errorf("动线 %s 缺少一句话用途描述", skill.Name)
	}
	if strings.TrimSpace(skill.Procedure) == "" {
		return fmt.Errorf("动线 %s 缺少流程正文", skill.Name)
	}
	if !skill.ConfirmPolicy.Valid() {
		return fmt.Errorf("动线 %s 的确认策略非法：%q", skill.Name, skill.ConfirmPolicy)
	}
	if capabilities == nil {
		return nil
	}
	// capName 是当前引用的能力名。
	for _, capName := range skill.Capabilities {
		// ok 表示该能力是否已在目录中登记。
		if _, ok := capabilities.Lookup(capName); !ok {
			return fmt.Errorf("动线 %s 引用了未登记的能力：%q", skill.Name, capName)
		}
	}
	return nil
}
