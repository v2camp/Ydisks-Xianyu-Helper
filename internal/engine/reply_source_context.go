// reply_source_context.go 把引擎侧回复来源沿发送上下文传给出站旁路。
package engine

import (
	"context"
	"strings"
)

// replySourceContextKey 是回复来源在出站发送上下文中的私有键，避免与其它 context 值冲突。
type replySourceContextKey struct{}

// WithReplySource 把引擎侧回复来源写入发送上下文，供出站旁路标注消息来源。
// source 沿用 ReplyResult.Source 的取值（API/关键词/PLUGIN/AI/默认），空串表示未声明。
func WithReplySource(ctx context.Context, source string) context.Context {
	return context.WithValue(ctx, replySourceContextKey{}, strings.TrimSpace(source))
}

// ReplySourceFromContext 读取发送上下文里的回复来源；缺失时返回空串。
// 调用方必须把空串当作「无法判定」，不得回落到人工来源。
func ReplySourceFromContext(ctx context.Context) string {
	// source 和 _ 保存上下文中的来源值与类型断言结果。
	source, _ := ctx.Value(replySourceContextKey{}).(string)
	return source
}
