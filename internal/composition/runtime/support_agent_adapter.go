// support_agent_adapter.go 把客服 Agent 运行时接到账号回复链路上。
//
// 组合层在这里只做三件事：把应用服务投影为 Agent 的工具端口、把账号级配置投影为 Agent 的
// 会话配置、把适配器包装成 engine 的账号级生成器。能力放行判定不在这里——它只由
// capability.Evaluate 决定，本文件既不放大也不缩小权限。

package runtime

import (
	"context"
	"fmt"
	"log/slog"
	"sync"

	"xianyu-go/internal/agent"
	"xianyu-go/internal/capability"
	composition "xianyu-go/internal/composition"
	"xianyu-go/internal/db"
	"xianyu-go/internal/engine"
	"xianyu-go/internal/skill"
)

// supportSkillOnce 保证客服动线注册表只构造一次。
var supportSkillOnce sync.Once

// supportSkillRegistry 是客服工具层与可见性裁剪共用的动线注册表；nil 表示构造失败。
var supportSkillRegistry *skill.Catalog

// supportSkillCatalog 返回客服内置动线注册表，构造失败时返回 nil。
// 目录与动线都是代码常量，构造一次即可复用；失败属编程错误，调用方按不含动线降级。
func supportSkillCatalog() *skill.Catalog {
	supportSkillOnce.Do(func() {
		// platform、platformErr 是平台能力目录与构造失败原因。
		platform, platformErr := capability.PlatformCatalog()
		if platformErr != nil {
			return
		}
		// catalog、catalogErr 是客服动线注册表与构造失败原因。
		catalog, catalogErr := skill.NewCatalog(platform, skill.SupportSkills()...)
		if catalogErr != nil {
			return
		}
		supportSkillRegistry = catalog
	})
	return supportSkillRegistry
}

// visibleSupportSkillNames 返回当前档位可见的客服动线名。
//
// 可见性取动线引用能力的最高最低档位：动线正文会指引模型调用这些能力，
// 档位用不了的能力不应出现在提示词摘要里。实际调用仍由 capability.Evaluate 放行，
// 本函数只决定 L1/L2 是否披露，不构成权限判定。
func visibleSupportSkillNames(preset capability.Preset) []string {
	// skills 是共享客服动线注册表；不可用时无可见动线。
	skills := supportSkillCatalog()
	if skills == nil {
		return nil
	}
	// platform、platformErr 是能力目录与构造失败原因。
	platform, platformErr := capability.PlatformCatalog()
	if platformErr != nil {
		return nil
	}
	// names 是当前档位可见的动线名。
	names := make([]string, 0, len(skills.Summaries()))
	for _, summary := range skills.Summaries() { // summary 是当前动线摘要。
		// required 是该动线要求的最低档位；ok 表示其引用的能力都对客服可用。
		required, ok := supportSkillRequiredPreset(platform, skills, summary.Name)
		if !ok || !preset.Allows(required) {
			continue
		}
		names = append(names, summary.Name)
	}
	return names
}

// supportSkillRequiredPreset 返回动线引用能力的最高最低档位。
// 任一能力未登记或对客服不可用（MinPreset 为空）时返回 false，该动线不披露。
func supportSkillRequiredPreset(platform *capability.Catalog, skills *skill.Catalog, name string) (capability.Preset, bool) {
	// required 是当前累计的最低档位要求，从只读档起步。
	required := capability.PresetReadonly
	for _, capName := range skills.Capabilities(name) { // capName 是动线引用的能力名。
		// spec、ok 是能力声明与登记标志。
		spec, ok := platform.Lookup(capName)
		if !ok || !spec.SupportAvailable() {
			return "", false
		}
		if !required.Allows(spec.MinPreset) {
			required = spec.MinPreset
		}
	}
	return required, true
}

// supportAgentSessions 按账号解析客服 Agent 的生效配置。
type supportAgentSessions struct {
	// ports 返回已完成装配的只读应用服务快照；装配未完成时返回零值。
	ports func() composition.TransportPorts
	// ownerOf 按账号标识解析归属租户；账号不存在时返回错误。
	ownerOf func(ctx context.Context, cookieID string) (int64, error)
}

// 编译期断言：配置解析端口必须满足 Agent 运行时定义的会话解析契约。
var _ agent.SessionResolver = (*supportAgentSessions)(nil)

// ResolveSession 解析账号当前生效的档位与作用域。
//
// 第二个返回值恒为 true：客服 Agent 的运行与否已归并到统一 AI 开关（全局总闸与账号级
// 显式开关取与），由回复链路的准入阶段决定，本端口不再持有一个独立开关。保留该返回值
// 是为了不动 SessionResolver 的端口形状——改为两返回值会波及全部实现与测试替身，
// 而「组合层恒 true」已经表达同一结论。
//
// 只有「账号归属不可解析」与「配置读取失败」两类硬失败返回错误；接口未装配时返回零值
// 会话并让 enabled 为 false（没有任何配置可解析，调用方按未启用处理）。
func (s *supportAgentSessions) ResolveSession(ctx context.Context, cookieID string) (agent.Session, bool, error) {
	if s == nil || s.ports == nil || s.ownerOf == nil {
		return agent.Session{}, false, nil
	}
	// configs 是客服 Agent 配置应用服务；未装配时视为该环境不提供客服 Agent 配置。
	configs := s.ports().AgentSupport
	if configs == nil {
		return agent.Session{}, false, nil
	}
	// userID、ownerErr 是账号归属租户及其解析失败原因。
	userID, ownerErr := s.ownerOf(ctx, cookieID)
	if ownerErr != nil {
		return agent.Session{}, false, fmt.Errorf("解析账号 %s 归属失败: %w", cookieID, ownerErr)
	}
	// effective、configErr 是该账号最终生效的配置及其读取失败原因；档位已由应用层按
	// 「账号覆盖 → 租户默认 → 只读档」解析完毕，这里不再重复收敛。
	effective, configErr := configs.AccountConfig(ctx, userID, cookieID)
	if configErr != nil {
		return agent.Session{}, false, fmt.Errorf("读取账号 %s 客服 Agent 配置失败: %w", cookieID, configErr)
	}
	// session 是本账号运行 Agent 时的作用域、档位与可见动线来源。
	session := agent.Session{
		UserID: userID, CookieID: cookieID, Preset: effective.Preset,
		VisibleSkillNames: visibleSupportSkillNames(effective.Preset),
	}
	return session, true, nil
}

// buildSupportAgentFactory 装配账号级客服 Agent 生成器工厂。
//
// services 延迟读取已完成装配的应用服务集合：工厂只在账号启动时才被调用，读到它时组合早已结束。
// 返回 nil 表示依赖不完整，engine 对全部账号沿用默认单次问答。
func buildSupportAgentFactory(store *db.Store, services func() *composition.Services, logger *slog.Logger) engine.AIGeneratorFactory {
	// ports 延迟读取已完成装配的只读应用服务快照；集合未就绪时返回零值。
	ports := func() composition.TransportPorts {
		if services == nil {
			return composition.TransportPorts{}
		}
		return services().TransportPorts()
	}
	// lifecycleContext 延迟读取应用生命周期 Context；未就绪时返回 nil，工具层据此判定不可用。
	lifecycleContext := func() context.Context {
		if services == nil {
			return nil
		}
		return services().LifecycleContext()
	}
	// ownerOf 按账号标识解析归属租户；凭证仓储缺失时保持 nil，解析端口整体不可用。
	var ownerOf func(ctx context.Context, cookieID string) (int64, error)
	if store != nil && store.Cookies != nil {
		ownerOf = store.Cookies.GetOwnerID
	}
	return newSupportAgentFactory(newSupportAgentSessions(ports, ownerOf), ports, lifecycleContext, store, logger)
}

// newSupportAgentSessions 构造账号级配置解析端口；任一依赖缺失时返回未包装的 nil。
// 返回接口类型而不是具体指针，使调用方的 `== nil` 判空语义成立。
func newSupportAgentSessions(ports func() composition.TransportPorts, ownerOf func(ctx context.Context, cookieID string) (int64, error)) agent.SessionResolver {
	if ports == nil || ownerOf == nil {
		return nil
	}
	return &supportAgentSessions{ports: ports, ownerOf: ownerOf}
}

// newSupportAgentFactory 装配客服 Agent 的账号级模型生成器工厂。
//
// ports 与 lifecycleContext 由工厂在账号启动时才读取，因此可以在应用服务装配完成前创建：
// 账号运行时由生命周期协调器启动，读到它们时组合早已结束。
//
// 返回 nil 表示依赖不完整，engine 对全部账号沿用默认单次问答。客服 Agent 是可选增强，
// 缺依赖时少一个能力可用即可，不能让整条回复链路启动失败。
func newSupportAgentFactory(
	sessions agent.SessionResolver,
	ports func() composition.TransportPorts,
	lifecycleContext func() context.Context,
	store *db.Store,
	logger *slog.Logger,
) engine.AIGeneratorFactory {
	if sessions == nil || ports == nil || lifecycleContext == nil {
		return nil
	}
	if logger == nil {
		logger = slog.Default()
	}
	return func(cookieID string) engine.AIGenerator {
		// loop 是本账号使用的工具回合循环；工具层依赖缺失时保持 nil，本账号不启用 Agent。
		loop := newSupportAgentLoop(ports, lifecycleContext, store, logger)
		if loop == nil {
			logger.Warn("客服 Agent 工具层未装配，账号沿用单次问答", "account", cookieID)
			return nil
		}
		// replier、replierErr 分别是账号级生成器适配器与其构造失败原因。
		replier, replierErr := agent.NewReplier(agent.ReplierConfig{
			Loop: loop, Sessions: sessions, CookieID: cookieID, Logger: logger,
		})
		if replierErr != nil {
			logger.Error("构造客服 Agent 生成器失败，账号沿用单次问答", "account", cookieID, "err", replierErr)
			return nil
		}
		return replier
	}
}

// newSupportAgentLoop 构造工具回合循环；能力目录或任一工具端口缺失时返回 nil。
//
// 每次账号启动都会重新构造一次：循环本身无状态（作用域由 Session 逐次传入），
// 重建的成本是几个结构体分配，换取的是不必在工厂里维护共享状态。
func newSupportAgentLoop(ports func() composition.TransportPorts, lifecycleContext func() context.Context, store *db.Store, logger *slog.Logger) *agent.Loop {
	// catalog、catalogErr 分别是平台能力目录与其构造失败原因；目录是代码常量，失败属编程错误。
	catalog, catalogErr := capability.PlatformCatalog()
	if catalogErr != nil {
		logger.Error("构造平台能力目录失败，客服 Agent 不可用", "err", catalogErr)
		return nil
	}
	// snapshot 是已完成装配的只读应用服务快照。
	snapshot := ports()
	// orders、items 是工具层所需的只读用例端口；任一缺失即视为工具层未装配。
	orders, items := newOrderPorts(snapshot, lifecycleContext), newItemPorts(snapshot)
	if orders == nil || items == nil {
		return nil
	}
	// guards 是商品维度底价查询端口；客服改价工具与生成后守卫共用同一口径。
	guards := newSupportPriceGuard(store, logger)
	// skills 是客服内置动线注册表；构造失败时降级为不含动线加载，不阻断回复。
	skills := supportSkillCatalog()
	if skills == nil {
		logger.Error("客服动线注册表不可用，本次不提供动线加载")
	}
	return agent.NewLoop(agent.NewDefaultModelClient(), agent.NewTools(catalog, orders, items, guards, skills), agent.Budget{}, logger)
}

// supportPriceGuard 用 engine 的底价口径回答商品维度下限。
//
// 每次查询按需构造一个轻量 replier：它只读商品与账号配置，不持有凭证、不调用模型，
// 因此不引入并发或缓存一致性问题。engine 是底价算法的唯一实现处，本适配器不重算。
type supportPriceGuard struct {
	// store 提供商品与账号配置读取；nil 时查询返回错误。
	store *db.Store
	// logger 是脱敏日志器。
	logger *slog.Logger
}

// 编译期断言：底价端口必须满足 Agent 运行时定义的契约。
var _ agent.PriceGuard = (*supportPriceGuard)(nil)

// newSupportPriceGuard 构造底价查询端口；store 缺失时返回 nil，工具调用会报依赖缺失。
func newSupportPriceGuard(store *db.Store, logger *slog.Logger) agent.PriceGuard {
	if store == nil {
		return nil
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &supportPriceGuard{store: store, logger: logger}
}

// FloorCents 返回指定账号下某商品允许的最低成交价（分）；0 表示不可报价。
func (g *supportPriceGuard) FloorCents(ctx context.Context, cookieID, itemID string) (int64, error) {
	if g == nil || g.store == nil {
		return 0, fmt.Errorf("底价查询依赖未装配")
	}
	// replier 是按账号构造的只读底价视图；不参与回复生成。
	replier := engine.NewAIReplier(cookieID, g.store, g.logger)
	return replier.QuoteFloorCents(ctx, itemID), nil
}
