// ops_runtime.go 装配运营对话与后台线程应用服务及其实时事件 Hub。
package composition

import (
	opschatapp "xianyu-go/internal/application/opschat"
	settingsapp "xianyu-go/internal/application/settings"
	"xianyu-go/internal/realtime"
)

// buildOpsRuntime 装配运营对话与后台线程应用服务及其实时事件 Hub。
// 仓储缺失时返回 nil 服务，由 HTTP Port 校验在启动期暴露。
func buildOpsRuntime(dependencies Dependencies) (*opschatapp.Service, *opschatapp.ThreadService, *realtime.Hub[opschatapp.ThreadEvent]) {
	// opsChatService 是运营对话应用服务；仓储缺失时为 nil。
	opsChatService := buildOpsChatService(dependencies)
	// opsThreadEvents 是运营线程实时事件 Hub，供 WS provider 订阅。
	opsThreadEvents := realtime.NewHub[opschatapp.ThreadEvent]()
	// opsThreadsService 是运营后台线程应用服务；仓储缺失时为 nil。
	opsThreadsService := buildOpsThreadService(dependencies, opsThreadEvents)
	return opsChatService, opsThreadsService, opsThreadEvents
}

// buildOpsChatService 装配运营对话应用服务；仓储缺失时返回 nil，由 HTTP Port 校验在启动期暴露。
func buildOpsChatService(dependencies Dependencies) *opschatapp.Service {
	// repository 是运营对话仓储适配器，未装配数据库时为 nil。
	repository := newOpsChatRepository(dependencies.OpsChat)
	if repository == nil {
		return nil
	}
	return opschatapp.NewService(repository, dependencies.OpsChatSender)
}

// buildOpsThreadService 装配运营后台线程应用服务；仓储缺失时返回 nil。
func buildOpsThreadService(dependencies Dependencies, publisher opschatapp.ThreadPublisher) *opschatapp.ThreadService {
	// repository 是运营线程与动作仓储适配器，未装配数据库时为 nil。
	repository := newOpsThreadRepository(dependencies.OpsThreads)
	if repository == nil {
		return nil
	}
	if dependencies.OpsAgentRunner == nil || dependencies.LifecycleContext == nil {
		return opschatapp.NewThreadService(repository, publisher)
	}
	// policy、policyErr 是运营写动作策略与构造错误。
	policy, policyErr := newOpsActionPolicy()
	if policyErr != nil {
		return nil
	}
	// settingsService 是用户设置应用服务；transport 应用服务未装配时为 nil，免授权按关闭处理。
	var settingsService *settingsapp.Service
	if dependencies.TransportApplications != nil {
		settingsService = dependencies.TransportApplications.Settings
	}
	// turnLogs 是回合埋点端口；仓储缺失时保持 nil，服务按不记录处理。
	var turnLogs opschatapp.TurnLogRepository
	if dependencies.OpsTurnLogs != nil {
		turnLogs = dependencies.OpsTurnLogs
	}
	// pushNotifier 是外部通道推送端口；设置服务或通知器缺失时保持 nil，回合行为不变。
	var pushNotifier opschatapp.OpsNotifier
	if settingsService != nil && dependencies.Notifier != nil {
		pushNotifier = opsPushNotifier{settings: settingsService, sender: dependencies.Notifier, logger: dependencies.Logger}
	}
	return opschatapp.NewThreadServiceWithTurns(repository, publisher, dependencies.LifecycleContext(), opschatapp.ThreadServiceOptions{
		Runner: dependencies.OpsAgentRunner, Actions: repository, Executor: dependencies.OpsActionExecutor,
		Policy: policy, AutoApprove: newOpsAutoApproveReader(settingsService), TurnLogs: turnLogs, Notifier: pushNotifier,
	})
}
