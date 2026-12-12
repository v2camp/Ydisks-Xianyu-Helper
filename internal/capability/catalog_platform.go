package capability

// 平台能力名常量。
//
// 命名与各传输层对外暴露的名称保持一致，使「同一个动作」在 MCP 工具、客服 Agent 工具集
// 与运营 Agent 命令之间可直接对应，避免同一动作出现多个名字后策略无法统一。
//
// 客服可读能力（order_*/item_*）沿用 MCP 既有工具名；
// 运营命令能力（ops_*）是 QQ 通道特有的汇总视图，不对应 MCP 工具。
const (
	// CapOrderList 是分页查询归属账号订单列表的只读能力。
	CapOrderList = "order_list"
	// CapOrderGet 是读取单个归属订单详情的只读能力。
	CapOrderGet = "order_get"
	// CapItemList 是分页查询归属账号商品列表的只读能力。
	CapItemList = "item_list"
	// CapItemGet 是读取单个归属商品详情的只读能力。
	CapItemGet = "item_get"
	// CapOpsSalesSnapshot 是运营用的当日销量汇总能力，跨账号。
	CapOpsSalesSnapshot = "ops_sales_snapshot"
	// CapOpsHealthSnapshot 是运营用的系统健康快照能力，跨账号。
	CapOpsHealthSnapshot = "ops_health_snapshot"
	// CapOpsChatDigest 是运营用的近期会话摘要能力，跨账号。
	CapOpsChatDigest = "ops_chat_digest"
	// CapRuleList 是分页查询自动化规则的只读能力。
	// 运营 Agent 需要先读规则才能决定新增还是更新，因此必须与写规则能力一并登记。
	CapRuleList = "rule_list"
	// CapRulePreview 是预览规则命中效果的只读能力。
	CapRulePreview = "rule_preview"
	// CapRuleCreate 是新增自动化规则的写能力，运营 Web 经确认后放行。
	CapRuleCreate = "rule_create"
	// CapRuleUpdate 是更新自动化规则的写能力，运营 Web 经确认后放行。
	CapRuleUpdate = "rule_update"
	// CapSkillLoad 是加载动线 L2 流程正文的只读能力，供内部 Agent 渐进式披露使用。
	// 它只返回流程文本，不授予任何能力；正文提到的能力调用时仍受档位约束。
	CapSkillLoad = "skill_load"
	// CapQuote 是查询商品可报价区间的只读能力，标准档及以上可用。
	CapQuote = "quote_price"
	// CapAdjustPrice 是提交报价的能力，高级档可用；它只产出可执行报价，
	// 最终是否应用到订单仍由 AutoAdjustPriceEnabled 与生成后价格守卫共同决定。
	CapAdjustPrice = "adjust_price"
)

// PlatformCatalog 返回平台内置能力目录。
//
// 目录只登记平台确实提供的能力，声明处即危险等级的唯一来源：
// 消费方只能按名引用，不能自行声明或放宽等级。
//
// 本期登记运营 Web 使用的只读与写能力；写、账号与不可逆能力 MinPreset 留空，
// 表示客服 Agent 在任何档位下都不可调用，仅运营 Web 经确认后放行。
//
// 客服可读能力的 MinPreset 取只读档，意味着客服 Agent 在只读档即可使用；
// 运营命令能力的 MinPreset 留空，表示客服 Agent 在任何档位下都不可调用（它们是跨账号汇总视图）。
//
// 目录构造失败只在声明自相矛盾时发生（如高危能力却声明了客服档位），属编程错误，
// 调用方必须显式处理而不应静默忽略。
func PlatformCatalog() (*Catalog, error) {
	return NewCatalog(
		Spec{Name: CapOrderList, Risk: RiskRead, Scope: ScopeAccount, MinPreset: PresetReadonly},
		Spec{Name: CapOrderGet, Risk: RiskRead, Scope: ScopeAccount, MinPreset: PresetReadonly},
		Spec{Name: CapItemList, Risk: RiskRead, Scope: ScopeAccount, MinPreset: PresetReadonly},
		Spec{Name: CapItemGet, Risk: RiskRead, Scope: ScopeAccount, MinPreset: PresetReadonly},
		Spec{Name: CapOpsSalesSnapshot, Risk: RiskRead, Scope: ScopeGlobal},
		Spec{Name: CapOpsHealthSnapshot, Risk: RiskRead, Scope: ScopeGlobal},
		Spec{Name: CapOpsChatDigest, Risk: RiskRead, Scope: ScopeGlobal},
		Spec{Name: "account_list", Risk: RiskRead, Scope: ScopeGlobal},
		Spec{Name: "account_get", Risk: RiskRead, Scope: ScopeGlobal},
		Spec{Name: "account_runtime_status", Risk: RiskRead, Scope: ScopeGlobal},
		Spec{Name: "analytics_dashboard", Risk: RiskRead, Scope: ScopeGlobal},
		Spec{Name: "analytics_orders", Risk: RiskRead, Scope: ScopeGlobal},
		Spec{Name: "analytics_valid_orders", Risk: RiskRead, Scope: ScopeGlobal},
		Spec{Name: "ai_reply_list", Risk: RiskRead, Scope: ScopeGlobal},
		Spec{Name: "ai_reply_get", Risk: RiskRead, Scope: ScopeGlobal},
		Spec{Name: "issue_list", Risk: RiskRead, Scope: ScopeGlobal},
		Spec{Name: "item_publish_single", Risk: RiskWrite, Scope: ScopeGlobal},
		Spec{Name: "item_update", Risk: RiskWrite, Scope: ScopeGlobal},
		Spec{Name: "item_delete", Risk: RiskDestructive, Scope: ScopeGlobal},
		Spec{Name: "ai_reply_set", Risk: RiskWrite, Scope: ScopeGlobal},
		Spec{Name: CapRuleList, Risk: RiskRead, Scope: ScopeGlobal},
		Spec{Name: CapRulePreview, Risk: RiskRead, Scope: ScopeGlobal},
		Spec{Name: CapRuleCreate, Risk: RiskWrite, Scope: ScopeGlobal},
		Spec{Name: CapRuleUpdate, Risk: RiskWrite, Scope: ScopeGlobal},
		// 动线加载对所有档位开放：它只提供流程知识，不构成任何越权。
		Spec{Name: CapSkillLoad, Risk: RiskRead, Scope: ScopeGlobal, MinPreset: PresetReadonly},
		// 报价只生成承诺、不改数据，标准档即可；改价会引发订单金额变化，仅高级档可用。
		Spec{Name: CapQuote, Risk: RiskQuote, Scope: ScopeAccount, MinPreset: PresetStandard},
		Spec{Name: CapAdjustPrice, Risk: RiskWrite, Scope: ScopeAccount, MinPreset: PresetAdvanced},
		Spec{Name: "account_set_status", Risk: RiskWrite, Scope: ScopeGlobal},
		Spec{Name: "account_set_pause", Risk: RiskWrite, Scope: ScopeGlobal},
		Spec{Name: "account_restart", Risk: RiskAccount, Scope: ScopeGlobal},
		Spec{Name: "account_refresh_profile", Risk: RiskAccount, Scope: ScopeGlobal},
	)
}
