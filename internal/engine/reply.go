// reply.go 五级回复引擎：API → 关键词 → 插件（find_stuff）→ AI → 默认回复。
// 实现关键词回复、插件层回复、默认回复和 AI 回复的调度。
//
// Phase 3 实现：关键词（含商品ID优先+变量替换+空回复标记）、默认回复（指定商品优先+reply_once+变量替换）。
// API 回复（调外部 /xianyu/reply 接口）、插件层回复（find_stuff MCP）和 AI 回复（OpenAI 兼容）留接口注入。

package engine

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"xianyu-go/internal/db"
	"xianyu-go/internal/xianyu/ws"
)

// ReplyResult 回复结果。
type ReplyResult struct {
	Text      string // 文本回复（可空）
	ImageURL  string // 图片回复（可空）
	Source    string // 回复来源：API/关键词/PLUGIN/AI/默认
	Skip      bool   // true 表示匹配到空回复，不发送任何内容
	ReplyOnce bool   // 仅默认回复使用，发送状态由 Handle 持久化
	// AutoPriceQuote 是 AI 已明确承诺且通过价格边界校验的可执行报价。
	AutoPriceQuote *AIPriceQuoteProposal
}

// AIPriceQuoteProposal 是等待回复发送成功后绑定到会话的 AI 报价。
type AIPriceQuoteProposal struct {
	// PriceCents 是以分为单位的单件成交报价；订单执行时按已知购买数量折算总价。
	PriceCents int64
}

// aiQuoteValidity 是 AI 报价从成功发送开始允许自动应用到新订单的时长。
const aiQuoteValidity = 30 * time.Minute

// replyRecordPersistTimeout 是发送结果不确定时写入隔离状态允许使用的最长时间。
const replyRecordPersistTimeout = 5 * time.Second

// APIReplier 外部 API 回复（优先级1）。返回 nil 表示无回复。
type APIReplier interface {
	Reply(ctx context.Context, m ChatMessage) (*ReplyResult, error)
}

// AIReplier AI 回复（优先级3）。返回 nil 表示无回复。
type AIReplier interface {
	Reply(ctx context.Context, m ChatMessage) (*ReplyResult, error)
}

// PluginReplier 插件层回复（优先级2.5，关键词之后、AI 之前）。
// 只负责生成回复文本（如 find_stuff 的找书/找短剧结果），发送与幂等仍由 Handle 负责。
// 返回 nil 表示本层不接管，链路继续交给后续优先级；返回错误只记录日志，不中断链路。
type PluginReplier interface {
	Reply(ctx context.Context, m ChatMessage) (*ReplyResult, error)
}

// MessageSender 是回复服务发送文本所需的最小接口。
// 图片回复自连接口改造后统一经 ReplyImageDelivery 投递，本接口不再承载图片发送。
type MessageSender interface {
	SendText(ctx context.Context, chatID, toUserID, text string) error
}

// ReplyImageDelivery 是自动回复发送图片所需的最小投递端口。
// 实现方负责图片下载、平台上传与协议发送的完整链路；引擎不自行测量尺寸，也不直连 WebSocket。
type ReplyImageDelivery interface {
	// SendReplyImage 发送一条图片回复；ctx 是回复流程的取消边界，accountID、chatID 与 toUserID 共同确定投递目标，
	// imageURL 是回复规则配置的原始图片地址。返回 nil 表示平台已确认投递；
	// 错误必须保留「确定未发送」与「结果不确定」的可区分语义，供 reply_once 分段重试与人工核对策略判断。
	SendReplyImage(ctx context.Context, accountID, chatID, toUserID, imageURL string) error
}

// ReplyService 单账号回复服务。
type ReplyService struct {
	cookieID string
	store    *db.Store
	api      APIReplier // 可为 nil
	ai       AIReplier  // 可为 nil
	// plugin 是插件层回复器（find_stuff 找书/找短剧），可为 nil；nil 时跳过插件层。
	plugin PluginReplier
	sender MessageSender
	logger *slog.Logger
	// imageDelivery 是图片回复的投递端口，可选；nil 时含图片的回复整体跳过，避免退化为无尺寸直发。
	imageDelivery ReplyImageDelivery
}

// NewReplyService 构造；plugin 可为 nil（跳过插件层）；
// imageDelivery 为图片回复投递端口，nil 时含图片的回复不发送。
// AI 回复产出后不再有人工确认环节，发送前的唯一闸门是 Handle 内的 applyReplySafety。
func NewReplyService(cookieID string, store *db.Store, sender MessageSender, imageDelivery ReplyImageDelivery,
	api APIReplier, ai AIReplier, plugin PluginReplier, logger *slog.Logger) *ReplyService {
	if logger == nil {
		logger = slog.Default()
	}
	return &ReplyService{
		cookieID:      cookieID,
		store:         store,
		api:           api,
		ai:            ai,
		plugin:        plugin,
		sender:        sender,
		logger:        logger.With("account", cookieID, "subsys", "reply"),
		imageDelivery: imageDelivery,
	}
}

// Handle 收到一条聊天消息，按五级优先级回复。
// 由 Account 在防抖后调用。返回是否产生了回复。
// Handle 处理当前值。
func (r *ReplyService) Handle(ctx context.Context, m ChatMessage) error {
	// res 用于本次流程后续判断的响应
	res := r.resolve(ctx, m)
	if res == nil || res.Skip {
		return nil
	}
	// 发送前统一过安全闸门：命中站外导流或违规承诺时换兜底话术，超长截断，并作废不再成立的 AI 报价。
	r.applyReplySafety(res)
	// 发送：图片优先，文本随后。reply_once 使用持久化分段状态，失败时只重试
	// 尚未成功的部分。
	if r.sender == nil {
		return nil
	}
	// 含图片的回复必须经投递端口发送；端口未装配时放弃整个回复，
	// 避免退化为无尺寸直发或出现文字已发、图片丢失的半份回复。
	if res.ImageURL != "" && r.imageDelivery == nil {
		r.logger.Error("自动回复图片投递端口未装配，跳过本次回复", "chat_id", m.ChatID)
		return nil
	}
	// AI 回复人工确认模式已下线：AI 产出经上面的 applyReplySafety 校验后直接外发，
	// 不再有「拦截后通知卖家」的分支；若日后需要重新引入，必须在此处重新评估与安全闸门的先后关系。
	// record 用于本次流程后续判断的record
	record := db.DefaultReplyRecord{}
	if res.ReplyOnce && m.ChatID != "" {
		// claimed 用于本次流程后续判断的claimed
		var claimed bool
		// err 用于本次流程后续判断的err
		var err error
		record, claimed, err = r.store.DefaultReps.ClaimRecord(ctx, r.cookieID, m.ChatID, res.Text != "", res.ImageURL != "")
		if err != nil {
			return fmt.Errorf("领取默认回复发送任务: %w", err)
		}
		if !claimed {
			return nil
		}
	}
	if res.ImageURL != "" && !record.ImageSent {
		// 图片改经投递端口完成下载、上传与发送，宽高由平台上传回传，引擎不再预取测量。
		if // err 用于本次流程后续判断的err
		err := r.imageDelivery.SendReplyImage(ctx, r.cookieID, m.ChatID, m.SenderUserID, res.ImageURL); err != nil {
			r.logger.Error("发送回复图片失败", "err", err)
			// persistErr 保存确定未发送状态写入错误。
			if persistErr := r.markReplyFailure(ctx, res, m, err); persistErr != nil {
				return errors.Join(err, persistErr)
			}
			return err
		}
		if res.ReplyOnce && m.ChatID != "" {
			if // err 用于本次流程后续判断的err
			err := r.store.DefaultReps.MarkPartSent(ctx, r.cookieID, m.ChatID, "image"); err != nil {
				r.markReplyUncertain(ctx, res, m, err)
				return err
			}
		}
	}
	if res.Text != "" && !record.TextSent {
		if // err 用于本次流程后续判断的err
		err := r.sender.SendText(WithReplySource(ctx, res.Source), m.ChatID, m.SenderUserID, res.Text); err != nil {
			r.logger.Error("发送回复文本失败", "err", err)
			// persistErr 保存确定未发送状态写入错误。
			if persistErr := r.markReplyFailure(ctx, res, m, err); persistErr != nil {
				return errors.Join(err, persistErr)
			}
			return err
		}
		if res.ReplyOnce && m.ChatID != "" {
			if // err 用于本次流程后续判断的err
			err := r.store.DefaultReps.MarkPartSent(ctx, r.cookieID, m.ChatID, "text"); err != nil {
				r.markReplyUncertain(ctx, res, m, err)
				return err
			}
		}
		if res.Source == "AI" && res.AutoPriceQuote != nil && m.ChatID != "" && m.SenderUserID != "" && m.ItemID != "" {
			// quote 把模型承诺价格绑定到当前账号、买家、商品和已成功发送的会话。
			quote := db.AIBargainQuote{CookieID: r.cookieID, ChatID: m.ChatID, BuyerID: m.SenderUserID, ItemID: m.ItemID, PriceCents: res.AutoPriceQuote.PriceCents}
			// expiresAt 是固定 30 分钟报价有效期的 Unix 秒时间。
			expiresAt := time.Now().UTC().Add(aiQuoteValidity).Unix()
			// err 是已发送报价写入失败原因，失败时必须阻止静默丢失自动改价承诺。
			if err := r.store.AIReply.ReplacePendingQuote(ctx, quote, expiresAt); err != nil {
				return fmt.Errorf("保存已发送的 AI 自动改价报价: %w", err)
			}
		}
	}
	if res.ReplyOnce && m.ChatID != "" {
		if // err 用于本次流程后续判断的err
		err := r.store.DefaultReps.MarkRecordSent(ctx, r.cookieID, m.ChatID); err != nil {
			r.markReplyUncertain(ctx, res, m, err)
			return err
		}
	}
	return nil
}

// markReplyFailure 持久化确定未发送的默认回复失败状态，并反馈状态写入错误。
func (r *ReplyService) markReplyFailure(ctx context.Context, res *ReplyResult, m ChatMessage, sendErr error) error {
	if res.ReplyOnce && m.ChatID != "" {
		// transportErr 只接受聊天传输层明确声明的未知发送结果；普通本地错误仍允许重试。
		var transportErr *ws.SendError
		if errors.As(sendErr, &transportErr) && ws.SendResultKind(sendErr) == ws.SendUncertain {
			r.markReplyUncertain(ctx, res, m, sendErr)
			return nil
		}
		// persistCtx 使用独立的短超时，保证发送方取消上下文不会遗留不可领取的 sending 状态。
		persistCtx, cancel := context.WithTimeout(context.Background(), replyRecordPersistTimeout)
		defer cancel()
		// persistErr 保存确定未发送状态写入结果。
		if persistErr := r.store.DefaultReps.MarkRecordFailed(persistCtx, r.cookieID, m.ChatID, sendErr.Error()); persistErr != nil {
			return fmt.Errorf("保存默认回复失败状态: %w", persistErr)
		}
	}
	return nil
}

// markReplyUncertain 在消息已经可能送达后本地状态写入失败时隔离一次性默认回复。
func (r *ReplyService) markReplyUncertain(ctx context.Context, res *ReplyResult, m ChatMessage, cause error) {
	if res.ReplyOnce && m.ChatID != "" {
		// persistCtx 让取消的发送上下文不会阻止未知结果进入隔离状态。
		persistCtx, cancel := context.WithTimeout(context.Background(), replyRecordPersistTimeout)
		defer cancel()
		// persistErr 保存未知投递结果隔离失败，便于运维发现无法持久化的人工核对状态。
		if persistErr := r.store.DefaultReps.MarkRecordUncertain(persistCtx, r.cookieID, m.ChatID, cause.Error()); persistErr != nil {
			r.logger.Error("隔离未知默认回复结果失败", "err", persistErr)
		}
	}
}

// resolve 按优先级确定回复内容（不发送）。
func (r *ReplyService) resolve(ctx context.Context, m ChatMessage) *ReplyResult {
	// 优先级1：API 回复。
	if r.api != nil {
		if // res、err 用于本次流程后续判断的res、err
		res, err := r.api.Reply(ctx, m); err != nil {
			r.logger.Error("API 回复失败", "err", err)
		} else if res != nil {
			res.Source = "API"
			return res
		}
	}

	// 优先级2：关键词匹配。
	if res := r.keywordReply(ctx, m); res != nil {
		return res
	}

	// 优先级2.5：插件层（find_stuff 找书/找短剧）。降级（nil）或失败时只记录日志，继续后续优先级。
	if r.plugin != nil {
		if // res、err 用于本次流程后续判断的res、err
		res, err := r.plugin.Reply(ctx, m); err != nil {
			r.logger.Error("插件层回复失败", "err", err)
		} else if res != nil {
			res.Source = "PLUGIN"
			return res
		}
	}

	// 优先级3：AI 回复。
	if r.ai != nil {
		if // res、err 用于本次流程后续判断的res、err
		res, err := r.ai.Reply(ctx, m); err != nil {
			r.logger.Error("AI 回复失败", "err", err)
		} else if res != nil {
			res.Source = "AI"
			return res
		}
	}

	// 优先级4：默认回复。
	return r.defaultReply(ctx, m)
}

// keywordReply 关键词匹配。返回 nil 表示无匹配；
// 返回 Skip=true 表示匹配到空回复（不发送）。
// 移植自 get_keyword_reply：商品ID关键词优先 → 通用关键词。
// keywordReply 封装关键词回复业务协调。
func (r *ReplyService) keywordReply(ctx context.Context, m ChatMessage) *ReplyResult {
	// kws、err 用于本次流程后续判断的kws、err
	kws, err := r.store.Keywords.AllWithType(ctx, r.cookieID)
	if err != nil || len(kws) == 0 {
		return nil
	}
	// msgLower 用于本次流程后续判断的msgLower
	msgLower := strings.ToLower(m.Text)

	// 1. 商品ID关键词优先；一条规则可关联多个商品，命中任一即可。
	if m.ItemID != "" {
		// kw 表示当前遍历过程中的kw
		for _, kw := range kws {
			if containsItemID(kw.ItemID, m.ItemID) && strings.Contains(msgLower, strings.ToLower(kw.Keyword)) {
				return r.keywordResult(kw, m)
			}
		}
	}
	// 2. 通用关键词（无 item_id）。
	for _, kw := range kws {
		if kw.ItemID == "" && strings.Contains(msgLower, strings.ToLower(kw.Keyword)) {
			return r.keywordResult(kw, m)
		}
	}
	return nil
}

// keywordItemIDSeparator 是关键词规则关联多个商品时持久化字段使用的分隔符。
// 必须与关键词应用服务 internal/application/keywords 的存储约定保持一致：引擎位于应用层之下，
// 不得反向依赖应用包，因此这里独立声明同值分隔符，改动时两处必须同步。
const keywordItemIDSeparator = ","

// containsItemID 判断关键词规则的商品范围字段是否覆盖目标商品标识。
// rawItemIDs 是持久化的商品范围字段，可能是单值，也可能是逗号分隔的多值集合；
// target 是本次消息所属的商品标识。返回 true 表示该规则适用于此商品；
// 空范围字段不覆盖任何具体商品，账号级通用关键词由调用方按空值分支单独匹配。
func containsItemID(rawItemIDs, target string) bool {
	if rawItemIDs == "" || target == "" {
		return false
	}
	// itemID 是商品范围字段拆分后的单个商品标识。
	for _, itemID := range strings.Split(rawItemIDs, keywordItemIDSeparator) {
		if strings.TrimSpace(itemID) == target {
			return true
		}
	}
	return false
}

// keywordResult 封装关键词结果业务协调。
func (r *ReplyService) keywordResult(kw db.Keyword, m ChatMessage) *ReplyResult {
	if kw.Type == "image" && kw.ImageURL != "" {
		return &ReplyResult{ImageURL: kw.ImageURL, Source: "关键词"}
	}
	if strings.TrimSpace(kw.Reply) == "" {
		return &ReplyResult{Skip: true, Source: "关键词"} // EMPTY_REPLY
	}
	return &ReplyResult{Text: formatReply(kw.Reply, m), Source: "关键词"}
}

// defaultReply 默认回复。移植自 get_default_reply：
// 指定商品回复优先 → 账号默认回复（reply_once 防重复 + 变量替换）。
// defaultReply 封装default回复业务协调。
func (r *ReplyService) defaultReply(ctx context.Context, m ChatMessage) *ReplyResult {
	// 1. 指定商品回复。
	if m.ItemID != "" {
		if // ir、err 用于本次流程后续判断的ir、err
		ir, err := r.store.ItemReps.Get(ctx, r.cookieID, m.ItemID); err == nil && ir != nil && strings.TrimSpace(ir.ReplyContent) != "" {
			return &ReplyResult{Text: formatReplyWithItem(ir.ReplyContent, m), Source: "默认"}
		}
	}
	// 2. 账号默认回复。
	dr, err := r.store.DefaultReps.Get(ctx, r.cookieID)
	if err != nil || dr == nil || !dr.Enabled {
		return nil
	}
	// 文字和图片都为空 → 空回复标记。
	if strings.TrimSpace(dr.ReplyContent) == "" && strings.TrimSpace(dr.ReplyImageURL) == "" {
		return &ReplyResult{Skip: true, Source: "默认"}
	}
	// res 用于本次流程后续判断的响应
	res := &ReplyResult{Source: "默认", ReplyOnce: dr.ReplyOnce}
	if strings.TrimSpace(dr.ReplyContent) != "" {
		res.Text = formatReply(dr.ReplyContent, m)
	}
	if strings.TrimSpace(dr.ReplyImageURL) != "" {
		res.ImageURL = dr.ReplyImageURL
	}
	return res
}

// formatReply 变量替换：{send_user_name} {send_user_id} {send_message}。
// 替换回复模板变量；若替换出错则返回原文。
// formatReply 封装format回复业务协调。
func formatReply(template string, m ChatMessage) string {
	return safeFormat(template, map[string]string{
		"send_user_name": m.SenderName,
		"send_user_id":   m.SenderUserID,
		"send_message":   m.Text,
	})
}

// formatReplyWithItem 含 {item_id} 变量。
func formatReplyWithItem(template string, m ChatMessage) string {
	return safeFormat(template, map[string]string{
		"send_user_name": m.SenderName,
		"send_user_id":   m.SenderUserID,
		"send_message":   m.Text,
		"item_id":        m.ItemID,
	})
}

// safeFormat 实现命名占位符替换。
func safeFormat(template string, vars map[string]string) string {
	// out 用于本次流程后续判断的out
	out := template
	// k、v 表示当前遍历过程中的k、v
	for k, v := range vars {
		out = strings.ReplaceAll(out, "{"+k+"}", v)
	}
	return out
}
