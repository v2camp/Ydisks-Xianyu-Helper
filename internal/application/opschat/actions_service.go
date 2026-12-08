// actions_service.go 实现运营写动作的提议、确认、取消、免授权与审计编排。
package opschat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"xianyu-go/internal/capability"
)

// actionOutcome 是动作终态与审计字段。
type actionOutcome struct {
	// status 是动作终态。
	status string
	// resultSummary 是结果摘要。
	resultSummary string
	// auditDecision 是审计决策。
	auditDecision string
	// auditResult 是审计结果。
	auditResult string
	// errorKind 是稳定错误标签。
	errorKind string
}

// Propose 创建待确认动作；免授权开启时原子抢占并异步执行。
func (s *ThreadService) Propose(ctx context.Context, input ProposalInput) (ProposalResult, error) {
	if s == nil || s.repository == nil || s.actions == nil || s.executor == nil || s.policy == nil {
		return ProposalResult{}, ErrActionUnavailable
	}
	if input.UserID <= 0 || input.ThreadID <= 0 || !WriteToolAllowed(input.ToolName) {
		return ProposalResult{}, ErrActionNotAllowed
	}
	// threadErr 是线程归属校验结果；读取失败统一按不存在处理。
	if _, threadErr := s.repository.GetThread(ctx, input.UserID, input.ThreadID); threadErr != nil {
		return ProposalResult{}, ErrThreadNotFound
	}
	// decision、risk、evalErr 是未确认求值结论、危险等级与求值错误。
	decision, risk, evalErr := s.policy.Evaluate(ctx, input.UserID, input.ToolName, false)
	if evalErr != nil {
		return ProposalResult{}, evalErr
	}
	if decision != capability.DecisionRequireConfirm && decision != capability.DecisionAllow {
		return ProposalResult{}, ErrActionDenied
	}
	// argumentsJSON、marshalErr 是严格校验后的参数 JSON 与编码错误。
	argumentsJSON, marshalErr := json.Marshal(input.Arguments)
	if marshalErr != nil || len(argumentsJSON) > maxActionArgumentsBytes {
		return ProposalResult{}, ErrInvalidActionArguments
	}
	// now 是本次创建时刻。
	now := s.now()
	// action、createErr 是新建的待确认动作与写入错误。
	action, createErr := s.actions.CreatePendingAction(ctx, PendingAction{
		UserID: input.UserID, ThreadID: input.ThreadID, ToolName: input.ToolName,
		ArgumentsJSON: string(argumentsJSON), Summary: summarizeAction(input.ToolName, input.Arguments),
		Risk: risk, Status: PendingActionPending, CreatedAt: now.UnixMilli(),
		ExpiresAt: now.Add(pendingActionTTL).UnixMilli(),
	}, now.UnixMilli())
	if createErr != nil {
		return ProposalResult{}, createErr
	}
	// message、appendErr 是关联动作的系统消息与写入错误。
	message, _, appendErr := s.repository.AppendMessage(ctx, input.UserID, ThreadMessage{
		ThreadID: input.ThreadID, Actor: "system", SourceChannel: "web", Direction: "outbound",
		Content: "待确认动作：" + action.Summary, Status: "sent", PendingActionID: action.ID,
	}, now.UnixMilli())
	if appendErr != nil {
		// 消息落库失败时取消刚创建的动作，避免留下无来源的待确认项。
		_, _ = s.actions.CancelPendingAction(ctx, input.UserID, action.ID, s.now().UnixMilli())
		return ProposalResult{}, appendErr
	}
	if s.publisher != nil {
		s.publisher.Publish(input.UserID, ThreadEvent{Type: "ops.message", ThreadID: input.ThreadID, Message: &message})
	}
	s.publishPendingAction(input.UserID, action)
	// 待确认动作是远程通道唯一能感知的写操作入口：推送里带上编号与文本确认方式。
	s.pushEvent(ctx, OpsPushEvent{
		UserID: input.UserID, ThreadID: input.ThreadID, Kind: OpsPushAction,
		Title: fmt.Sprintf("待确认动作 #%d", action.ID),
		Body:  fmt.Sprintf("%s（风险 %s）\n%s\n回复「确认 %d」执行，回复「取消 %d」驳回。", action.ToolName, action.Risk, action.Summary, action.ID, action.ID),
	})
	// result 是提议结果；默认等待管理员确认。
	result := ProposalResult{Action: action}
	if !s.autoApproveOn(ctx, input.UserID) {
		return result, nil
	}
	// autoDecision、autoErr 是免授权求值结论与求值错误；只有 allow 才自动执行。
	autoDecision, _, autoErr := s.policy.Evaluate(ctx, input.UserID, action.ToolName, true)
	if autoErr != nil || autoDecision != capability.DecisionAllow {
		return result, nil
	}
	// actionCtx、started 是后台动作上下文与登记结果。
	actionCtx, started := s.startAction()
	if !started {
		return result, nil
	}
	// claimed、claimErr 是抢占后的动作与抢占错误；免授权只允许抢占一次。
	claimed, claimErr := s.actions.ClaimPendingAction(ctx, input.UserID, action.ID, s.now().UnixMilli())
	if claimErr != nil {
		s.finishAction()
		return result, nil
	}
	result.Action = claimed
	result.AutoApproved = true
	s.publishPendingAction(input.UserID, claimed)
	// 匿名函数：在后台执行已抢占动作，结束时释放等待登记。
	go func() {
		defer s.finishAction()
		s.executeClaimed(actionCtx, input.UserID, claimed, ActionDecisionAutoApproved)
	}()
	return result, nil
}

// ConfirmPendingAction 原子确认并执行动作。
func (s *ThreadService) ConfirmPendingAction(ctx context.Context, userID, actionID int64) (PendingAction, error) {
	if s == nil || s.actions == nil || s.executor == nil || s.policy == nil {
		return PendingAction{}, ErrActionUnavailable
	}
	// claimed、claimErr 是原子抢占后的动作与抢占错误。
	claimed, claimErr := s.actions.ClaimPendingAction(ctx, userID, actionID, s.now().UnixMilli())
	if claimErr != nil {
		if errors.Is(claimErr, ErrPendingActionExpired) {
			// action、getErr 是过期动作快照与读取错误；读取成功才补写审计。
			action, getErr := s.actions.GetPendingAction(ctx, userID, actionID)
			if getErr == nil {
				s.finishClaimed(action, actionOutcome{
					status: PendingActionExpired, resultSummary: "动作已过期，未执行",
					auditDecision: ActionDecisionDenied, auditResult: "failed", errorKind: "expired",
				})
			}
		}
		return PendingAction{}, claimErr
	}
	s.publishPendingAction(userID, claimed)
	// decision、evalErr 是已确认求值结论与求值错误；只有 allow 才执行。
	decision, _, evalErr := s.policy.Evaluate(ctx, userID, claimed.ToolName, true)
	if evalErr != nil || decision != capability.DecisionAllow {
		return s.finishClaimed(claimed, actionOutcome{
			status: PendingActionFailed, resultSummary: "未获授权执行",
			auditDecision: ActionDecisionDenied, auditResult: "failed", errorKind: "policy_denied",
		}), nil
	}
	return s.executeClaimed(ctx, userID, claimed, ActionDecisionConfirmed), nil
}

// CancelPendingAction 取消待确认动作，不执行任何工具。
func (s *ThreadService) CancelPendingAction(ctx context.Context, userID, actionID int64) (PendingAction, error) {
	if s == nil || s.actions == nil {
		return PendingAction{}, ErrActionUnavailable
	}
	// cancelled、cancelErr 是原子取消后的动作与取消错误。
	cancelled, cancelErr := s.actions.CancelPendingAction(ctx, userID, actionID, s.now().UnixMilli())
	if cancelErr != nil {
		if errors.Is(cancelErr, ErrPendingActionExpired) {
			// action、getErr 是过期动作快照与读取错误；读取成功才补写审计。
			action, getErr := s.actions.GetPendingAction(ctx, userID, actionID)
			if getErr == nil {
				s.finishClaimed(action, actionOutcome{
					status: PendingActionExpired, resultSummary: "动作已过期，未执行",
					auditDecision: ActionDecisionDenied, auditResult: "failed", errorKind: "expired",
				})
			}
		}
		return PendingAction{}, cancelErr
	}
	return s.finishClaimed(cancelled, actionOutcome{
		status: PendingActionCancelled, resultSummary: "已取消",
		auditDecision: ActionDecisionDenied, auditResult: "failed", errorKind: "cancelled",
	}), nil
}

// PendingActions 返回线程内的待确认动作。
func (s *ThreadService) PendingActions(ctx context.Context, userID, threadID int64, limit int) ([]PendingAction, error) {
	if s == nil || s.actions == nil {
		return nil, ErrActionUnavailable
	}
	// threadErr 是线程归属校验结果；读取失败统一按不存在处理。
	if _, threadErr := s.repository.GetThread(ctx, userID, threadID); threadErr != nil {
		return nil, ErrThreadNotFound
	}
	return s.actions.ListPendingActions(ctx, userID, threadID, limit)
}

// executeClaimed 执行已抢占动作并写入终态。
func (s *ThreadService) executeClaimed(ctx context.Context, userID int64, action PendingAction, decision string) PendingAction {
	// execCtx、cancel 是单次动作执行预算与取消函数。
	execCtx, cancel := context.WithTimeout(ctx, actionExecutionTimeout)
	defer cancel()
	// args 是动作参数。
	var args map[string]any
	// unmarshalErr 是参数 JSON 解析错误。
	if unmarshalErr := json.Unmarshal([]byte(action.ArgumentsJSON), &args); unmarshalErr != nil {
		return s.finishClaimed(action, actionOutcome{
			status: PendingActionFailed, resultSummary: "动作参数无法解析",
			auditDecision: ActionDecisionDenied, auditResult: "failed", errorKind: "invalid_arguments",
		})
	}
	// payload、execErr 是工具结果与执行错误。
	payload, execErr := s.executor.ExecuteTool(execCtx, userID, action.ToolName, args)
	if execErr != nil {
		return s.finishClaimed(action, actionOutcome{
			status:        PendingActionFailed,
			resultSummary: truncateActionText("执行失败："+execErr.Error(), maxActionResultRunes),
			auditDecision: decision, auditResult: "failed", errorKind: classifyActionError(execErr),
		})
	}
	return s.finishClaimed(action, actionOutcome{
		status: PendingActionSucceeded, resultSummary: summarizeToolResult(payload),
		auditDecision: decision, auditResult: "succeeded",
	})
}

// finishClaimed 写入动作终态、审计、结果消息与实时事件。
func (s *ThreadService) finishClaimed(action PendingAction, outcome actionOutcome) PendingAction {
	// finalizeCtx、cancel 是终态写入预算与取消函数，避免请求取消导致动作卡在 confirmed。
	finalizeCtx, cancel := context.WithTimeout(s.finalizeBaseContext(), 10*time.Second)
	defer cancel()
	// at 是本次终态写入时刻。
	at := s.now().UnixMilli()
	_ = s.actions.FinishPendingAction(finalizeCtx, action.ID, outcome.status, outcome.resultSummary, at)
	_ = s.actions.AppendActionAudit(finalizeCtx, ActionAudit{
		UserID: action.UserID, ThreadID: action.ThreadID, PendingActionID: action.ID,
		ToolName: action.ToolName, ArgumentsJSON: action.ArgumentsJSON, Risk: action.Risk,
		Decision: outcome.auditDecision, Result: outcome.auditResult, ErrorKind: outcome.errorKind,
	}, at)
	action.Status = outcome.status
	action.ResultSummary = outcome.resultSummary
	action.ResolvedAt = at
	// message、appendErr 是动作结果消息与写入错误。
	message, _, appendErr := s.repository.AppendMessage(finalizeCtx, action.UserID, ThreadMessage{
		ThreadID: action.ThreadID, Actor: "system", SourceChannel: "web", Direction: "outbound",
		Content: actionOutcomeText(action, outcome), Status: actionMessageStatus(outcome.status), PendingActionID: action.ID,
	}, at)
	if appendErr == nil && s.publisher != nil {
		s.publisher.Publish(action.UserID, ThreadEvent{Type: "ops.message", ThreadID: action.ThreadID, Message: &message})
	}
	s.publishPendingAction(action.UserID, action)
	return action
}

// publishPendingAction 推送动作状态事件。
func (s *ThreadService) publishPendingAction(userID int64, action PendingAction) {
	if s.publisher == nil {
		return
	}
	s.publisher.Publish(userID, ThreadEvent{Type: "ops.pending_action", ThreadID: action.ThreadID, PendingAction: &action})
}

// autoApproveOn 读取免授权开关；错误按关闭处理。
func (s *ThreadService) autoApproveOn(ctx context.Context, userID int64) bool {
	if s.autoApprove == nil {
		return false
	}
	// enabled、err 是开关状态与读取错误。
	enabled, err := s.autoApprove.AutoApprove(ctx, userID)
	return err == nil && enabled
}

// finalizeBaseContext 返回终态写入使用的根上下文。
func (s *ThreadService) finalizeBaseContext() context.Context {
	if s.actionsRuntime != nil {
		return s.actionsRuntime.ctx
	}
	return context.Background()
}

// actionOutcomeText 生成结果消息正文。
func actionOutcomeText(action PendingAction, outcome actionOutcome) string {
	switch outcome.status {
	case PendingActionSucceeded:
		return "动作执行成功：" + outcome.resultSummary
	case PendingActionFailed:
		return "动作执行失败：" + outcome.resultSummary
	case PendingActionCancelled:
		return "已取消动作：" + action.Summary
	case PendingActionExpired:
		return "动作已过期，未执行：" + action.Summary
	default:
		return "动作状态更新：" + action.Summary
	}
}

// actionMessageStatus 把动作状态映射为消息状态。
func actionMessageStatus(status string) string {
	if status == PendingActionFailed {
		return "failed"
	}
	return "sent"
}

// classifyActionError 把执行错误归类为稳定标签。
func classifyActionError(err error) string {
	switch {
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled):
		return "timeout"
	default:
		return "tool_error"
	}
}
