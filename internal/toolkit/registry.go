package toolkit

import "sort"

// Registrar 是工具注册的最小接缝；MCP Endpoint 与运营 Agent Registry 都实现它。
type Registrar interface {
	// RegisterTools 批量登记工具定义；同名工具后写覆盖。
	RegisterTools(defs ...ToolDef)
}

// Registry 是按名索引的工具定义集合，供非 MCP 消费方筛选与执行。
type Registry struct {
	// defs 是按工具名索引的定义集合；首次写入时惰性初始化。
	defs map[string]ToolDef
}

// NewRegistry 构造空注册表。
func NewRegistry() *Registry {
	return &Registry{defs: make(map[string]ToolDef)}
}

// RegisterTools 批量登记工具定义；nil 注册表直接忽略。
func (r *Registry) RegisterTools(defs ...ToolDef) {
	if r == nil {
		return
	}
	if r.defs == nil {
		r.defs = make(map[string]ToolDef)
	}
	// def 是当前注册的工具定义。
	for _, def := range defs {
		if def.Name == "" {
			continue
		}
		r.defs[def.Name] = def
	}
}

// Defs 返回按工具名升序排列的定义快照。
func (r *Registry) Defs() []ToolDef {
	if r == nil || len(r.defs) == 0 {
		return nil
	}
	// names 是已登记工具名，用于稳定排序。
	names := r.Names()
	// defs 是按名排序的定义快照。
	defs := make([]ToolDef, 0, len(names))
	// name 是当前工具名。
	for _, name := range names {
		defs = append(defs, r.defs[name])
	}
	return defs
}

// Names 返回按字典序排列的工具名。
func (r *Registry) Names() []string {
	if r == nil || len(r.defs) == 0 {
		return nil
	}
	// names 收集全部已登记工具名。
	names := make([]string, 0, len(r.defs))
	// name 是当前已登记工具名。
	for name := range r.defs {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// Lookup 按名查找工具定义；未登记时返回零值与 false。
func (r *Registry) Lookup(name string) (ToolDef, bool) {
	if r == nil {
		return ToolDef{}, false
	}
	// def、ok 是按名命中的工具定义及其存在性。
	def, ok := r.defs[name]
	return def, ok
}
