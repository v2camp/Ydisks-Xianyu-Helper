// Package account 实现多账号生命周期管理（supervisor）：
// 从 DB 加载启用的闲鱼账号，为每个账号起一个 engine.Account goroutine，
// 支持动态启停、状态查询、跨层 GetInstance（供 HTTP 手动发货等操作）。
//
// Manager 管理所有启用账号的运行实例。
package account

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"sync"
	"time"

	"xianyu-go/internal/automation"
	"xianyu-go/internal/db"
	"xianyu-go/internal/engine"
)

// ErrRestartIncomplete 表示账号重启在旧实例收束或新实例启动前被取消或失败，调用方可据此安排重试与状态展示。
var ErrRestartIncomplete = errors.New("账号重启未完成")

// legacyManagerShutdownTimeout 是兼容无 Context 停止入口时允许等待账号 worker 收束的最长预算。
const legacyManagerShutdownTimeout = 10 * time.Second

// ManagerOptions 是账号管理器的可选依赖。
//
// 收敛为结构体而不是继续追加位置参数：可选依赖已出现多项，位置参数无法表达
// 「只注入后一项」；字段零值时等价于「不注入该可选依赖」。
type ManagerOptions struct {
	// AIGeneratorFactory 是账号级模型生成器工厂；nil 时全部账号沿用默认单次问答。
	// 客服 Agent 由组合层经它注入，账号管理器只做透传，不解释生成器语义。
	AIGeneratorFactory engine.AIGeneratorFactory
	// ReplyImageDeliveryProvider 在账号启动时解析图片自动回复投递端口；nil 或返回 nil 时含图片的回复不发送。
	// 聊天应用服务晚于管理器构造，因此这里接收提供者而不是实例，避免运行期 setter 回填必需依赖。
	ReplyImageDeliveryProvider func() engine.ReplyImageDelivery
}

// Manager 管理所有账号运行时。
type Manager struct {
	store   *db.Store
	handler engine.Handler
	logger  *slog.Logger
	// aiGeneratorFactory 是账号级模型生成器工厂，可选；nil 时账号运行时沿用默认单次问答。
	// 构造后不再变更，读取不需要加锁，与 handler 同性质。
	aiGeneratorFactory engine.AIGeneratorFactory
	// replyImageDeliveryProvider 在账号启动时解析图片自动回复投递端口，可选；
	// 构造后不再变更，与 handler 同性质，读取不需要加锁。
	replyImageDeliveryProvider func() engine.ReplyImageDelivery
	// globalBudget 是进程级共享的全局日发送预算，由 NewManager 创建一次并注入每个账号闸门。
	// 归 Manager 持有至进程关停，自身无独立关停路径；锁与生命周期文档见 engine.SendBudget。
	globalBudget *engine.SendBudget

	mu       sync.Mutex
	accounts map[string]*managedAccount
	// stopping 保存正在执行删除/停止 fencing 的账号，阻止其被并发重新启动。
	stopping map[string]struct{}
	// stoppingAll 表示管理器正在执行全量关闭；关闭期间禁止新账号进入运行实例表。
	stoppingAll bool
	runCtx      context.Context
	// watchdog 是账号实例看门狗的退避状态与收束信号，按账号维度跨运行实例保留。
	watchdog *accountWatchdog
	// reloadCredential 读取账号最新的 Cookie 明文，供守护重建实例时使用管理员刚更新的登录信息。
	// 构造后不再变更，读取不需要加锁；生产由 NewManager 绑定 store.Cookies.GetValue。
	reloadCredential func(context.Context, string) (string, error)
	// accountDisabled 判断账号是否已被管理员停用；停用属人工意图，守护不得重启。
	// 构造后不再变更；生产由 NewManager 绑定 store.Cookies.GetStatus 并取反。
	accountDisabled func(context.Context, string) bool
	// supervisionSleep 按上下文等待退避时长，返回 false 表示等待被取消、守护应退出。
	// 构造后不再变更；生产为带上下文的计时等待，测试可注入立即返回的实现。
	supervisionSleep func(context.Context, time.Duration) bool
}

// managedAccount 用于本次流程后续判断的managed账号
type managedAccount struct {
	cookieID string
	acc      *engine.Account
	cancel   context.CancelFunc
	done     chan struct{} // Run 返回后关闭
	// stopping 表示该运行实例已经收到停止请求；保持为 true 直到完整收束，防止重启逃逸。
	stopping bool
	err      error
	// run 是可选的外部运行体覆盖，仅测试注入；为空时守护使用当前运行实例的 Run。
	// 生产路径完全依赖 ma.acc，因此重建实例后无需改写本字段。
	run func(context.Context) error
}

// NewManager 构造管理器；可选依赖经 options 注入，零值表示一项都不注入。
func NewManager(store *db.Store, handler engine.Handler, logger *slog.Logger, options ManagerOptions) *Manager {
	if logger == nil {
		logger = slog.Default()
	}
	// globalBudget 是进程级共享的全局日发送预算，额度来自数据库设置 global_send_daily_limit（0=不限），
	// 数据库未配置时回落到环境变量 XIANYU_GLOBAL_SEND_DAILY_LIMIT；store 可用时接入全局桶持久化并恢复今日用量。
	var globalBudget *engine.SendBudget
	if store != nil {
		// resolveCtx 是构造期读取全局额度与恢复用量的有限收口预算；NewManager 无 owner Context 可继承，
		// 按架构门禁要求显式限时，防止数据库读取无限等待阻塞管理器构造。
		resolveCtx, resolveCancel := context.WithTimeout(context.Background(), engine.SendBudgetRestoreTimeout)
		defer resolveCancel()
		// getSetting 是系统设置读取函数；store 未装配设置仓储时退化为仅读环境变量。
		var getSetting func(context.Context, string) (string, error)
		if store.Settings != nil {
			getSetting = store.Settings.Get
		}
		// limit 是解析出的全局日发送额度：数据库设置优先、环境变量兜底、缺省不限（0）。
		limit := engine.ResolveGlobalSendDailyLimit(resolveCtx, getSetting, os.Getenv)
		globalBudget = engine.NewSendBudget(limit, store.SendCounters, logger)
		globalBudget.Restore(resolveCtx)
	}
	// m 是装配完成的管理器，注入字段在构造期固化，运行期不再读环境变量。
	m := &Manager{
		store:                      store,
		handler:                    handler,
		logger:                     logger,
		aiGeneratorFactory:         options.AIGeneratorFactory,
		replyImageDeliveryProvider: options.ReplyImageDeliveryProvider,
		globalBudget:               globalBudget,
		accounts:                   make(map[string]*managedAccount),
		stopping:                   make(map[string]struct{}),
		watchdog:                   newAccountWatchdog(),
	}
	// reloadCredential 绑定账号凭证读取；仓储缺失时返回错误，让守护停止而不是空转重建。
	m.reloadCredential = func(ctx context.Context, cookieID string) (string, error) {
		if store == nil || store.Cookies == nil {
			return "", fmt.Errorf("账号 %s 缺少凭证仓储，无法重建运行实例", cookieID)
		}
		return store.Cookies.GetValue(ctx, cookieID)
	}
	// accountDisabled 绑定账号启用状态读取；仓储缺失或读取失败都按停用处理（fail-closed），
	// 避免在状态未知时反复拉起账号去刺激平台风控。
	m.accountDisabled = func(ctx context.Context, cookieID string) bool {
		if store == nil || store.Cookies == nil {
			return true
		}
		return !store.Cookies.GetStatus(ctx, cookieID)
	}
	m.supervisionSleep = waitSupervisionDelay
	return m
}

// StartAll 从 DB 加载所有启用的账号并启动。
// 已禁用的账号不启动；启动失败的账号记录错误但不影响其他账号。
// StartAll 启动All。
func (m *Manager) StartAll(ctx context.Context) error {
	if ctx == nil {
		return errors.New("启动全部账号需要生命周期 Context")
	}
	m.mu.Lock()
	m.runCtx = ctx
	m.mu.Unlock()
	// credentials 是系统启动视角下已过滤启用状态、仅含 Cookie 的最小凭证集合。
	credentials, err := m.store.Cookies.ListEnabledRuntimeCredentials(ctx)
	if err != nil {
		return fmt.Errorf("加载账号失败: %w", err)
	}
	// credential 是当前允许启动的账号及其短暂 Cookie 明文，不得离开运行时边界。
	for _, credential := range credentials {
		if err := m.Start(ctx, credential.ID, credential.Value); err != nil { // err 表示当前账号运行实例启动失败，但不阻断其他账号。
			m.logger.Error("启动账号失败", "account", credential.ID, "err", err)
		}
	}
	return nil
}

/*
StartAll 只把启用账号交给运行时 supervisor。
凭证查询由 db repository 负责解密和范围收敛。
启动失败只记录当前账号错误，继续处理其他账号。
调用方负责提供进程级生命周期 Context。
*/

// Start 启动单个账号（若已在运行则跳过；若上次实例已退出则清理后重启）。
func (m *Manager) Start(ctx context.Context, cookieID, cookieValue string) error {
	if ctx == nil {
		return errors.New("启动账号需要生命周期 Context")
	}
	m.mu.Lock()
	if m.stoppingAll {
		m.mu.Unlock()
		return fmt.Errorf("账号管理器正在停止")
	}
	// stopping 表示当前账号是否已进入删除/停止 fencing。
	if _, stopping := m.stopping[cookieID]; stopping {
		m.mu.Unlock()
		return fmt.Errorf("账号 %s 正在停止", cookieID)
	}
	if m.runCtx != nil {
		ctx = m.runCtx
	}
	if // ma、ok 用于本次流程后续判断的ma、ok
	ma, ok := m.accounts[cookieID]; ok {
		if ma.stopping {
			m.mu.Unlock()
			return fmt.Errorf("账号 %s 正在停止", cookieID)
		}
		// 已存在：若已退出则清理后重启，否则跳过。select 非阻塞，持锁安全。
		select {
		case <-ma.done:
			delete(m.accounts, cookieID)
		default:
			m.mu.Unlock()
			m.logger.Info("账号已在运行，跳过", "account", cookieID)
			return nil
		}
	}
	// acc 是本次启动构造出的账号运行实例。
	acc := m.buildAccountInstance(cookieID, cookieValue)
	// accCtx、cancel 是该实例的生命周期上下文：守护循环继承它，取消即结束守护。
	accCtx, cancel := context.WithCancel(ctx)
	// ma 是本次登记到管理器表的运行实例条目。
	ma := &managedAccount{
		cookieID: cookieID,
		acc:      acc,
		cancel:   cancel,
		done:     make(chan struct{}),
	}
	m.accounts[cookieID] = ma
	m.mu.Unlock()

	m.logger.Info("启动账号", "account", cookieID)
	go m.superviseAccount(accCtx, cookieID, ma)
	return nil
}

// buildAccountInstance 按账号当前凭证装配运行实例；Start 与守护重建共用同一装配口径，
// 保证重建出的实例与首次启动在生成器工厂、图片投递与全局预算上完全一致。
func (m *Manager) buildAccountInstance(cookieID, cookieValue string) *engine.Account {
	// replyImageDelivery 保存本次装配解析出的图片自动回复投递端口；提供者缺失或服务未就绪时为 nil。
	var replyImageDelivery engine.ReplyImageDelivery
	if m.replyImageDeliveryProvider != nil {
		replyImageDelivery = m.replyImageDeliveryProvider()
	}
	return engine.New(engine.Config{
		CookieID:  cookieID,
		CookieStr: cookieValue,
		Store:     m.store,
		Handler:   m.handler,
		Logger:    m.logger,
		// 透传账号级模型生成器工厂；未注入时为 nil，账号运行时沿用默认单次问答。
		AIGeneratorFactory: m.aiGeneratorFactory,
		// 透传图片自动回复投递端口；未注入时为 nil，账号运行时跳过含图片的回复。
		ReplyImageDelivery: replyImageDelivery,
		// 透传进程级全局日发送预算；未启用全局额度时为 nil，闸门按无全局额度降级。
		GlobalBudget: m.globalBudget,
	})
}

// superviseAccount 是单个账号实例的守护循环：运行 → 判定 → 退避 → 重建 → 再运行，
// 直到出现不重试的终止条件（上下文取消、停止 fencing、账号停用、正常收束、凭证不可用）。
// 归属：由 Start 在启动账号时创建，继承该实例的 accCtx；收束时关闭 ma.done，
// Stop/StopAllContext 通过等待 ma.done 完成 Join，因此 ma.done 只由本协程关闭。
func (m *Manager) superviseAccount(ctx context.Context, cookieID string, ma *managedAccount) {
	// state 是跨本次运行的退避进度，稳定运行后会回到初始间隔。
	state := supervisionState{}
	// attempt 是本次连续重试的序号；稳定运行过一次后归零，用于日志区分「偶发退出」与「持续失败」。
	attempt := 0
	// runErr 是最后一次运行的返回错误，收束时写入运行状态供上层展示。
	var runErr error
	defer func() {
		m.mu.Lock()
		ma.err = runErr
		m.mu.Unlock()
		close(ma.done)
		m.logger.Info("账号运行结束", "account", cookieID, "err", runErr)
	}()
	for {
		// startedAt 是本次运行起点，用于判定这次运行是否已经稳定过。
		startedAt := time.Now()
		// run 是本次运行体：外部注入优先（测试），否则取当前实例的 Run。
		run := m.runCore(ma)
		if run == nil {
			runErr = errors.New("账号运行体缺失")
		} else {
			runErr = run(ctx)
		}
		// ranFor 是本次运行实际持续时长。
		ranFor := time.Since(startedAt)
		m.mu.Lock()
		// stopping 表示本实例是否已进入停止/删除 fencing，必须锁内读取以免与 Stop 竞态。
		stopping := ma.stopping
		m.mu.Unlock()
		// decision、nextState 是本轮处置结论与下一轮退避状态。
		decision, nextState := nextSupervision(state, supervisionInput{
			CtxErr:          ctx.Err(),
			RunErr:          runErr,
			AccountDisabled: m.accountIsDisabled(ctx, cookieID),
			Stopping:        stopping,
			RanFor:          ranFor,
		})
		if !decision.Retry {
			return
		}
		state = nextState
		// 稳定运行过一次说明上一次失败只是偶发，重试序号归零，日志里的 attempt 才代表连续失败次数。
		if ranFor >= supervisionHealthyRun {
			attempt = 0
		}
		attempt++
		m.logger.Warn("账号运行结束，准备重连", "account", cookieID, "err", runErr,
			"retry_in", decision.Delay.String(), "attempt", attempt)
		if !m.sleepSupervision(ctx, decision.Delay) {
			return
		}
		if !m.rebuildAccountInstance(ctx, cookieID, ma) {
			return
		}
	}
}

// runCore 返回本轮应调用的运行体。读取运行实例必须持锁：守护会在重建时替换 ma.acc，
// 而 StopContext 与状态查询同样在锁内读取它。
func (m *Manager) runCore(ma *managedAccount) func(context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if ma.run != nil {
		return ma.run
	}
	if ma.acc == nil {
		return nil
	}
	return ma.acc.Run
}

// accountIsDisabled 判断账号是否已被管理员停用；判定函数缺失时按停用处理（fail-closed），
// 宁可让账号停下等人工确认，也不要在状态未知时反复拉起。
func (m *Manager) accountIsDisabled(ctx context.Context, cookieID string) bool {
	if m.accountDisabled == nil {
		return true
	}
	return m.accountDisabled(ctx, cookieID)
}

// sleepSupervision 按退避时长等待；等待被取消时返回 false，守护据此收束。
func (m *Manager) sleepSupervision(ctx context.Context, delay time.Duration) bool {
	if m.supervisionSleep == nil {
		return waitSupervisionDelay(ctx, delay)
	}
	return m.supervisionSleep(ctx, delay)
}

// waitSupervisionDelay 是生产用的退避等待：计时到期返回 true，上下文先到返回 false。
func waitSupervisionDelay(ctx context.Context, delay time.Duration) bool {
	// 零值或负值退避不等待计时器，直接按上下文状态给出结论。
	if delay <= 0 {
		return ctx.Err() == nil
	}
	// timer 是本次退避的计时器，到期即允许重试；提前退出时由 defer 回收。
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-timer.C:
		return ctx.Err() == nil
	case <-ctx.Done():
		return false
	}
}

// rebuildAccountInstance 用数据库中最新的 Cookie 重建运行实例并替换到 ma.acc。
// 禁止持锁做数据库 IO：先读凭证、再装配实例，最后只在锁内完成替换；
// 返回 false 表示无法重建（凭证不可读或实例已被替换），守护必须停止，避免无终止重试。
func (m *Manager) rebuildAccountInstance(ctx context.Context, cookieID string, ma *managedAccount) bool {
	if m.reloadCredential == nil {
		m.logger.Warn("账号缺少凭证读取能力，停止守护重启", "account", cookieID)
		return false
	}
	// cookieValue 是重建所需的单值 Cookie 明文，只用于构造运行实例，禁止写入日志。
	cookieValue, reloadErr := m.reloadCredential(ctx, cookieID)
	if reloadErr != nil {
		m.logger.Warn("读取最新登录凭证失败，停止守护重启", "account", cookieID, "err", reloadErr)
		return false
	}
	// acc 是按最新凭证装配出的新运行实例。
	acc := m.buildAccountInstance(cookieID, cookieValue)
	m.mu.Lock()
	// current 是管理表当前登记的条目；ok 表示该账号仍在管理表中。
	if current, ok := m.accounts[cookieID]; ok && current != ma {
		// 管理表已换成本实例之外的条目（先停后启），继续运行会造成双实例并跑。
		m.mu.Unlock()
		return false
	}
	ma.acc = acc
	m.mu.Unlock()
	return true
}

// BeginStopping 建立账号停止 fencing，阻止新的运行实例在删除流程中启动。
func (m *Manager) BeginStopping(cookieID string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	// exists 表示当前账号是否已有其他删除流程建立 fencing。
	if _, exists := m.stopping[cookieID]; exists {
		return false
	}
	m.stopping[cookieID] = struct{}{}
	return true
}

// EndStopping 释放账号停止 fencing，供删除成功或失败后的收束路径调用。
func (m *Manager) EndStopping(cookieID string) {
	m.mu.Lock()
	delete(m.stopping, cookieID)
	m.mu.Unlock()
}

// Stop 停止单个账号，并兼容不需要错误返回值的旧调用方。
func (m *Manager) Stop(cookieID string) {
	// stopCtx、stopCancel 为兼容入口创建受限关闭预算，避免无 Context 调用无限等待账号 goroutine。
	stopCtx, stopCancel := context.WithTimeout(context.Background(), legacyManagerShutdownTimeout)
	defer stopCancel()
	_ = m.StopContext(stopCtx, cookieID)
}

// StopContext 在 ctx 约束内停止单个账号；超时后保留运行实例记录，避免误报已清理。
func (m *Manager) StopContext(ctx context.Context, cookieID string) error {
	if ctx == nil {
		return errors.New("停止账号需要关闭 Context")
	}
	m.mu.Lock()
	// ma、ok 用于本次流程后续判断的ma、ok
	ma, ok := m.accounts[cookieID]
	// acc 是本次停止要作用的运行实例快照：守护可能已重建并替换 ma.acc，必须先取快照再解锁调用。
	var acc *engine.Account
	if ok {
		// stopping 标记会阻止 Start 在停止上下文超时后重新替换仍可能存活的运行实例。
		ma.stopping = true
		acc = ma.acc
	}
	m.mu.Unlock()
	if !ok {
		return nil
	}
	// err 表示账号运行时停止失败或停止等待超时。
	if err := acc.StopContext(ctx); err != nil {
		return fmt.Errorf("停止账号 %s 失败: %w", cookieID, err)
	}
	ma.cancel()
	select {
	case <-ma.done:
	case <-ctx.Done():
		return fmt.Errorf("等待账号 %s 运行协程退出失败: %w", cookieID, ctx.Err())
	}
	m.mu.Lock()
	if // current 用于本次流程后续判断的current
	current := m.accounts[cookieID]; current == ma {
		delete(m.accounts, cookieID)
	}
	m.mu.Unlock()
	m.logger.Info("账号已停止", "account", cookieID)
	return nil
}

// GetInstance 跨层获取账号运行时的消息发送句柄（供 HTTP 手动发货等操作）。
// 返回 automation.MessageSender 接口而非具体 *engine.Account，避免上层
// 直接依赖 engine 包内部类型；*engine.Account 实现该接口。
// GetInstance 读取Instance。
func (m *Manager) GetInstance(cookieID string) (automation.MessageSender, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	// ma、ok 用于本次流程后续判断的ma、ok
	ma, ok := m.accounts[cookieID]
	if !ok {
		return nil, false
	}
	return ma.acc, true
}

// Sender 实现 automation.SenderProvider，供自动化中心复用当前在线账号的 WS 发送能力。
func (m *Manager) Sender(cookieID string) (automation.MessageSender, bool) {
	return m.GetInstance(cookieID)
}

// RecoverExpiredCredential 把上层 MTOP API 确认的 Session 失效
// 统一转交给账号 Handler 的协议续期流程。调用方必须先释放账号凭证锁。
// RecoverExpiredCredential 封装RecoverExpiredCredential业务协调。
func (m *Manager) RecoverExpiredCredential(ctx context.Context, cookieID string) bool {
	if m == nil || m.handler == nil {
		return false
	}
	return m.handler.OnPasswordLoginRefresh(ctx, cookieID)
}

// RuntimeStatuses 返回所有已启动账号的实时状态快照。
func (m *Manager) RuntimeStatuses() map[string]engine.RuntimeStatus {
	m.mu.Lock()
	defer m.mu.Unlock()
	// statuses 用于本次流程后续判断的statuses
	statuses := make(map[string]engine.RuntimeStatus, len(m.accounts))
	// id、ma 表示当前遍历过程中的id、ma
	for id, ma := range m.accounts {
		// status 用于本次流程后续判断的状态
		status := ma.acc.RuntimeStatus()
		select {
		case <-ma.done:
			if status.State != engine.RuntimeAuthExpired && status.State != engine.RuntimeVerificationRequired {
				status.State = engine.RuntimeError
				status.Connected = false
				status.Message = "账号服务已退出"
				if ma.err != nil && ma.err != context.Canceled {
					status.Message = ma.err.Error()
				}
				status.UpdatedAt = time.Now()
			}
		default:
		}
		statuses[id] = status
	}
	return statuses
}

// Restart 在同一个调用方 Context 内停止旧实例、读取最新 Cookie 并启动新实例。
// 取消发生在停止前时不改变现有实例；停止后的取消会返回 ErrRestartIncomplete，调用方不得将其视为重启成功。
func (m *Manager) Restart(ctx context.Context, cookieID string) error {
	if ctx == nil {
		return fmt.Errorf("%w: 重启账号需要生命周期 Context", ErrRestartIncomplete)
	}
	// contextErr 是进入有副作用的停止阶段前检测到的取消或超时原因。
	if contextErr := ctx.Err(); contextErr != nil {
		return fmt.Errorf("%w: %w", ErrRestartIncomplete, contextErr)
	}
	// stopErr 是旧运行实例在调用方关闭预算内未能完整收束的原因。
	if stopErr := m.StopContext(ctx, cookieID); stopErr != nil {
		return fmt.Errorf("%w: 停止旧账号实例失败: %w", ErrRestartIncomplete, stopErr)
	}
	// contextErr 是旧实例已停止后、读取敏感 Cookie 前检测到的取消或超时原因。
	if contextErr := ctx.Err(); contextErr != nil {
		return fmt.Errorf("%w: %w", ErrRestartIncomplete, contextErr)
	}
	// cookieValue 是重启运行实例所需的单值 Cookie 明文，不包含登录密码或账号资料。
	cookieValue, err := m.store.Cookies.GetValue(ctx, cookieID)
	if err != nil {
		return fmt.Errorf("%w: 读取账号详情失败: %w", ErrRestartIncomplete, err)
	}
	// contextErr 是启动新实例前检测到的取消或超时原因，避免把已取消调用转换为后台实例。
	if contextErr := ctx.Err(); contextErr != nil {
		return fmt.Errorf("%w: %w", ErrRestartIncomplete, contextErr)
	}
	// startErr 是读取最新 Cookie 后无法创建新运行实例的原因。
	if startErr := m.Start(ctx, cookieID, cookieValue); startErr != nil {
		return fmt.Errorf("%w: 启动新账号实例失败: %w", ErrRestartIncomplete, startErr)
	}
	return nil
}

// StopAll 停止所有运行中的账号，用于进程优雅退出，并兼容旧调用方。
// 先在锁内收集 cookieID 列表再解锁逐个停，避免持锁等待 goroutine 退出。
// StopAll 停止All。
func (m *Manager) StopAll() {
	// stopCtx、stopCancel 为兼容入口创建受限关闭预算，避免进程退出时无限等待账号 worker。
	stopCtx, stopCancel := context.WithTimeout(context.Background(), legacyManagerShutdownTimeout)
	defer stopCancel()
	_ = m.StopAllContext(stopCtx)
}

// StopAllContext 在同一个关闭上下文内停止所有账号，遇到超时立即返回并保留未完成实例。
func (m *Manager) StopAllContext(ctx context.Context) error {
	if ctx == nil {
		return errors.New("停止全部账号需要关闭 Context")
	}
	m.mu.Lock()
	// stoppingAll 在收集账号前建立全局 fencing，防止并发 Start 把新实例遗漏在本次关闭之外。
	m.stoppingAll = true
	// ids 用于本次流程后续判断的ids
	ids := make([]string, 0, len(m.accounts))
	// id 表示当前遍历过程中的标识
	for id := range m.accounts {
		ids = append(ids, id)
	}
	m.mu.Unlock()
	// id 表示当前遍历过程中的标识
	for _, id := range ids {
		// err 表示当前账号停止失败或关闭上下文已到期。
		if err := m.StopContext(ctx, id); err != nil {
			return err
		}
	}
	m.mu.Lock()
	// stoppingAll 仅在所有已登记实例收束后解除；超时返回时保留 fencing，供下一次 StopAllContext 重试。
	if len(m.accounts) == 0 {
		m.stoppingAll = false
	}
	m.mu.Unlock()
	return nil
}
