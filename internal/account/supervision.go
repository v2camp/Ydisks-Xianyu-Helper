// 本文件实现账号主循环的守护决策：一次运行结束后，按「是否该重试 + 等多久」给出结论。
// 判定与接线分离：这里只有纯函数与常量，不持有锁、不读数据库、不起协程，
// 因此可以被 manager 的守护循环反复调用，也能被单元测试穷举。
package account

import "time"

// supervisionInitialDelay 是账号首次异常退出后的最短重试间隔，避免瞬时故障后立即重连刺激平台风控。
const supervisionInitialDelay = 5 * time.Second

// supervisionMaxDelay 是退避的上限；连续失败时等待时间不会超过它，保证账号最终仍会被拉起。
const supervisionMaxDelay = 5 * time.Minute

// supervisionHealthyRun 是判定「本次运行已稳定」的时长门槛：
// 单次运行至少持续这么久才视为正常服务过，下次故障从初始间隔重新退避。
const supervisionHealthyRun = 60 * time.Second

// supervisionInput 描述一次账号运行结束时的可观事实，是守护决策的全部输入。
type supervisionInput struct {
	// CtxErr 是运行上下文被取消或超时的原因；非空表示整体关停，不属于故障。
	CtxErr error
	// RunErr 是账号主循环返回的错误；nil 表示正常收束（例如账号被禁用）。
	RunErr error
	// AccountDisabled 表示数据库中该账号当前处于停用状态，属管理员意图而非故障。
	AccountDisabled bool
	// Stopping 表示该运行实例已进入停止/删除 fencing，守护必须让位给停止流程。
	Stopping bool
	// RanFor 是本次运行实际持续时长，用于判定是否已稳定运行。
	RanFor time.Duration
}

// supervisionState 是跨「运行—重启」保留的守护状态，目前只有退避进度。
type supervisionState struct {
	// Delay 是上一次故障后实际等待的时长；零值表示尚未发生过重试。
	Delay time.Duration
}

// supervisionDecision 是本次运行结束后的处置结论。
type supervisionDecision struct {
	// Retry 表示是否需要重建实例并再次运行。
	Retry bool
	// Delay 是重试前应等待的时长；Retry 为 false 时无意义。
	Delay time.Duration
}

// nextSupervision 按固定优先级判定是否重试，并在重试时推进退避曲线。
// 判定顺序：上下文取消 → 停止流程 → 账号禁用 → 正常收束 → 故障重试，
// 前四种情况一律不重试，且保持传入状态不变，便于调用方继续持有原退避进度。
func nextSupervision(state supervisionState, in supervisionInput) (supervisionDecision, supervisionState) {
	// 整体关停不是故障，重试只会拖住关闭流程。
	if in.CtxErr != nil {
		return supervisionDecision{}, state
	}
	// 停止/删除 fencing 已建立，重试会与停止流程争抢同一账号。
	if in.Stopping {
		return supervisionDecision{}, state
	}
	// 停用是管理员意图，拉起会违背「停用必须真的停」的语义。
	if in.AccountDisabled {
		return supervisionDecision{}, state
	}
	// 主循环正常返回说明已按内部策略收束，外层不再补跑。
	if in.RunErr == nil {
		return supervisionDecision{}, state
	}
	// delay 是本次故障后应等待的时长，默认取初始值。
	delay := supervisionInitialDelay
	// 只有「上次退避过」且「本次运行未达稳定门槛」时才继续翻倍，形成指数退避。
	if state.Delay > 0 && in.RanFor < supervisionHealthyRun {
		delay = state.Delay * 2
		if delay > supervisionMaxDelay {
			delay = supervisionMaxDelay
		}
	}
	return supervisionDecision{Retry: true, Delay: delay}, supervisionState{Delay: delay}
}
