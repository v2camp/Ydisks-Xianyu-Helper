package notify

import "strings"

// EventGuidance 描述一条告警的发生原因与处理建议。
// 文案面向普通用户，避免直接暴露内部编码、表名或堆栈信息。
type EventGuidance struct {
	// Reason 用通俗语言解释这条告警为什么会发生。
	Reason string
	// Advice 给出用户可以立即执行的具体动作。
	Advice string
}

// guidanceForEvent 按事件编码返回原因与建议；未知编码返回空文案，保持原有正文不变。
func guidanceForEvent(eventType string) EventGuidance {
	switch eventType {
	case EventAccountOffline:
		return EventGuidance{
			Reason: "账号的登录会话已结束，程序无法继续代收这个账号的消息。",
			Advice: "请到「账号」页重新扫码登录；恢复后系统会再发一条恢复通知。",
		}
	case EventAccountRecovered:
		return EventGuidance{
			Reason: "此前掉线的账号已经重新连接成功。",
			Advice: "无需操作；如果仍收不到买家消息，请检查账号是否被暂停。",
		}
	case EventAccountDisabled:
		return EventGuidance{
			Reason: "这个账号已被停用，程序不再处理它的消息。",
			Advice: "如需继续使用，请到「账号」页重新启用。",
		}
	case EventSecurityVerification:
		return EventGuidance{
			Reason: "平台要求进行滑块或短信验证，账号操作被暂时拦截。",
			Advice: "请尽快打开闲鱼 App 完成验证，否则账号会持续掉线。",
		}
	case EventTokenRenewal:
		return EventGuidance{
			Reason: "账号登录凭证的自动续期产生了结果通知。",
			Advice: "如果提示续期失败，请重新扫码登录，避免随后掉线。",
		}
	case EventDeliveryResult:
		return EventGuidance{
			Reason: "一笔自动化交易已执行完毕，或需要人工跟进。",
			Advice: "请核对通知中的订单与买家信息。",
		}
	case EventAutomationOrderCreated:
		return EventGuidance{
			Reason: "有买家拍下商品，自动化改价任务已执行。",
			Advice: "请核对成交价格是否符合预期。",
		}
	case EventAutomationOrderPaid:
		return EventGuidance{
			Reason: "买家已付款，自动化发货任务已执行。",
			Advice: "请确认发货内容已送达买家。",
		}
	case EventAutomationBuyerReviewed:
		return EventGuidance{
			Reason: "买家已给出评价，自动化赠品任务已执行。",
			Advice: "请核对赠品发放记录。",
		}
	case EventAutomationReviewMissingTimeout:
		return EventGuidance{
			Reason: "求评价自动化在预期时间内没有收到买家评价。",
			Advice: "请检查买家是否已收货；必要时手动发送提醒。",
		}
	case EventManualDeliveryResult:
		return EventGuidance{
			Reason: "一次手动发货操作产生了结果。",
			Advice: "请核对发货内容与买家信息。",
		}
	case EventManualInterventionRequired:
		return EventGuidance{
			Reason: "自动化遇到无法自行判断的情况，已主动停止以避免误操作。",
			Advice: "请打开通知中心查看具体订单和原因，人工处理后手动继续。",
		}
	case EventSystemError:
		return EventGuidance{
			Reason: "账号处理过程中出现了未归类的异常。",
			Advice: "请查看运行日志定位问题，必要时重启服务。",
		}
	case EventBusinessSilence:
		return EventGuidance{
			Reason: "服务进程正常，但业务数据长时间没有新变化，通常意味着账号全部离线或定时任务停了。",
			Advice: "请检查账号在线状态与定时任务；必要时重启服务。",
		}
	case EventNotificationDeliveryBlocked:
		return EventGuidance{
			Reason: "系统产生了严重告警，但没有配置任何通知渠道，告警无法送达。",
			Advice: "请到「接入与通知」页新建并启用一个通知渠道（钉钉、飞书、邮件或 QQ）。",
		}
	default:
		return EventGuidance{}
	}
}

// appendEventGuidance 把原因与建议追加到正文末尾；正文已含引导标记时保持原样，避免重复注入。
// body 是调用方提供的原始正文；guidance 是当前事件的原因与建议；返回值是可直接展示的完整正文。
func appendEventGuidance(body string, guidance EventGuidance) string {
	if guidance.Reason == "" && guidance.Advice == "" {
		return body
	}
	// trimmed 是去除首尾空白后的正文；已经带引导文案时不再追加。
	trimmed := strings.TrimSpace(body)
	if strings.Contains(trimmed, "原因：") || strings.Contains(trimmed, "建议：") {
		return body
	}
	// b 保存补充引导后的正文。
	var b strings.Builder
	if trimmed != "" {
		b.WriteString(trimmed)
		b.WriteString("\n\n")
	}
	if guidance.Reason != "" {
		b.WriteString("原因：")
		b.WriteString(guidance.Reason)
		if guidance.Advice != "" {
			b.WriteByte('\n')
		}
	}
	if guidance.Advice != "" {
		b.WriteString("建议：")
		b.WriteString(guidance.Advice)
	}
	return b.String()
}
