// ops_skills.go 定义运营端内置动线：销量预测、铺货架、卡密维护、发货模板、
// 自动化规则与客服口径优化。
//
// 动线的 Capabilities 列的是真实工具名（MCP 传输层同构名）。写操作在运营侧
// 只以 propose_ 前缀出现，由管理员确认后执行；动线只声明它需要哪些能力，
// 不改变确认机制。L1 摘要不得出现裸写工具名，避免模型误以为可直接调用。
package skill

// OpsSkills 返回运营端内置动线。
func OpsSkills() []Skill {
	return []Skill{
		{
			Name:        "ops.sales-forecast",
			Description: "销量与趋势：按账号或时间窗统计销量、收益与订单结构，用于铺货与备货判断",
			Procedure:   "1. 先用 analytics_dashboard 看整体计数，再用 analytics_orders 按时间窗聚合收益与状态分布；2. 需要明细时用 analytics_valid_orders 分页核对；3. 结合 item_list 判断在售结构与库存；4. 结论要说明统计口径与时间窗，不得把样本当全量。",
			Capabilities: []string{
				"analytics_dashboard", "analytics_orders", "analytics_valid_orders",
				"item_list", "order_list",
			},
			ConfirmPolicy: ConfirmNone,
		},
		{
			Name:        "ops.shelf",
			Description: "铺货架：批量预览、创建与启动商品发布，或发布单个商品",
			Procedure:   "1. 先用 item_batch_preview 校验行数据与类目，确认无阻断项；2. 用 item_batch_create 落库批次；3. 用 item_batch_start 启动发布并记录 batch_id；4. 单件发布走 item_publish_single；5. 发布是平台触达类写操作，必须经管理员确认后才执行，不得声称已上线。",
			Capabilities: []string{
				"item_batch_preview", "item_batch_create", "item_batch_start",
				"item_batch_get", "item_publish_single", "item_list",
			},
			ConfirmPolicy: ConfirmPropose,
		},
		{
			Name:        "ops.card-stock",
			Description: "卡密维护：查看卡券组、补充库存卡密或调整发货内容",
			Procedure:   "1. 先用 card_list 找到目标卡券组并确认类型（text/data/api/image）；2. data 组补充库存用 card_append_data，每行一条卡密；3. 修改发货话术或配置用 card_update；4. 新建卡券组用 card_create；5. 库存正文属敏感内容，结果只回报数量，不得回显卡密明文。",
			Capabilities: []string{
				"card_list", "card_get", "card_create", "card_update", "card_append_data",
			},
			ConfirmPolicy: ConfirmPropose,
		},
		{
			Name:        "ops.delivery-template",
			Description: "发货模板：查看、新建或调整发货模板内容与绑定",
			Procedure:   "1. 先用 template_list 找到目标模板；2. 需要核对内容用 template_get；3. 新建用 template_create，调整用 template_update；4. 模板会被自动化规则引用，停用或改内容前先确认引用关系，避免断链。",
			Capabilities: []string{
				"template_list", "template_get", "template_create", "template_update",
			},
			ConfirmPolicy: ConfirmPropose,
		},
		{
			Name:        "ops.automation-rule",
			Description: "自动化规则：查看规则、预览命中效果、创建或更新发货规则",
			Procedure:   "1. 先用 rule_list 看现有规则，rule_preview 做 dry-run 预览；2. 新增用 rule_create，调整用 rule_update，动作字段按预览结果填写；3. 规则的删除只能由管理员在 Web 端完成，不要尝试提议删除；4. 预览通过不等于已生效，规则启停与触发仍需管理员确认。",
			Capabilities: []string{
				"rule_list", "rule_preview", "rule_create", "rule_update",
			},
			ConfirmPolicy: ConfirmPropose,
		},
		{
			Name:        "ops.customer-agent-tuning",
			Description: "客服口径优化：基于真实会话信号定位缺口，提出知识与话术调整建议",
			Procedure:   "1. 先用 list_conversation_signals 按信号优先级找待优化会话，get_ai_quality_metrics 看趋势；2. 用 get_conversation_detail 读单会话全文，区分 AI 与人工回复；3. 用 list_knowledge_entries 与 search_knowledge 核对现有口径；4. 缺知识时提议新增条目，缺话术时提议调整 AI 配置；5. 提议只生成草稿，需管理员确认后生效，不得声称已生效。",
			Capabilities: []string{
				"list_conversation_signals", "get_ai_quality_metrics", "get_conversation_detail",
				"list_knowledge_entries", "search_knowledge", "ai_reply_get", "ai_reply_set",
			},
			ConfirmPolicy: ConfirmPropose,
		},
	}
}
