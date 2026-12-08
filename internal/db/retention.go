// retention.go 统一的消息与日志保留策略：按配置天数清理超期数据，避免本地库无界增长。
// 各表时间列形态并不一致——聊天域是 Unix 毫秒，审计域是 Unix 秒，诊断与续期日志是
// CURRENT_TIMESTAMP 时间列，因此这里逐表使用对应形态的 cutoff，不让「同一字段两种单位」
// 的历史问题在清理侧重演。

package db

import (
	"context"
	"time"
)

// RetentionPolicyDaysKey 是系统设置中控制消息与日志保留天数的键。
const RetentionPolicyDaysKey = "log_retention_days"

// DefaultRetentionDays 是保留策略未配置时的默认天数，取一个月。
// 用户约定：至少保留 10 天以覆盖周趋势分析，存储无压力时保留 30 天。
const DefaultRetentionDays = 30

// RetentionReport 汇总一次保留清理的删除行数，供运行日志观测与测试断言。
type RetentionReport struct {
	// ChatMessages 是本次删除的超期聊天消息行数。
	ChatMessages int64
	// ChatSessions 是本次删除的无消息超期会话行数。
	ChatSessions int64
	// WSMessages 是本次删除的超期 WS 诊断帧行数。
	WSMessages int64
	// AccountLoginLogs 是本次删除的超期登录审计行数。
	AccountLoginLogs int64
	// RiskControlLogs 是本次删除的超期风控日志行数。
	RiskControlLogs int64
	// SecurityAuditLogs 是本次删除的超期敏感访问审计行数。
	SecurityAuditLogs int64
	// MCPCallAudit 是本次删除的超期 MCP 调用审计行数。
	MCPCallAudit int64
	// RenewalLogs 是本次删除的超期续期日志行数。
	RenewalLogs int64
	// AIDecisionLog 是本次删除的超期 AI 接管决策归因行数。
	AIDecisionLog int64
	// AIGenerationLog 是本次删除的超期 AI 生成归因行数。
	AIGenerationLog int64
	// AutomationRunSteps 是本次删除的超期发货步骤留痕行数。
	AutomationRunSteps int64
	// OpsMessages 是本次删除的超期运营消息行数。
	OpsMessages int64
	// OpsConversations 是本次删除的无消息超期运营会话行数。
	OpsConversations int64
	// OpsThreadMessages 是本次删除的超期运营线程消息行数。
	OpsThreadMessages int64
	// OpsThreads 是本次删除的无消息超期运营线程行数。
	OpsThreads int64
	// OpsPendingActions 是本次删除的超期运营待确认动作行数。
	OpsPendingActions int64
	// OpsTurnLogs 是本次删除的超期运营回合埋点行数。
	OpsTurnLogs int64
	// OpsActionAudits 是本次删除的超期运营动作审计行数。
	OpsActionAudits int64
}

// Total 返回本次清理删除的总行数。
func (r RetentionReport) Total() int64 {
	return r.ChatMessages + r.ChatSessions + r.WSMessages + r.AccountLoginLogs +
		r.RiskControlLogs + r.SecurityAuditLogs + r.MCPCallAudit + r.RenewalLogs +
		r.AIDecisionLog + r.AIGenerationLog + r.AutomationRunSteps +
		r.OpsMessages + r.OpsConversations + r.OpsThreadMessages + r.OpsThreads +
		r.OpsPendingActions + r.OpsActionAudits + r.OpsTurnLogs
}

// CleanupRetention 按保留天数清理消息与全部日志表，返回逐表删除行数。
// retentionDays 非正数时整体跳过并返回空报告，便于把保留期设为 0 表示不清理。
// 清理是幂等的：任一步骤失败返回错误，已完成的删除不回滚，下次运行可继续。
func (s *Store) CleanupRetention(ctx context.Context, retentionDays int) (RetentionReport, error) {
	// report 汇总逐表删除行数。
	var report RetentionReport
	if s == nil || s.DB == nil || retentionDays <= 0 {
		return report, nil
	}
	// cutoff 是统一的保留时间下界，按需投影为毫秒、秒与时间三种形态。
	cutoff := time.Now().AddDate(0, 0, -retentionDays)
	// cutoffMillis 对应聊天域的 Unix 毫秒列（chat_messages.created_at、chat_sessions.last_message_at）。
	cutoffMillis := cutoff.UnixMilli()
	// cutoffSeconds 对应审计域的 Unix 秒列（登录、敏感访问与 MCP 审计）。
	cutoffSeconds := cutoff.Unix()

	// 聊天消息按毫秒列删除；先删消息再删空会话，保证会话判定读到删除后的真实消息集。
	messages, err := s.deleteBefore(ctx, `DELETE FROM chat_messages WHERE created_at < ?`, cutoffMillis)
	if err != nil {
		return report, err
	}
	report.ChatMessages = messages
	// 只删除「已无任何消息」且最后消息时间超期的会话，避免误删仍可回看的会话。
	sessions, err := s.deleteBefore(ctx, `DELETE FROM chat_sessions
 WHERE last_message_at > 0 AND last_message_at < ?
   AND NOT EXISTS (SELECT 1 FROM chat_messages m
                    WHERE m.cookie_id = chat_sessions.cookie_id
                      AND m.chat_id = chat_sessions.chat_id)`, cutoffMillis)
	if err != nil {
		return report, err
	}
	report.ChatSessions = sessions

	// WS 诊断帧的时间列由 CURRENT_TIMESTAMP 写入，cutoff 直接用时间值比较。
	wsMessages, err := s.deleteBefore(ctx, `DELETE FROM ws_messages WHERE created_at < ?`, cutoff)
	if err != nil {
		return report, err
	}
	report.WSMessages = wsMessages

	// 登录审计的 created_at 是 Unix 秒。
	loginLogs, err := s.deleteBefore(ctx, `DELETE FROM account_login_logs WHERE created_at < ?`, cutoffSeconds)
	if err != nil {
		return report, err
	}
	report.AccountLoginLogs = loginLogs

	// 风控日志的时间列由 CURRENT_TIMESTAMP 写入。
	riskLogs, err := s.deleteBefore(ctx, `DELETE FROM risk_control_logs WHERE created_at < ?`, cutoff)
	if err != nil {
		return report, err
	}
	report.RiskControlLogs = riskLogs

	// 敏感访问审计的 created_at 是 Unix 秒。
	securityAudits, err := s.deleteBefore(ctx, `DELETE FROM security_audit_logs WHERE created_at < ?`, cutoffSeconds)
	if err != nil {
		return report, err
	}
	report.SecurityAuditLogs = securityAudits

	// MCP 调用审计的 created_at 是 Unix 秒。
	mcpAudits, err := s.deleteBefore(ctx, `DELETE FROM mcp_call_audit WHERE created_at < ?`, cutoffSeconds)
	if err != nil {
		return report, err
	}
	report.MCPCallAudit = mcpAudits

	// 续期三张日志表的时间列由 CURRENT_TIMESTAMP 写入，统一按时间下界清理。
	renewalLogs := int64(0)
	// table 表示当前遍历到的续期日志表名。
	for _, table := range []string{
		"scheduled_cookies_refresh_log",
		"scheduled_login_renew_log",
		"scheduled_api_cookie_renew_log",
	} {
		// deleted 是当前续期日志表删除的行数；err 是删除失败的原因。
		deleted, err := s.deleteBefore(ctx, `DELETE FROM `+table+` WHERE created_at < ?`, cutoff)
		if err != nil {
			return report, err
		}
		renewalLogs += deleted
	}
	report.RenewalLogs = renewalLogs

	// AI 接管决策归因日志与其它审计表同期限清理：它是审计数据不是业务数据，
	// 不清理会随运行天数无界增长。跨版本的长期对照依赖评测样本库，不依赖本表。
	aiDecisionLogs, err := s.deleteBefore(ctx, `DELETE FROM ai_decision_log WHERE created_at < ?`, cutoff)
	if err != nil {
		return report, err
	}
	report.AIDecisionLog = aiDecisionLogs

	// AI 生成归因日志同为审计数据，与决策日志同期限清理。
	aiGenerationLogs, err := s.deleteBefore(ctx, `DELETE FROM ai_generation_log WHERE created_at < ?`, cutoff)
	if err != nil {
		return report, err
	}
	report.AIGenerationLog = aiGenerationLogs

	// 发货步骤留痕同属审计数据，与其它运行记录同期限清理。
	runSteps, err := s.deleteBefore(ctx, `DELETE FROM automation_run_steps WHERE created_at < ?`, cutoff)
	if err != nil {
		return report, err
	}
	report.AutomationRunSteps = runSteps

	// 运营消息按毫秒列删除；先删消息再删空会话，保证「无消息」判定读到删除后的真实消息集。
	opsMessages, err := s.deleteBefore(ctx, `DELETE FROM ops_messages WHERE created_at < ?`, cutoffMillis)
	if err != nil {
		return report, err
	}
	report.OpsMessages = opsMessages
	// 只删除「已无任何消息」且最后消息时间超期的运营会话，避免误删仍可回看的会话。
	opsConversations, err := s.deleteBefore(ctx, `DELETE FROM ops_conversations
 WHERE last_message_at > 0 AND last_message_at < ?
   AND NOT EXISTS (SELECT 1 FROM ops_messages m
                    WHERE m.conversation_id = ops_conversations.id)`, cutoffMillis)
	if err != nil {
		return report, err
	}
	report.OpsConversations = opsConversations

	// 动作审计与待确认动作按毫秒列清理；先于线程消息删除，避免留下无来源的动作行。
	actionAudits, err := s.deleteBefore(ctx, `DELETE FROM ops_action_audit WHERE created_at < ?`, cutoffMillis)
	if err != nil {
		return report, err
	}
	report.OpsActionAudits = actionAudits
	// pendingActions、err 是待确认动作删除行数与失败原因。
	pendingActions, err := s.deleteBefore(ctx, `DELETE FROM ops_pending_actions WHERE created_at < ?`, cutoffMillis)
	if err != nil {
		return report, err
	}
	report.OpsPendingActions = pendingActions

	// 运营后台线程消息按毫秒列删除；先删消息再删空线程，保证「无消息」判定读到删除后的真实消息集。
	threadMessages, err := s.deleteBefore(ctx, `DELETE FROM ops_thread_messages WHERE created_at < ?`, cutoffMillis)
	if err != nil {
		return report, err
	}
	report.OpsThreadMessages = threadMessages
	// 只删除「已无任何消息」且最后消息时间超期的运营线程，避免误删仍可回看的线程。
	threadsDeleted, err := s.deleteBefore(ctx, `DELETE FROM ops_threads
 WHERE last_message_at > 0 AND last_message_at < ?
   AND NOT EXISTS (SELECT 1 FROM ops_thread_messages m
                    WHERE m.thread_id = ops_threads.id)`, cutoffMillis)
	if err != nil {
		return report, err
	}
	report.OpsThreads = threadsDeleted

	// 运营回合埋点按毫秒列清理；只用于统计，超期即可删除。
	turnLogs, err := s.deleteBefore(ctx, `DELETE FROM ops_turn_log WHERE created_at < ?`, cutoffMillis)
	if err != nil {
		return report, err
	}
	report.OpsTurnLogs = turnLogs
	return report, nil
}

// deleteBefore 执行一条带单个时间下界参数的删除语句并返回删除行数。
func (s *Store) deleteBefore(ctx context.Context, query string, bound any) (int64, error) {
	// result 提供受影响行数；err 表示删除语句执行失败。
	result, err := s.DB.ExecContext(ctx, query, bound)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}
