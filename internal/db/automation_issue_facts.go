package db

import (
	"context"
	"encoding/json"
	"strings"
)

// DeferredAutomationIssue 用于本次流程后续判断的Deferred自动化问题
type DeferredAutomationIssue struct {
	ID           int64  `json:"id"`
	CookieID     string `json:"cookie_id"`
	TriggerType  string `json:"trigger_type"`
	ErrorMessage string `json:"error_message"`
	AttemptCount int    `json:"attempt_count"`
	UpdatedAt    string `json:"updated_at"`
	// ChatID 是死信事件关联的闲鱼会话标识，供人工跳转到在线聊天核对。
	ChatID string `json:"chat_id"`
	// OrderID 是事件携带的订单标识，未知角色事件可能为空。
	OrderID string `json:"order_id"`
	// ItemID 是事件携带的商品标识，未知角色事件可能为空。
	ItemID string `json:"item_id"`
	// BuyerID 是事件携带的买家标识，缺失时回退到本地会话记录。
	BuyerID string `json:"buyer_id"`
	// BuyerName 是从本地会话关联的买家昵称，属于非敏感展示摘要。
	BuyerName string `json:"buyer_name"`
	// ItemTitle 是从本地会话关联的商品标题，属于非敏感展示摘要。
	ItemTitle string `json:"item_title"`
	// EventText 是事件文本摘要，例如"等待买家付款"。
	EventText string `json:"event_text"`
}

// deferredTaskFacts 保存从延期任务 JSON 快照中提取的非敏感业务事实，不读取凭证与原始报文。
type deferredTaskFacts struct {
	// ChatID 是事件关联的闲鱼会话标识。
	ChatID string `json:"ChatID"`
	// OrderID 是事件关联的订单标识。
	OrderID string `json:"OrderID"`
	// ItemID 是事件关联的商品标识。
	ItemID string `json:"ItemID"`
	// BuyerID 是事件关联的买家标识。
	BuyerID string `json:"BuyerID"`
	// Text 是事件文本摘要，例如"等待买家付款"。
	Text string `json:"Text"`
}

// parseDeferredTaskFacts 从延期任务 JSON 快照中解析可展示的业务事实；坏 JSON 返回空事实而不中断问题列表。
// 历史协议的 @goofish 后缀在此统一裁掉，保证与本地会话表的 chat_id 一致。
func parseDeferredTaskFacts(taskJSON string) deferredTaskFacts {
	// facts 保存白名单字段的解析结果，Raw 与 CookieStr 等字段不进入该结构。
	var facts deferredTaskFacts
	_ = json.Unmarshal([]byte(taskJSON), &facts)
	facts.ChatID = strings.TrimSuffix(facts.ChatID, "@goofish")
	return facts
}

// chatSessionFacts 保存从本地会话记录补齐的展示字段。
type chatSessionFacts struct {
	// BuyerName 是买家昵称。
	BuyerName string
	// BuyerID 是买家标识。
	BuyerID string
	// ItemTitle 是商品标题。
	ItemTitle string
}

// enrichDeferredIssuesWithChatSessions 用本地会话记录批量补齐死信任务的买家昵称与商品标题。
// 查询按 (cookie_id, chat_id) 精确匹配，只读取展示字段，不读取消息正文。
func (a *AutomationRules) enrichDeferredIssuesWithChatSessions(ctx context.Context, issues []DeferredAutomationIssue) error {
	// facts 按账号与会话键保存已收集或已命中的补齐数据。
	facts := map[string]chatSessionFacts{}
	// conditions 与 args 组装跨方言通用的按账号和会话精确匹配条件。
	conditions := make([]string, 0, len(issues))
	// args 保存精确匹配条件对应的占位参数。
	args := make([]any, 0, len(issues)*2)
	// issue 是当前待补齐展示字段的死信摘要。
	for _, issue := range issues {
		// 无会话标识的任务无法关联本地事实，保持空展示字段。
		if strings.TrimSpace(issue.ChatID) == "" {
			continue
		}
		// key 用空字节分隔账号与会话，避免拼接歧义。
		key := issue.CookieID + "\x00" + issue.ChatID
		// exists 标记该会话键是否已收集，避免重复条件。
		if _, exists := facts[key]; exists {
			continue
		}
		facts[key] = chatSessionFacts{}
		conditions = append(conditions, "(cookie_id=? AND chat_id=?)")
		args = append(args, issue.CookieID, issue.ChatID)
	}
	// 没有可关联的会话时无需额外查询。
	if len(conditions) == 0 {
		return nil
	}
	// rows、err 保存本地会话展示字段查询结果。
	rows, err := a.DB.QueryContext(ctx, `SELECT cookie_id,chat_id,COALESCE(buyer_name,''),COALESCE(buyer_id,''),COALESCE(item_title,'')
		FROM chat_sessions WHERE `+strings.Join(conditions, " OR "), args...)
	// err 保存本地会话查询错误。
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		// cookieID、chatID 保存会话归属，name、buyer、title 保存展示字段。
		var cookieID, chatID, name, buyer, title string
		// err 保存会话展示字段扫描错误。
		if err := rows.Scan(&cookieID, &chatID, &name, &buyer, &title); err != nil {
			return err
		}
		facts[cookieID+"\x00"+chatID] = chatSessionFacts{BuyerName: name, BuyerID: buyer, ItemTitle: title}
	}
	// err 保存会话游标迭代错误。
	if err := rows.Err(); err != nil {
		return err
	}
	// 逐条回填展示字段；事件快照已有买家标识时不覆盖，保留原始证据。
	for index := range issues {
		// fact 保存当前任务命中的会话展示字段。
		fact, exists := facts[issues[index].CookieID+"\x00"+issues[index].ChatID]
		if !exists {
			continue
		}
		issues[index].BuyerName = fact.BuyerName
		issues[index].ItemTitle = fact.ItemTitle
		if strings.TrimSpace(issues[index].BuyerID) == "" {
			issues[index].BuyerID = fact.BuyerID
		}
	}
	return nil
}
