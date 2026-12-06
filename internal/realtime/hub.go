// Package realtime 提供按用户隔离的进程内事件 Hub。
// 消费方各自实例化 Hub[T]，避免不同领域的事件类型互相污染。
package realtime

import (
	"errors"
	"sync"
)

// ErrHubClosed 表示 Hub 已关闭，不能再订阅或发布。
var ErrHubClosed = errors.New("实时事件 Hub 已关闭")

// subscriberBuffer 是单个订阅者的有界队列长度；写满即判定为慢消费者并移除。
const subscriberBuffer = 128

// subscriber 是一个用户的订阅句柄。
type subscriber[T any] struct {
	// events 是向订阅者发送的有界事件队列。
	events chan T
}

// Hub 是按用户隔离的泛型事件 Hub；零值不可用，必须用 NewHub 构造。
// 并发约束：mu 只保护 subscribers 与 closed；发布时持锁仅做非阻塞入队。
type Hub[T any] struct {
	// mu 保护 subscribers 与 closed。
	mu sync.Mutex
	// subscribers 是用户标识到该用户全部订阅的映射。
	subscribers map[int64]map[uint64]*subscriber[T]
	// nextID 是订阅句柄的自增标识。
	nextID uint64
	// closed 表示 Hub 已关闭。
	closed bool
}

// NewHub 构造一个可用的 Hub。
func NewHub[T any]() *Hub[T] {
	return &Hub[T]{subscribers: make(map[int64]map[uint64]*subscriber[T])}
}

// Subscribe 为指定用户创建订阅，返回只读事件通道与幂等取消函数。
func (h *Hub[T]) Subscribe(userID int64) (<-chan T, func(), error) {
	if h == nil {
		return nil, nil, ErrHubClosed
	}
	if userID <= 0 {
		return nil, nil, errors.New("实时事件订阅缺少用户标识")
	}
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return nil, nil, ErrHubClosed
	}
	h.nextID++
	// id 是本次订阅在同用户订阅组内的唯一句柄。
	id := h.nextID
	// sub 保存本次订阅的有界事件队列。
	sub := &subscriber[T]{events: make(chan T, subscriberBuffer)}
	if h.subscribers[userID] == nil {
		h.subscribers[userID] = make(map[uint64]*subscriber[T])
	}
	h.subscribers[userID][id] = sub
	h.mu.Unlock()
	// once 保证取消函数可被重复调用而只执行一次清理。
	var once sync.Once
	// cancel 从 Hub 摘除本次订阅并关闭事件通道，可安全重复调用。
	cancel := func() {
		once.Do(func() {
			h.mu.Lock()
			// group 是该用户当前的全部订阅；ok 表示该用户仍有订阅。
			if group, ok := h.subscribers[userID]; ok {
				// current 是本次订阅句柄；ok 表示它仍未被移除。
				if current, ok := group[id]; ok {
					delete(group, id)
					close(current.events)
				}
				if len(group) == 0 {
					delete(h.subscribers, userID)
				}
			}
			h.mu.Unlock()
		})
	}
	return sub.events, cancel, nil
}

// Publish 向指定用户的全部订阅非阻塞投递事件；写满的订阅被移除并关闭。
func (h *Hub[T]) Publish(userID int64, event T) {
	if h == nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return
	}
	// group 是目标用户当前的全部订阅；ok 表示该用户仍有订阅。
	group, ok := h.subscribers[userID]
	if !ok {
		return
	}
	// id 是订阅句柄；sub 是该句柄的事件队列。
	for id, sub := range group {
		select {
		case sub.events <- event:
		default:
			delete(group, id)
			close(sub.events)
		}
	}
	if len(group) == 0 {
		delete(h.subscribers, userID)
	}
}

// Close 关闭全部订阅并拒绝后续订阅与发布；可重复调用。
func (h *Hub[T]) Close() {
	if h == nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return
	}
	h.closed = true
	// userID 是订阅归属用户；group 是该用户的全部订阅。
	for userID, group := range h.subscribers {
		// id 是订阅句柄；sub 是该句柄的事件队列。
		for id, sub := range group {
			delete(group, id)
			close(sub.events)
		}
		delete(h.subscribers, userID)
	}
}
