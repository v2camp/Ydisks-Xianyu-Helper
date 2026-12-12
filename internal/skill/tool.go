package skill

import (
	"context"
	"fmt"

	"xianyu-go/internal/capability"
	"xianyu-go/internal/toolkit"
)

// LoadToolName 是渐进式披露中加载 L2 正文的工具名。
const LoadToolName = "skill_load"

// Visibility 判断指定动线对当前调用方是否可见；nil 表示全部可见。
// 由组合层按会话档位与启用状态注入，本包不判断权限。
type Visibility func(name string) bool

// RegisterLoadTool 把 skill_load 注册为只读工具。
//
// 工具入参只有 skill_name，返回该动线的 L2 流程正文。三处拒绝：
// 动线未登记、当前调用方不可见、正文为空。错误信息显式带上名称，
// 让模型能纠正重试，且任何拒绝路径都不返回正文片段。
// registrar 为 nil 时静默跳过，保持与其他工具注册函数一致的容错语义。
func RegisterLoadTool(registrar toolkit.Registrar, catalog *Catalog, visible Visibility) {
	if registrar == nil {
		return
	}
	// handler 是 skill_load 的业务处理器：校验可见性后返回正文。
	handler := func(_ context.Context, _ *toolkit.CallIdentity, args toolkit.Arguments) (any, error) {
		// name、err 是模型给出的动线名与读取失败原因。
		name, err := args.String("skill_name")
		if err != nil {
			return nil, err
		}
		if visible != nil && !visible(name) {
			return nil, fmt.Errorf("动线 %s 在当前配置下不可用", name)
		}
		// procedure、procErr 是动线流程正文与读取失败原因。
		procedure, procErr := catalog.Procedure(name)
		if procErr != nil {
			return nil, procErr
		}
		return map[string]any{"skill_name": name, "procedure": procedure}, nil
	}
	registrar.RegisterTools(toolkit.ToolDef{
		Name:        LoadToolName,
		Description: "加载一条动线的完整流程说明。先看 L1 摘要判断需要哪条动线，再调用本工具获取步骤；返回内容只是流程知识，不授予任何能力。",
		Risk:        capability.RiskRead,
		Args: []toolkit.ArgSpec{
			{Name: "skill_name", Type: toolkit.ArgString, Required: true, Description: "要加载的动线名称，取自 L1 摘要列表。"},
		},
		Handler: handler,
	})
}
