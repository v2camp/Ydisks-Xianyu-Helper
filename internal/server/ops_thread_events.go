// ops_thread_events.go 把运营线程实时事件编码为统一 WS 帧。
package server

import (
	"context"
	"encoding/json"
	"errors"
	"sync"

	opschatapp "xianyu-go/internal/application/opschat"
	"xianyu-go/internal/realtime"
)

// opsThreadEventProvider 是运营线程事件到统一 WS 帧的适配器。
type opsThreadEventProvider struct {
	// hub 是运营线程实时事件 Hub；nil 表示该部署未启用。
	hub *realtime.Hub[opschatapp.ThreadEvent]
}

// 编译期断言：运营线程事件适配器满足统一 WS provider 契约。
var _ userEventProvider = opsThreadEventProvider{}

// Subscribe 订阅当前用户的线程事件并逐帧编码；取消函数等待转发协程退出。
func (p opsThreadEventProvider) Subscribe(ctx context.Context, userID int64) (<-chan json.RawMessage, func(), error) {
	if p.hub == nil {
		return nil, nil, errors.New("运营线程事件未启用")
	}
	// events、unsubscribe、err 是 Hub 返回的领域事件通道、幂等取消函数与订阅错误。
	events, unsubscribe, err := p.hub.Subscribe(userID)
	if err != nil {
		return nil, nil, err
	}
	// forwardCtx 控制本 provider 的编码转发协程生命周期，独立于统一连写的 ctx。
	forwardCtx, cancelForward := context.WithCancel(ctx)
	// output 是编码后的 JSON 帧通道，供统一事件流合并。
	output := make(chan json.RawMessage, userEventStreamProviderBuffer)
	// done 在转发协程退出后关闭，取消函数据此等待全部后台工作结束。
	done := make(chan struct{})
	// once 保证取消逻辑只执行一次，满足重复关停幂等要求。
	var once sync.Once
	// stop 幂等取消订阅并等待转发协程退出，返回时不再有本 provider 的后台任务。
	stop := func() {
		once.Do(func() {
			cancelForward()
			unsubscribe()
		})
		<-done
	}
	// 转发协程归属本订阅，随 forwardCtx 取消或 Hub 通道关闭而退出并关闭 done 与 output。
	go func() {
		defer close(done)
		defer close(output)
		for {
			select {
			case <-forwardCtx.Done():
				return
			case event, ok := <-events: // event、ok 是线程领域事件与通道是否仍打开。
				if !ok {
					return
				}
				// encoded、marshalErr 保存统一 WS 帧的编码结果与编码错误。
				encoded, marshalErr := json.Marshal(newOpsThreadEventFrame(event))
				if marshalErr != nil {
					continue
				}
				select {
				case output <- encoded:
				case <-forwardCtx.Done():
					return
				}
			}
		}
	}()
	return output, stop, nil
}

// newOpsThreadEventFrame 构造统一 WS 的运营事件帧。
func newOpsThreadEventFrame(event opschatapp.ThreadEvent) map[string]any {
	// frame 是携带事件类型与线程主键的 frame；消息类事件再附加消息 DTO。
	frame := map[string]any{"type": event.Type, "thread_id": event.ThreadID}
	if event.Message != nil {
		frame["message"] = newOpsThreadMessageDTO(*event.Message)
	}
	if event.PendingAction != nil {
		frame["pending_action"] = newOpsPendingActionDTO(*event.PendingAction)
	}
	// 运行状态事件必须携带 status，否则前端无法结束「Agent 正在处理」状态。
	if event.Status != "" {
		frame["status"] = event.Status
	}
	// 增量事件携带累积正文与序号；前端按 seq 丢弃过期帧，收到落库消息即替换临时气泡。
	if event.Delta != "" {
		frame["delta"] = event.Delta
		frame["seq"] = event.Seq
	}
	// 工具过程事件携带脱敏后的步骤快照，供前端折叠展示。
	if event.Tool != nil {
		frame["tool"] = map[string]any{
			"name":           event.Tool.Name,
			"call_id":        event.Tool.CallID,
			"args_summary":   event.Tool.ArgsSummary,
			"result_summary": event.Tool.ResultSummary,
			"status":         event.Tool.Status,
			"duration_ms":    event.Tool.DurationMS,
		}
	}
	return frame
}

// opsThreadEvents 返回运营线程实时事件 Hub；未装配时返回 nil。
func (server *Server) opsThreadEvents() *realtime.Hub[opschatapp.ThreadEvent] {
	return server.applicationServiceSet().opsThreadEvents
}
