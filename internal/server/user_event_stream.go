// user_event_stream.go 提供登录用户 WebSocket 的统一生命周期：
// 会话校验、读循环、空闲授权检查、provider 帧合并与清理。
// 聊天与运营 Agent 只实现自己的 userEventProvider，不复制连接管理逻辑。
package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	accountapp "xianyu-go/internal/application/account"
	chatapp "xianyu-go/internal/application/chat"
	"xianyu-go/internal/auth"
)

// userEventStreamMergedBuffer 是统一写出通道的缓冲帧数；写满时转发协程阻塞，避免丢弃实时事件。
const userEventStreamMergedBuffer = 128

// userEventStreamProviderBuffer 是单个 provider 转发通道的缓冲帧数；写满时该 provider 转发协程阻塞。
const userEventStreamProviderBuffer = 128

// userEventStreamReadLimit 是客户端单帧最大字节数，超出即断开，防止恶意大帧占用内存。
const userEventStreamReadLimit = 8 << 10

// userEventStreamValidationInterval 是空闲连接重新校验本地管理会话的周期。
const userEventStreamValidationInterval = 5 * time.Second

// userEventStreamValidationTimeout 是单次本地会话校验的最长等待时间，不触发平台调用。
const userEventStreamValidationTimeout = 3 * time.Second

// userEventProvider 是统一 WS 的事件来源；实现方负责把领域事件编码为原始 JSON 帧。
type userEventProvider interface {
	// Subscribe 按用户订阅并返回帧通道与幂等取消函数；取消函数必须等待其转发协程退出。
	Subscribe(ctx context.Context, userID int64) (<-chan json.RawMessage, func(), error)
}

// serveUserEventStream 处理一个已登录用户的 WebSocket，合并多个 provider 的帧。
// 生命周期归属：读协程、转发协程与本函数都在返回前等待退出，不会遗留后台任务。
func (s *Server) serveUserEventStream(w http.ResponseWriter, r *http.Request, providers ...userEventProvider) {
	// sess 是认证中间件注入的当前管理用户身份，用于本地会话与账号归属校验。
	sess := auth.SessionFromContext(r.Context())
	// sessionCookie 是本地管理会话标识的载体，缺失表示未登录或已被清理。
	sessionCookie, cookieErr := r.Cookie(auth.CookieName)
	if cookieErr != nil || strings.TrimSpace(sessionCookie.Value) == "" {
		writeErr(w, http.StatusUnauthorized, "管理会话已失效")
		return
	}
	// sessionID 是后续每次写帧前校验的本地管理会话标识，不包含闲鱼凭证。
	sessionID := sessionCookie.Value
	// validateSession 在数据库边界内重新确认管理会话，最长等待三秒且不会触发平台调用。
	validateSession := func(parent context.Context) error {
		// checkCtx 和 checkCancel 将单次本地授权查询限制为三秒。
		checkCtx, checkCancel := context.WithTimeout(parent, userEventStreamValidationTimeout)
		defer checkCancel()
		return s.authenticationApplication().ValidateSession(checkCtx, sessionID, sess.UserID)
	}
	// validationErr 保存连接建立前的本地授权检查结果。
	if validationErr := validateSession(r.Context()); validationErr != nil {
		writeErr(w, http.StatusUnauthorized, "管理会话已失效")
		return
	}
	// subscriptions 保存全部 provider 的帧通道，顺序与 providers 一致。
	subscriptions := make([]<-chan json.RawMessage, 0, len(providers))
	// unsubscribes 保存与 subscriptions 一一对应的幂等取消函数。
	unsubscribes := make([]func(), 0, len(providers))
	for _, provider := range providers { // provider 是当前待订阅的事件来源。
		if provider == nil {
			continue
		}
		// frames、unsubscribe、err 保存单个 provider 的帧通道、取消函数与订阅错误。
		frames, unsubscribe, err := provider.Subscribe(r.Context(), sess.UserID)
		if err != nil {
			for _, stop := range unsubscribes { // stop 是已建立订阅的幂等取消函数。
				stop()
			}
			// 订阅不可用按 503 处理，其余仓储或实现错误按 500 处理，保持既有聊天 WS 语义。
			if errors.Is(err, chatapp.ErrSubscriptionUnavailable) {
				writeErr(w, http.StatusServiceUnavailable, "实时事件服务未启用")
			} else {
				writeErr(w, http.StatusInternalServerError, "订阅实时事件失败")
			}
			return
		}
		subscriptions = append(subscriptions, frames)
		unsubscribes = append(unsubscribes, unsubscribe)
	}
	// conn 是完成握手的 WebSocket 连接；Accept 失败时由上层中间件决定响应。
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{CompressionMode: websocket.CompressionContextTakeover})
	if err != nil {
		for _, stop := range unsubscribes { // stop 是已建立订阅的幂等取消函数。
			stop()
		}
		return
	}
	// ctx 是本连接全部协程的取消源，连接关闭或请求结束时统一取消。
	ctx, cancel := context.WithCancel(r.Context())
	conn.SetReadLimit(userEventStreamReadLimit)
	// readerWG 等待读取协程退出，避免请求返回时遗留后台任务。
	var readerWG sync.WaitGroup
	readerWG.Add(1)
	go func() {
		defer readerWG.Done()
		for {
			if // readErr 是客户端关闭、取消或读超限导致的读取结束原因。
			_, _, readErr := conn.Read(ctx); readErr != nil {
				cancel()
				return
			}
		}
	}()
	// merged 是全部 provider 帧的单一消费通道，由转发协程按到达顺序写入。
	merged := make(chan json.RawMessage, userEventStreamMergedBuffer)
	// forwardWG 等待全部 provider 转发协程退出。
	var forwardWG sync.WaitGroup
	for _, frames := range subscriptions { // frames 是当前 provider 的帧通道。
		forwardWG.Add(1)
		go func(frames <-chan json.RawMessage) {
			defer forwardWG.Done()
			for {
				select {
				case <-ctx.Done():
					return
				case frame, ok := <-frames: // frame、ok 是 provider 帧与通道是否仍打开。
					if !ok {
						return
					}
					select {
					case merged <- frame:
					case <-ctx.Done():
						return
					}
				}
			}
		}(frames)
	}
	// mergedDone 在全部转发协程退出且 merged 关闭后关闭，保证写出循环不会读到半关闭通道。
	mergedDone := make(chan struct{})
	go func() {
		defer close(mergedDone)
		forwardWG.Wait()
		close(merged)
	}()
	// cleanup 统一负责取消请求、关闭 WebSocket、等待读协程与转发协程、释放 provider 订阅。
	cleanup := func() {
		cancel()
		_ = conn.Close(websocket.StatusNormalClosure, "")
		readerWG.Wait()
		forwardWG.Wait()
		<-mergedDone
		for _, stop := range unsubscribes { // stop 是已建立订阅的幂等取消函数。
			stop()
		}
	}
	defer cleanup()
	// validationErr 保存 ready 写出前的授权检查结果。
	if validationErr := validateSession(ctx); validationErr != nil {
		closeInvalidSession(conn, validationErr)
		return
	}
	if // readyErr 是 ready 握手帧写出失败的原因，客户端已断开时直接结束。
	readyErr := wsjson.Write(ctx, conn, map[string]any{"type": "ready", "at": time.Now().UTC().UnixMilli()}); readyErr != nil {
		return
	}
	// validationTicker 每五秒检查一次空闲连接的管理会话截止时间。
	validationTicker := time.NewTicker(userEventStreamValidationInterval)
	defer validationTicker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-validationTicker.C:
			// validationErr 保存空闲连接定时授权检查结果。
			if validationErr := validateSession(ctx); validationErr != nil {
				closeInvalidSession(conn, validationErr)
				return
			}
		case frame, ok := <-merged: // frame、ok 是合并后的帧与通道是否已关闭。
			if !ok {
				return
			}
			// validationErr 保存业务帧写出前的授权检查结果。
			if validationErr := validateSession(ctx); validationErr != nil {
				closeInvalidSession(conn, validationErr)
				return
			}
			if // frameErr 是业务帧写出失败的原因，客户端已断开时直接结束。
			frameErr := conn.Write(ctx, websocket.MessageText, frame); frameErr != nil {
				return
			}
		}
	}
}

// closeInvalidSession 按会话失效类型关闭 WebSocket，区分策略违规与内部校验失败。
func closeInvalidSession(conn *websocket.Conn, err error) {
	if errors.Is(err, accountapp.ErrSessionInvalid) {
		_ = conn.Close(websocket.StatusPolicyViolation, "session_invalid")
		return
	}
	_ = conn.Close(websocket.StatusInternalError, "session_validation_failed")
}

// chatEventProvider 把聊天应用事件编码为统一 WS 帧，并保留账号归属过滤。
type chatEventProvider struct {
	// server 是聊天应用服务与归属校验能力的持有者。
	server *Server
}

// chatEventProvider 返回聊天事件 provider，供旧版聊天 WS 与统一 WS 端点共用。
func (s *Server) chatEventProvider() userEventProvider {
	return chatEventProvider{server: s}
}

// Subscribe 订阅当前用户的聊天事件并逐帧编码；取消函数等待转发协程退出。
func (p chatEventProvider) Subscribe(ctx context.Context, userID int64) (<-chan json.RawMessage, func(), error) {
	// events、unsubscribe、err 是聊天应用服务返回的领域事件通道、清理函数与订阅错误。
	events, unsubscribe, err := p.server.chatApplication().Subscribe(ctx, userID)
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
	go func() {
		defer close(done)
		defer close(output)
		for {
			select {
			case <-forwardCtx.Done():
				return
			case event, ok := <-events: // event、ok 是聊天领域事件与通道是否仍打开。
				if !ok {
					return
				}
				// accountID、consistent 保存事件关联账号与消息/会话账号一致性。
				accountID, consistent := chatEventAccountID(event)
				if !consistent {
					continue
				}
				if accountID != "" {
					// owned、ownershipErr 保存事件账号归属校验结果；查询失败按无权处理。
					owned, ownershipErr := p.server.chatApplication().OwnsAccount(forwardCtx, userID, accountID)
					if ownershipErr != nil || !owned {
						continue
					}
				}
				// encoded、marshalErr 保存统一 WS 使用的 snake_case 事件帧与编码错误。
				encoded, marshalErr := json.Marshal(newChatEventDTOFromApplication(event))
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

// chatEventAccountID 提取事件关联账号；消息与会话账号不一致时返回 consistent=false。
func chatEventAccountID(event chatapp.Event) (string, bool) {
	// accountID 是当前事件可用于归属校验的非敏感账号标识。
	accountID := ""
	if event.Message != nil {
		accountID = event.Message.AccountID
	}
	if event.Session != nil {
		if accountID != "" && event.Session.AccountID != "" && accountID != event.Session.AccountID {
			return "", false
		}
		if accountID == "" {
			accountID = event.Session.AccountID
		}
	}
	return accountID, true
}
