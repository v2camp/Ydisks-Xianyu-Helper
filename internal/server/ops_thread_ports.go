// ops_thread_ports.go 定义运营后台线程接口消费的应用端口。
package server

import (
	"context"

	opschatapp "xianyu-go/internal/application/opschat"
)

// OpsThreadPort 定义运营后台线程接口消费的最小用例能力。
// 它不暴露数据库模型、实时 Hub 或平台通道实现。
type OpsThreadPort interface {
	// Threads 返回当前用户最近线程。
	Threads(ctx context.Context, userID int64, limit int) ([]opschatapp.Thread, error)
	// Messages 读取线程消息页。
	Messages(ctx context.Context, userID, threadID, beforeID int64, limit int) (opschatapp.ThreadMessagePage, error)
	// SendAdminMessage 向今日线程发送管理员消息。
	SendAdminMessage(ctx context.Context, userID int64, content string) (opschatapp.ThreadMessage, opschatapp.Thread, error)
	// Channels 返回通道选择器状态。
	Channels(ctx context.Context, userID int64) ([]opschatapp.ChannelStatus, error)
	// ConfirmPendingAction 确认并执行待确认动作。
	ConfirmPendingAction(ctx context.Context, userID, actionID int64) (opschatapp.PendingAction, error)
	// CancelPendingAction 取消待确认动作。
	CancelPendingAction(ctx context.Context, userID, actionID int64) (opschatapp.PendingAction, error)
	// PendingActions 返回线程内待确认动作。
	PendingActions(ctx context.Context, userID, threadID int64, limit int) ([]opschatapp.PendingAction, error)
	// CancelTurn 取消指定线程的在途回合；没有在途回合时返回 ErrTurnNotRunning。
	CancelTurn(ctx context.Context, userID, threadID int64) error
}
