package runtime

import (
	"context"
	"fmt"
	"log/slog"

	"xianyu-go/internal/adapter"
	"xianyu-go/internal/application/lifecycle"
	orderapp "xianyu-go/internal/application/orders"
	"xianyu-go/internal/auth"
	"xianyu-go/internal/automation"
	"xianyu-go/internal/backup"
	"xianyu-go/internal/browser"
	"xianyu-go/internal/capability"
	composition "xianyu-go/internal/composition"
	"xianyu-go/internal/db"
	"xianyu-go/internal/engine"
	"xianyu-go/internal/heartbeat"
	"xianyu-go/internal/mcp"
	"xianyu-go/internal/netguard"
	"xianyu-go/internal/renewal"
	"xianyu-go/internal/server"
)

// RuntimeOptions 是 cmd 已解析后交给组合根的运行时配置。
type RuntimeOptions struct {
	// NoBrowser 表示操作者显式禁用浏览器自动化。
	NoBrowser bool
	// SecureCookie 控制 HTTP 会话 Cookie 的 Secure 属性。
	SecureCookie bool
	// WebDir 是前端静态资源路径。
	WebDir string
	// Addr 是 HTTP 监听地址。
	Addr string
	// MCPEnvironmentToken 是 XIANYU_MCP_TOKEN 引导令牌；空白表示不配置环境令牌。
	MCPEnvironmentToken string
	// BackupDir 是卡密与自动化规则定时备份的落盘目录；空白表示不启用定时备份。
	BackupDir string
}

// RuntimeInfrastructure 是 cmd 打开后交给组合根的基础设施资源。
type RuntimeInfrastructure struct {
	// Store 是已迁移并完成敏感字段升级的数据库仓储入口。
	Store *db.Store
	// Logger 是进程级脱敏结构化日志器。
	Logger *slog.Logger
}

// Runtime 是由组合根创建并由 cmd 启动、等待和关闭的完整进程运行时。
type Runtime struct {
	// HTTPServer 是只持有 transport Port 的 HTTP 服务。
	HTTPServer *server.Server
	// Lifecycle 是 cmd 独占启动和关闭的后台组件协调器。
	Lifecycle *lifecycle.Coordinator
	// MCPEndpoint 是已挂载到 /mcp 的协议端点，供后续注册工具与设置变更后失效缓存。
	MCPEndpoint *mcp.Endpoint
}

// BuildRuntime 构造全部基础设施适配器、应用服务和生命周期组件，但不启动任何 worker。
func BuildRuntime(options RuntimeOptions, infrastructure RuntimeInfrastructure) (Runtime, error) {
	if infrastructure.Store == nil || infrastructure.Logger == nil {
		return Runtime{}, fmt.Errorf("组合根基础设施不完整")
	}
	// services 在全部组合完成前保持 nil；首次连接回调只会在生命周期启动后触发，因此不会观察到半初始化服务。
	var services *composition.Services
	// supportAgentFactory 是账号级客服 Agent 生成器工厂；依赖不完整时为 nil，全部账号沿用默认单次问答。
	supportAgentFactory := buildSupportAgentFactory(infrastructure.Store, func() *composition.Services { return services }, infrastructure.Logger)
	// replyImageDeliveryProvider 在账号启动时解析图片自动回复投递端口；
	// 与 supportAgentFactory 同样经闭包延迟读取 services，破解应用服务晚于账号管理器构造的顺序环。
	replyImageDeliveryProvider := buildReplyImageDeliveryProvider(func() *composition.Services { return services })
	// initialOrderSync 是账号首次消息传输就绪后的订单同步回调，失败交给 Adapter 记录，不影响连接。
	initialOrderSync := func(ctx context.Context, accountID string) error {
		if services == nil {
			return fmt.Errorf("订单运行时同步服务尚未完成装配")
		}
		return services.RefreshRuntimeAccount(ctx, accountID)
	}
	// browserManager 是可选 Chromium 生命周期拥有者；禁用浏览器时保持 nil。
	var browserManager *browser.Manager
	if !options.NoBrowser {
		browserManager = browser.NewManager(infrastructure.Logger)
	}
	// runtimeBundle、bundleErr 分别是账号运行时依赖集合及其构造失败原因。
	runtimeBundle, bundleErr := adapter.NewRuntimeBundle(infrastructure.Store, browserManager, infrastructure.Logger, initialOrderSync, supportAgentFactory, replyImageDeliveryProvider)
	if bundleErr != nil {
		return Runtime{}, fmt.Errorf("构造账号运行时依赖失败: %w", bundleErr)
	}
	// lifecycleCoordinator 由 cmd 最终拥有，用于按顺序启动并逆序关闭后台组件。
	lifecycleCoordinator, lifecycleErr := buildRuntimeLifecycleCoordinator(infrastructure, runtimeBundle, browserManager, options.BackupDir)
	if lifecycleErr != nil {
		return Runtime{}, lifecycleErr
	}
	// orderDependencies、orderErr 分别是订单应用服务的仓储适配器及其构造错误。
	orderDependencies, orderErr := adapter.NewOrderDependencies(infrastructure.Store)
	if orderErr != nil {
		return Runtime{}, fmt.Errorf("构造订单基础设施依赖失败: %w", orderErr)
	}
	// accountDependencies、accountErr 分别是账号应用服务的仓储适配器及其构造错误。
	accountDependencies, accountErr := adapter.NewAccountDependencies(infrastructure.Store)
	if accountErr != nil {
		return Runtime{}, fmt.Errorf("构造账号基础设施依赖失败: %w", accountErr)
	}
	// itemDependencies、itemErr 分别是商品应用服务的仓储适配器及其构造错误。
	itemDependencies, itemErr := adapter.NewItemDependencies(infrastructure.Store)
	if itemErr != nil {
		return Runtime{}, fmt.Errorf("构造商品基础设施依赖失败: %w", itemErr)
	}
	// automationDependencies、automationErr 分别是自动化应用服务的仓储适配器及其构造错误。
	automationDependencies, automationErr := adapter.NewAutomationDependencies(infrastructure.Store)
	if automationErr != nil {
		return Runtime{}, fmt.Errorf("构造自动化基础设施依赖失败: %w", automationErr)
	}
	// miscDependencies、miscErr 分别是通知、分析和卡券服务的仓储适配器及其构造错误。
	miscDependencies, miscErr := adapter.NewMiscDependencies(infrastructure.Store)
	if miscErr != nil {
		return Runtime{}, fmt.Errorf("构造通知分析卡券基础设施依赖失败: %w", miscErr)
	}
	// adminSettingsDependencies、chatDependencies、systemDependencies 分别提供管理设置、聊天和系统探测适配器。
	adminSettingsDependencies := adapter.NewAdminSettingsDependencies(infrastructure.Store)
	// chatDependencies 提供聊天用例需要的持久化和平台适配能力。
	chatDependencies := adapter.NewChatDependencies(infrastructure.Store)
	// systemDependencies 提供健康检查和订单补偿等系统级窄适配能力。
	systemDependencies := adapter.NewSystemDependencies(infrastructure.Store)
	if adminSettingsDependencies == nil || chatDependencies == nil || systemDependencies == nil {
		return Runtime{}, fmt.Errorf("构造 transport 基础设施依赖失败")
	}
	// orderReconciliationRecovery、reconciliationErr 分别是订单补偿协调器及其构造错误。
	orderReconciliationRecovery, reconciliationErr := orderapp.NewReconciliationRecoveryCoordinator(systemDependencies.NewReconciliationService(infrastructure.Logger))
	if reconciliationErr != nil {
		return Runtime{}, fmt.Errorf("构造订单补偿恢复协调器失败: %w", reconciliationErr)
	}
	// databaseHealth 是 HTTP 健康检查使用的窄数据库探测 Port。
	databaseHealth := systemDependencies.NewDatabaseHealth()
	if databaseHealth == nil {
		return Runtime{}, fmt.Errorf("构造数据库健康检查端口失败")
	}
	// platformDependencies、platformErr 分别是平台协议适配器集合及其构造错误，仅组合层可持有。
	platformDependencies, platformErr := adapter.NewDefaultPlatformDependencies(infrastructure.Logger)
	if platformErr != nil {
		return Runtime{}, fmt.Errorf("构造平台基础设施依赖失败: %w", platformErr)
	}
	// qrLifecycle 是二维码平台管理器可选的进程生命周期能力；HTTP Port 仍只暴露二维码用例。
	qrLifecycle, qrLifecycleEnabled := platformDependencies.QRLoginService().(interface {
		Start(context.Context) error
		CloseContext(context.Context) error
	})
	if qrLifecycleEnabled {
		// addErr 是二维码后台会话管理器登记失败原因；其关闭发生在 HTTP 停止之后，由协调器统一等待任务退出。
		if addErr := lifecycleCoordinator.Add(lifecycle.NamedComponent{Name: "qr-login-manager", Component: lifecycle.FuncComponent{StartFunc: qrLifecycle.Start, CloseFunc: qrLifecycle.CloseContext}}); addErr != nil {
			return Runtime{}, fmt.Errorf("登记二维码生命周期组件失败: %w", addErr)
		}
	}
	// mcpEndpoint、mcpRoute、mcpErr 分别是 MCP 协议端点、/mcp 挂载条目与装配错误。
	// 端点只依赖数据库仓储，先于应用服务装配，以便把安全守卫作为配置变更失效端口注入管理用例。
	mcpEndpoint, mcpRoute, mcpErr := BuildMCPEndpoint(infrastructure.Store, options.MCPEnvironmentToken)
	if mcpErr != nil {
		return Runtime{}, fmt.Errorf("构造 MCP 端点失败: %w", mcpErr)
	}
	// transportApplications、transportErr 分别是通知等共享应用服务集合及其构造错误。
	transportApplications, transportErr := adapter.NewTransportApplicationServices(adapter.TransportApplicationServiceOptions{
		AutomationDependencies: automationDependencies, MiscDependencies: miscDependencies, AdminSettingsDependencies: adminSettingsDependencies,
		AdminRuntime: runtimeBundle.Manager, AccountTaskRunner: adapter.NewAccountTaskRunner(runtimeBundle.Automation), ChannelSender: runtimeBundle.Notifier, ModelClient: adapter.NewAIModelClient(), OutboundPolicy: netguard.DefaultPolicy(),
		MCPInvalidator: mcpEndpoint.Guard(),
	})
	if transportErr != nil {
		return Runtime{}, fmt.Errorf("构造 transport 应用服务失败: %w", transportErr)
	}
	// 敏感设置写入后让 AI 密钥缓存立即失效：application 只声明窄接口，engine 侧实现，
	// 由组合根把两边接起来，避免应用层反向依赖引擎实现。
	if transportApplications.Settings != nil {
		transportApplications.Settings.SetCredentialCacheInvalidator(engine.DefaultAIKeyProvider())
	}
	// updateRunningCookie 将平台返回的新 Cookie 同步到运行时；值不记录到日志。
	updateRunningCookie := func(ctx context.Context, accountID, value string) {
		if services == nil {
			return
		}
		// updateErr 是 Cookie 写回账号运行时失败原因，不包含 Cookie 明文。
		if updateErr := services.UpdateRunningCookie(ctx, accountID, value); updateErr != nil {
			infrastructure.Logger.Warn("Cookie 更新后同步账号运行时失败", "cookie_id", accountID, "err", updateErr)
		}
	}
	// sessionRecovery 仅把确认的会话失效交给已构造的账号应用服务恢复。
	sessionRecovery := adapter.NewSessionRecoveryHandler(infrastructure.Logger, func(ctx context.Context, accountID string) bool {
		return services != nil && services.RecoverExpiredCredential(ctx, accountID)
	})
	// opsActionExecutor 是运营写动作执行端口；与 Runner 共用同一套工具目录。
	opsActionExecutor := buildOpsActionExecutor(func() *composition.Services { return services }, lifecycleCoordinator.Context, infrastructure.Logger)
	// services、buildErr 分别是完成装配的应用服务集合及其构造错误。
	services, buildErr := composition.New(composition.Dependencies{
		OrderDependencies: orderDependencies, AccountDependencies: accountDependencies, ItemDependencies: itemDependencies,
		ChatDependencies: chatDependencies, AutomationDependencies: automationDependencies, TransportApplications: transportApplications,
		OrderReconciliationRecovery: orderReconciliationRecovery, Manager: runtimeBundle.Manager, Automation: runtimeBundle.Automation, OrderDetails: runtimeBundle.OrderDetails,
		Notifier: runtimeBundle.Notifier, Chat: runtimeBundle.Chat, Logger: infrastructure.Logger,
		MTopClient: platformDependencies.MTOPClient, LongLoginClient: platformDependencies.LongLoginClient, QRLogin: platformDependencies.QRLoginService(),
		UpdateRunningCookie: updateRunningCookie, SessionRecovery: sessionRecovery, LifecycleContext: lifecycleCoordinator.Context,
		OpsChat: infrastructure.Store.OpsChat, OpsChatSender: buildOpsChatSender(infrastructure.Store, lifecycleCoordinator.Context),
		OpsThreads:   infrastructure.Store.OpsThreads,
		OpsTurnLogs:  infrastructure.Store.OpsTurnLogs,
		MarketStores: adapter.NewMarketStores(infrastructure.Store),
		// opsAgentRunner 延迟读取 services，避免应用服务晚于账号运行时构造的顺序环。
		OpsAgentRunner:    buildOpsAgentRunnerPort(infrastructure.Store, func() *composition.Services { return services }, lifecycleCoordinator.Context, infrastructure.Logger),
		OpsActionExecutor: opsActionExecutor,
	})
	if buildErr != nil {
		return Runtime{}, fmt.Errorf("构造应用服务集合失败: %w", buildErr)
	}
	// httpServerRef 保存 HTTP 服务构造完成后的引用，供 MCP 后台任务总览按调用时读取。
	var httpServerRef *server.Server
	// mcpBackgroundTasks 延迟读取进程后台任务快照；服务未就绪时返回空列表。
	mcpBackgroundTasks := newMCPBackgroundTasks(func() *server.Server { return httpServerRef })
	// httpServer、serverErr 分别是纯 HTTP transport 实例及其构造错误。
	httpServer, serverErr := buildHTTPServer(services, options, infrastructure, databaseHealth, mcpRoute, sessionRecovery)
	if serverErr != nil {
		return Runtime{}, fmt.Errorf("构造 HTTP 服务失败: %w", serverErr)
	}
	httpServerRef = httpServer
	// 应用服务与 HTTP 服务均就绪后把各域工具注册到同一个 MCP 协议服务器。
	RegisterMCPTools(mcpEndpoint, services.TransportPorts(), services.LifecycleContext, mcpBackgroundTasks)
	// qqbotErr 是可选 QQ 入站命令网关登记失败原因；未启用时该步骤为空操作。
	if qqbotErr := addQQBotGatewayComponent(lifecycleCoordinator, infrastructure, services.TransportPorts(), databaseHealth.Ping); qqbotErr != nil {
		return Runtime{}, qqbotErr
	}
	// 应用 worker 与商品周期同步组件统一由协调器拥有，抽成独立函数以保持 BuildRuntime 可读。
	if workerErr := registerApplicationWorkers(lifecycleCoordinator, services, infrastructure.Store, infrastructure.Logger); workerErr != nil {
		return Runtime{}, workerErr
	}
	return Runtime{HTTPServer: httpServer, Lifecycle: lifecycleCoordinator, MCPEndpoint: mcpEndpoint}, nil
}

// buildHTTPServer 构造只持有 transport Port 的 HTTP 服务。
// services 是已完成装配的应用服务；options 是运行时配置；infrastructure 提供数据库与日志；
// databaseHealth 是健康检查端口；mcpRoute 是 /mcp 挂载条目；sessionRecovery 是会话恢复回调。
func buildHTTPServer(services *composition.Services, options RuntimeOptions, infrastructure RuntimeInfrastructure, databaseHealth server.DatabaseHealthPort, mcpRoute server.ExtraRoute, sessionRecovery adapter.SessionRecoveryHandler) (*server.Server, error) {
	// serverDependencies、dependenciesErr 分别是投影给 HTTP transport 的依赖快照与构造错误。
	serverDependencies, dependenciesErr := ServerDependencies(services, HTTPDependencies{
		Auth: &auth.Service{Store: infrastructure.Store, Logger: infrastructure.Logger, Secure: options.SecureCookie}, WebDir: options.WebDir, Addr: options.Addr,
		Logger: infrastructure.Logger, DatabaseHealth: databaseHealth,
		ExtraRoutes: []server.ExtraRoute{mcpRoute},
	}, sessionRecovery)
	if dependenciesErr != nil {
		return nil, dependenciesErr
	}
	return server.New(serverDependencies)
}

// buildOpsAgentRunnerPort 构造运营后台 Agent 回合执行端口。
// services 延迟返回已完成装配的应用服务，破解应用服务晚于账号运行时构造的顺序环；
// lifecycle 是进程生命周期 Context；logger 是脱敏日志器。
func buildOpsAgentRunnerPort(store *db.Store, services func() *composition.Services, lifecycle func() context.Context, logger *slog.Logger) *opsAgentRunner {
	// ports 延迟读取已装配的 transport 端口快照，首次回合时服务必已构造完成。
	return newOpsAgentRunner(store, func() composition.TransportPorts { return services().TransportPorts() }, lifecycle, newOpsProposalSink(services), logger)
}

// newMCPBackgroundTasks 构造按调用时读取进程后台任务快照的延迟闭包。
// serverRef 返回当前 HTTP 服务实例；尚未就绪时返回空列表，避免 MCP 总览读到半初始化服务。
func newMCPBackgroundTasks(serverRef func() *server.Server) func() []capability.BackgroundTask {
	// 返回的闭包在每次调用时重新读取 HTTP 服务引用。
	return func() []capability.BackgroundTask {
		// httpServer 是当前已构造完成的 HTTP 服务；nil 表示尚未就绪。
		httpServer := serverRef()
		if httpServer == nil {
			return nil
		}
		return mcpBackgroundTasksFromSnapshots(httpServer.BackgroundTaskSnapshots())
	}
}

// buildRuntimeLifecycleCoordinator 按依赖顺序登记基础后台组件，返回尚未启动的生命周期协调器。
// 参数 infrastructure 提供数据库与日志；runtimeBundle 是账号运行时依赖集合；
// browserManager 是可选浏览器生命周期拥有者，nil 表示禁用浏览器；
// backupDir 是卡密与自动化规则定时备份目录，空白表示不启用该服务。
// 返回值是完成登记的协调器；error 非空时组合根必须立即失败，不得暴露半装配运行时。
func buildRuntimeLifecycleCoordinator(infrastructure RuntimeInfrastructure, runtimeBundle *adapter.RuntimeBundle, browserManager *browser.Manager, backupDir string) (*lifecycle.Coordinator, error) {
	// lifecycleCoordinator 收纳本次登记的全部基础后台组件，由 cmd 负责启动与逆序关闭。
	lifecycleCoordinator := lifecycle.NewCoordinator()
	if browserManager != nil {
		// addErr 是浏览器组件登记失败原因，失败时运行时不得继续暴露。
		if addErr := lifecycleCoordinator.Add(lifecycle.NamedComponent{Name: "browser", Component: lifecycle.FuncComponent{StartFunc: browserManager.InitializeContext, CloseFunc: browserManager.CloseContext}}); addErr != nil {
			return nil, fmt.Errorf("登记浏览器生命周期组件失败: %w", addErr)
		}
	}
	// automationScheduler、renewalScheduler 分别负责自动化延迟任务和凭证续期扫描。
	automationScheduler := automation.NewScheduler(runtimeBundle.Automation)
	// renewalScheduler 负责账号凭证的定期续期，其运行与停止由生命周期协调器统一拥有。
	renewalScheduler := renewal.NewScheduler(infrastructure.Store, runtimeBundle.Manager, runtimeBundle.Adapter, infrastructure.Logger, runtimeBundle.Notifier)
	// heartbeatStore 是进程心跳表的持久化边界；供应用内心跳写者与宿主检查共用，只写自有数据库。
	heartbeatStore := db.NewHeartbeatStore(infrastructure.Store.DB, infrastructure.Store.Dialect, "")
	// heartbeatWriter 是进程级心跳写者；XIANYU_HEARTBEAT_INTERVAL_SECONDS 为 0 时返回 nil 表示显式关闭。
	heartbeatWriter := heartbeat.NewWriter(heartbeatStore, infrastructure.Logger)
	if heartbeatWriter != nil {
		// addErr 是进程心跳写者登记失败原因；关闭（nil）时不登记，宿主检查发现空表即「未配置」。
		if addErr := lifecycleCoordinator.Add(lifecycle.NamedComponent{Name: "process-heartbeat", Component: lifecycle.FuncComponent{StartFunc: func(ctx context.Context) error { go heartbeatWriter.Run(ctx); return nil }, CloseFunc: heartbeatWriter.WaitContext}}); addErr != nil {
			return nil, fmt.Errorf("登记进程心跳写者失败: %w", addErr)
		}
	}
	// aiReadinessProbe 是 AI 启用链路自检探针；周期为 0 时返回 nil 表示显式关闭。
	// 它把「配置了但没生效」从静默变成启动日志与周期告警：四闸门任一阻断都会在这里暴露。
	aiReadinessProbe := engine.NewAIReadinessProbe(infrastructure.Store, infrastructure.Logger)
	if aiReadinessProbe != nil {
		// addErr 是 AI 自检探针登记失败原因；登记失败时运行时不得继续暴露。
		if addErr := lifecycleCoordinator.Add(lifecycle.NamedComponent{Name: "ai-readiness", Component: lifecycle.FuncComponent{
			StartFunc: func(ctx context.Context) error { go aiReadinessProbe.Run(ctx); return nil },
			CloseFunc: aiReadinessProbe.WaitContext,
		}}); addErr != nil {
			return nil, fmt.Errorf("登记 AI 启用自检失败: %w", addErr)
		}
	}
	// attributionProbe 是归因表断流探针；周期为 0 时返回 nil 表示显式关闭。
	// 它把「埋点断了但没人知道」变成周期告警：两张归因表近 7 天都无新行即报警。
	attributionProbe := engine.NewAttributionProbe(infrastructure.Store, infrastructure.Logger)
	if attributionProbe != nil {
		// addErr 是归因断流探针登记失败原因。
		if addErr := lifecycleCoordinator.Add(lifecycle.NamedComponent{Name: "attribution-probe", Component: lifecycle.FuncComponent{
			StartFunc: func(ctx context.Context) error { go attributionProbe.Run(ctx); return nil },
			CloseFunc: attributionProbe.WaitContext,
		}}); addErr != nil {
			return nil, fmt.Errorf("登记归因断流探针失败: %w", addErr)
		}
	}
	// backupSource 是卡密与自动化规则的只读投影；备份服务经它读取两份业务资产。
	backupSource := adapter.NewBackupSource(infrastructure.Store)
	// backupService 是定时备份服务；备份目录为空白时返回 nil，表示部署方未启用。
	backupService := backup.NewService(backupSource, backupDir, infrastructure.Logger)
	if backupService != nil {
		// addErr 是定时备份服务登记失败原因；登记失败时运行时不得继续暴露。
		if addErr := lifecycleCoordinator.Add(lifecycle.NamedComponent{Name: "data-backup", Component: lifecycle.FuncComponent{StartFunc: func(ctx context.Context) error { go backupService.Run(ctx); return nil }, CloseFunc: backupService.WaitContext}}); addErr != nil {
			return nil, fmt.Errorf("登记定时备份服务失败: %w", addErr)
		}
	}
	// evalExportScheduler 是样本库周期导出器；周期为 0 时返回 nil 表示显式关闭。
	// 它让离线回归线的样本库不再依赖人工执行命令，是 B4 的落地入口。
	evalExportScheduler := newEvalExportScheduler(infrastructure.Store, infrastructure.Logger)
	if evalExportScheduler != nil {
		// addErr 是样本导出调度器登记失败原因；登记失败时运行时不得继续暴露。
		if addErr := lifecycleCoordinator.Add(lifecycle.NamedComponent{Name: "evalexport-scheduler", Component: lifecycle.FuncComponent{
			StartFunc: func(ctx context.Context) error { go evalExportScheduler.Run(ctx); return nil },
			CloseFunc: evalExportScheduler.WaitContext,
		}}); addErr != nil {
			return nil, fmt.Errorf("登记样本导出调度器失败: %w", addErr)
		}
	}
	// component 是按依赖顺序登记的基础后台组件，协调器负责后续取消和等待。
	for _, component := range []lifecycle.NamedComponent{
		{Name: "notifier", Component: lifecycle.FuncComponent{StartFunc: func(ctx context.Context) error { runtimeBundle.Notifier.Start(ctx); return nil }, CloseFunc: runtimeBundle.Notifier.WaitContext}},
		{Name: "account-manager", Component: lifecycle.FuncComponent{StartFunc: runtimeBundle.Manager.StartAll, CloseFunc: runtimeBundle.Manager.StopAllContext}},
		{Name: "account-watchdog", Component: lifecycle.FuncComponent{StartFunc: func(ctx context.Context) error { go runtimeBundle.Manager.RunWatchdog(ctx); return nil }, CloseFunc: runtimeBundle.Manager.WaitWatchdog}},
		{Name: "automation-scheduler", Component: lifecycle.FuncComponent{StartFunc: func(ctx context.Context) error { go automationScheduler.Run(ctx); return nil }, CloseFunc: automationScheduler.WaitContext}},
		{Name: "renewal-scheduler", Component: lifecycle.FuncComponent{StartFunc: func(ctx context.Context) error { go renewalScheduler.Run(ctx); return nil }, CloseFunc: renewalScheduler.StopContext}},
	} {
		// addErr 是当前后台组件登记失败原因。
		if addErr := lifecycleCoordinator.Add(component); addErr != nil {
			return nil, fmt.Errorf("登记生命周期组件 %q 失败: %w", component.Name, addErr)
		}
	}
	return lifecycleCoordinator, nil
}
