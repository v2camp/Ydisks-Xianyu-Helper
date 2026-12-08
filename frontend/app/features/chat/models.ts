// models 保存本 feature adapter 输出的 UI 模型；这些模型不直接代表 HTTP DTO。
/** 由当前 feature adapter 归一后的 AccountDetail UI 模型；不直接暴露 HTTP DTO。 */
export interface AccountDetail {
  /** 闲鱼账号稳定标识。 */
  id: string;
  /** 账号是否已配置平台凭证；摘要接口只返回状态，不返回 Cookie 明文。 */
  cookie_configured?: boolean;
  /** 账号是否允许运行。 */
  enabled: boolean;
  /** 是否自动确认订单。 */
  auto_confirm: boolean;
  /** 用户为账号设置的备注。 */
  remark?: string;
  /** 自动回复暂停时长，单位为分钟。 */
  pause_duration?: number;
  /** 暂停结束时间的 Unix 秒。 */
  paused_until?: number;
  /** 当前是否处于暂停状态。 */
  paused?: boolean;
  // 登录信息
  /** 用于密码登录的闲鱼用户名。 */
  username?: string;
  /** 是否已保存密码登录秘密；摘要接口只返回状态，不返回密码明文。 */
  login_password_configured?: boolean;
  /** 是否在密码登录时显示浏览器。 */
  show_browser?: boolean;
  // Frontend helpers
  /** 平台账号昵称。 */
  nickname?: string;
  /** 平台账号头像地址。 */
  avatar_url?: string;
  /** 资料刷新失败时的说明。 */
  profile_error?: string;
  /** 当前账号运行状态。 */
  runtime_state?: 'starting' | 'connecting' | 'online' | 'reconnecting' | 'auth_expired' | 'verification_required' | 'runtime_conflict' | 'error' | 'stopped' | 'disabled';
  /** 当前运行状态的用户可见说明。 */
  runtime_message?: string;
  /** 当前运行实例是否已连接。 */
  runtime_connected?: boolean;
  /** 运行状态快照的更新时间。 */
  runtime_updated_at?: string;
  // AI设置
  /** 是否启用账号 AI 回复。 */
  ai_enabled?: boolean;
  /** 允许的最大折扣比例。 */
  max_discount_percent?: number;
  /** 允许的最大折扣金额。 */
  max_discount_amount?: number;
  /** 允许的最大砍价轮次。 */
  max_bargain_rounds?: number;
  /** 账号自定义提示词。 */
  custom_prompts?: string;
	// 账号级计划任务
	/** 是否启用自动评价。 */
	auto_rate_enabled?: boolean;
	/** 自动评价使用的文案。 */
	rate_content?: string;
	/** 是否启用每日擦亮。 */
	auto_polish_enabled?: boolean;
	/** 每日擦亮执行时间。 */
	polish_time?: string;
	/** 最近一次自动评价扫描时间。 */
	last_rate_scan_at?: number;
	/** 最近一次擦亮日期。 */
	last_polish_date?: string;
	/** 最近一次擦亮时间。 */
	last_polish_at?: number;
}

/** 由当前 feature adapter 归一后的 ChatSession UI 模型；不直接暴露 HTTP DTO。 */
export interface ChatSession {
	/** 账号稳定标识。 */
	account_id: string;
	/** 会话稳定标识。 */
	chat_id: string;
	/** 当前账号之外的会话对端平台标识。 */
	peer_user_id: string;
	/** 会话对端昵称。 */
	peer_name: string;
	/** 会话对端头像地址。 */
	peer_avatar_url?: string;
	/** 当前账号在角色商品中的身份；旧会话尚未识别时为 unknown。 */
	account_role?: 'seller' | 'buyer' | 'unknown';
	/** 已确认的买家平台标识。 */
	buyer_user_id?: string;
	/** 已确认的卖家平台标识。 */
	seller_user_id?: string;
	/** 角色结论绑定的商品标识。 */
	role_item_id?: string;
	/** 角色结论的非敏感证据来源。 */
	role_source?: string;
	/** 会话关联商品标识。 */
	item_id?: string;
	/** 会话关联商品标题。 */
	item_title?: string;
	/** 会话关联商品主图的公开地址。 */
	item_image_url?: string;
	/** 最近一条消息内容。 */
	last_message: string;
	/** 最近一条消息的 Unix 秒时间戳。 */
	last_message_at: number;
	/** 未读消息数量。 */
	unread_count: number;
	/** 会话级 AI 暂停截止：0=未暂停，-1=一直暂停，正数=Unix 秒；旧响应缺失按未暂停处理。 */
	ai_paused_until?: number;
	/** 会话内 AI 自动回复条数；旧响应缺失按 0 处理。 */
	ai_reply_count?: number;
}

/** 由当前 feature adapter 归一后的 ChatMessage UI 模型；不直接暴露 HTTP DTO。 */
export interface ChatMessage {
	/** 消息数据库主键。 */
	id: number;
	/** 消息所属账号标识。 */
	account_id: string;
	/** 消息所属会话标识。 */
	chat_id: string;
	/** 平台消息去重键。 */
	message_key: string;
	/** 消息方向。 */
	direction: 'incoming' | 'outgoing';
	/** 发送者平台标识。 */
	sender_id: string;
	/** 发送者名称。 */
	sender_name: string;
	/** 消息类型；item 表示规范 JSON 商品卡片，system 表示平台通知或交易卡片。 */
	message_type: 'text' | 'image' | 'video' | 'audio' | 'item' | 'system';
	/** 消息正文或媒体地址。 */
	content: string;
	/** 语音消息的秒级时长；非语音或平台未提供时省略。 */
	media_duration?: number;
	/** 消息来源；旧响应缺失时按未标注处理。 */
	source?: 'manual' | 'ai' | 'keyword' | 'plugin' | 'api' | 'default' | 'unknown';
	/** 消息发送状态。 */
	status: 'received' | 'sending' | 'sent' | 'failed' | 'uncertain';
	/** 平台已读状态；旧消息可能没有该字段。 */
	read_status?: number;
	/** 平台确认已读的 Unix 秒时间戳；未确认时省略。 */
	read_at?: number;
	/** 消息发送时间的 Unix 秒。 */
	sent_at: number;
}

/** 由 chat feature adapter 归一化的个人会话商品快照。 */
export interface ChatItem {
	/** 闲鱼商品稳定标识。 */
	item_id: string;
	/** 商品标题。 */
	title: string;
	/** 商品主图的 HTTP(S) 地址。 */
	image_url: string;
	/** 不含货币符号的平台价格文本。 */
	price: string;
	/** 只用于选择列表的可选商品摘要。 */
	description?: string;
}

/** 聊天商品分页的 feature UI 模型。 */
export interface ChatItemPage {
	/** 当前页商品。 */
	items: ChatItem[];
	/** 从 1 开始的当前页码。 */
	page: number;
	/** 是否还有下一页。 */
	has_more: boolean;
}

/** 由当前 feature adapter 归一后的账号级快捷回复 UI 模型；不直接暴露 HTTP DTO。 */
export interface ChatQuickReply {
  /** 快捷回复稳定标识，用于 React 列表和删除请求。 */
  id: number;
  /** 快捷回复所属的闲鱼账号标识。 */
  account_id: string;
  /** 用户点击发送时提交到当前会话的文本模板。 */
  content: string;
  /** 快捷回复创建的 Unix 秒时间戳。 */
  created_at: number;
}

/** 由当前 feature adapter 归一后的买家备注 UI 模型；备注按账号与买家 ID 隔离。 */
export interface ChatBuyerNote {
  /** 备注所属的闲鱼账号标识。 */
  account_id: string;
  /** 备注所属的稳定平台买家标识。 */
  buyer_id: string;
  /** 完整备注正文；空字符串表示尚未填写。 */
  content: string;
  /** 最近保存的 Unix 秒时间戳；空备注保持零值。 */
  updated_at: number;
}

/** 简单资源创建接口的数值主键响应。 */
/** 由当前 feature adapter 归一后的 MutationIDResponse UI 模型；不直接暴露 HTTP DTO。 */
export interface MutationIDResponse {
  /** 资源创建是否完成。 */
  success: boolean;
  /** 新资源数值主键。 */
  id: number;
}

/** 简单变更接口的统一成功响应。 */
/** 由当前 feature adapter 归一后的 OperationResponse UI 模型；不直接暴露 HTTP DTO。 */
export interface OperationResponse {
  /** 操作是否完成。 */
  success: boolean;
  /** 可选的操作说明。 */
  message?: string;
  /** 操作完成后是否需要重新登录。 */
  requires_relogin?: boolean;
}

/** 一条 AI 归因记录；decision 与 generation 共用结构，未适用字段为零值。 */
export interface AIDiagnosisRecord {
	/** kind 区分决策记录与生成记录。 */
	kind: 'decision' | 'generation';
	/** reason 是决策原因码；生成记录为空。 */
	reason: string;
	/** takeover 表示该轮是否由 AI 接管。 */
	takeover: boolean;
	/** message_preview 是买家消息的截断预览。 */
	message_preview: string;
	/** reply_preview 是 AI 回复的截断预览。 */
	reply_preview: string;
	/** answer_source 是答案来源。 */
	answer_source: string;
	/** guarded 表示回复被生成后守卫改写。 */
	guarded: boolean;
	/** guard_reason 是守卫改写原因。 */
	guard_reason: string;
	/** grounding_source 是事实来源维度。 */
	grounding_source: string;
	/** model 是实际调用的模型名。 */
	model: string;
	/** latency_ms 是生成耗时毫秒。 */
	latency_ms: number;
	/** created_at 是记录创建时间的 Unix 秒。 */
	created_at: number;
}

/** 会话级 AI 诊断结论。 */
export interface AIDiagnosis {
	/** state 是三态结论。 */
	state: 'taken' | 'rejected' | 'no-decision-trace' | 'no-item';
	/** reason 是结论对应的原因码；空串表示没有任何归因记录。 */
	reason: string;
	/** item_id 是会话关联商品标识；空值即会话未关联商品。 */
	item_id: string;
	/** role_source 是会话角色结论的证据来源。 */
	role_source: string;
	/** retention_days 是归因表保留天数。 */
	retention_days: number;
	/** decisions 是最近的接管决策记录。 */
	decisions: AIDiagnosisRecord[];
	/** generations 是最近的生成记录。 */
	generations: AIDiagnosisRecord[];
}

/** 会话级 AI 控制命令；由特性适配器转成请求体。 */
export interface AIControlCommand {
	/** accountId 是会话所属账号标识。 */
	accountId: string;
	/** chatId 是平台聊天会话标识。 */
	chatId: string;
	/** paused 为真表示暂停，为假表示恢复。 */
	paused: boolean;
	/** durationMinutes 是暂停时长：负数=一直暂停，0=默认 120 分钟，正数=分钟数。 */
	durationMinutes?: number;
}

/** 试跑结果：判定链、模型原稿与守卫后文本；只读，不投递。 */
export interface AISimulateResult {
	/** takeover 表示该消息是否会被 AI 接管。 */
	takeover: boolean;
	/** hit_intents 是命中的意图名。 */
	hit_intents: string[];
	/** intent 是意图标签。 */
	intent: string;
	/** model 是实际调用的模型名。 */
	model: string;
	/** system_prompt 是按生产链路拼装的系统提示全文。 */
	system_prompt: string;
	/** reply 是模型原稿。 */
	reply: string;
	/** guarded_reply 是过守卫后的文本。 */
	guarded_reply: string;
	/** guard_reason 是守卫改写原因。 */
	guard_reason: string;
	/** guard_hit 表示回复被守卫改写。 */
	guard_hit: boolean;
	/** latency_ms 是模型调用耗时毫秒。 */
	latency_ms: number;
	/** warnings 是配置读取降级说明。 */
	warnings: string[];
	/** not_run 是本次试跑没有经过的生产环节。 */
	not_run: string[];
}

/** 试跑请求参数；由特性适配器转成请求体。 */
export interface AISimulateCommand {
	/** accountId 是会话所属账号标识。 */
	accountId: string;
	/** chatId 是当前会话标识，用于取历史与商品上下文。 */
	chatId: string;
	/** itemId 是试跑绑定的商品标识；为空时准入层直接跳过。 */
	itemId: string;
	/** message 是假设的买家问题。 */
	message: string;
}
