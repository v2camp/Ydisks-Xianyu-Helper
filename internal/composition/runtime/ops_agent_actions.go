// ops_agent_actions.go 把运营线程提议端口与写工具执行器投影到运行时。
package runtime

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"

	opschatapp "xianyu-go/internal/application/opschat"
	"xianyu-go/internal/capability"
	composition "xianyu-go/internal/composition"
	"xianyu-go/internal/toolkit"
)

// opsProposalSink 延迟读取运营线程提议端口，破解 Runner 与会话服务的构造环。
type opsProposalSink struct {
	// services 返回已完成装配的应用服务集合。
	services func() *composition.Services
}

// 编译期断言：提议端口投影覆盖应用层契约。
var _ opschatapp.ProposalPort = opsProposalSink{}

// newOpsProposalSink 构造提议端口投影。
func newOpsProposalSink(services func() *composition.Services) opsProposalSink {
	return opsProposalSink{services: services}
}

// Propose 调用线程服务的动作提议；服务未就绪时返回错误。
func (s opsProposalSink) Propose(ctx context.Context, input opschatapp.ProposalInput) (opschatapp.ProposalResult, error) {
	if s.services == nil {
		return opschatapp.ProposalResult{}, errors.New("运营服务未装配")
	}
	// services 是当前已装配的应用服务集合。
	services := s.services()
	if services == nil {
		return opschatapp.ProposalResult{}, errors.New("运营服务未就绪")
	}
	// port 是线程服务实现的提议端口。
	port := services.OpsThreadProposals()
	if port == nil {
		return opschatapp.ProposalResult{}, errors.New("运营动作提议未装配")
	}
	return port.Propose(ctx, input)
}

// opsToolExecutor 用共享工具目录执行已批准的写工具。
// 它只接受运营写白名单内且危险等级不是只读或报价的工具，防止执行器被当作读取通道。
type opsToolExecutor struct {
	// ports 延迟读取已完成装配的 transport ports。
	ports func() composition.TransportPorts
	// lifecycle 延迟读取进程生命周期 Context。
	lifecycle func() context.Context
	// logger 是脱敏日志器，保留用于可观测性扩展。
	logger *slog.Logger
	// registryOnce 保证共享工具目录只构造一次。
	registryOnce sync.Once
	// registry 是共享工具目录；构造失败时保持 nil。
	registry *toolkit.Registry
}

// 编译期断言：执行器覆盖应用层写工具端口。
var _ opschatapp.ToolExecutor = (*opsToolExecutor)(nil)

// newOpsToolExecutor 构造写工具执行器；必需依赖缺失时返回 nil。
// ports 延迟读取 transport 端口；lifecycle 提供进程生命周期 Context；logger 是脱敏日志器。
func newOpsToolExecutor(ports func() composition.TransportPorts, lifecycle func() context.Context, logger *slog.Logger) *opsToolExecutor {
	if ports == nil || lifecycle == nil {
		return nil
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &opsToolExecutor{ports: ports, lifecycle: lifecycle, logger: logger}
}

// registryOrBuild 延迟构造并复用共享工具目录。
func (e *opsToolExecutor) registryOrBuild() *toolkit.Registry {
	if e == nil {
		return nil
	}
	e.registryOnce.Do(func() {
		e.registry = newOpsToolRegistry(e.ports(), e.lifecycle())
	})
	return e.registry
}

// ExecuteTool 执行一个已批准的写工具。
// userID 是动作归属管理员；toolName 必须是运营写白名单工具；args 是严格校验后的参数。
func (e *opsToolExecutor) ExecuteTool(ctx context.Context, userID int64, toolName string, args map[string]any) (any, error) {
	if e == nil || !opschatapp.WriteToolAllowed(toolName) {
		return nil, fmt.Errorf("工具 %s 不在运营写动作范围", toolName)
	}
	// registry 是共享工具目录。
	registry := e.registryOrBuild()
	if registry == nil {
		return nil, errors.New("运营写工具未装配")
	}
	// def、ok 是按名命中的工具定义。
	def, ok := registry.Lookup(toolName)
	if !ok {
		return nil, fmt.Errorf("工具 %s 未装配", toolName)
	}
	if def.Risk == capability.RiskRead || def.Risk == capability.RiskQuote {
		return nil, fmt.Errorf("工具 %s 不是写动作", toolName)
	}
	return def.Handler(ctx, &toolkit.CallIdentity{UserID: userID, Source: "ops_web_confirmed"}, toolkit.Arguments(args))
}

// buildOpsActionExecutor 构造运营写动作执行器；依赖缺失时返回 nil 接口。
// services 延迟返回已完成装配的应用服务；lifecycle 是进程生命周期 Context；logger 是脱敏日志器。
func buildOpsActionExecutor(services func() *composition.Services, lifecycle func() context.Context, logger *slog.Logger) opschatapp.ToolExecutor {
	// executor 是写动作执行器；依赖缺失时为 nil。
	executor := newOpsToolExecutor(func() composition.TransportPorts { return services().TransportPorts() }, lifecycle, logger)
	if executor == nil {
		return nil
	}
	return executor
}
