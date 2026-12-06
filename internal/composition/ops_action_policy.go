// ops_action_policy.go 把能力目录与工具危险等级表投影为运营写动作策略。
package composition

import (
	"context"
	"strings"

	opschatapp "xianyu-go/internal/application/opschat"
	settingsapp "xianyu-go/internal/application/settings"
	"xianyu-go/internal/capability"
)

// opsActionPolicy 是运营 Web 写动作的策略实现。
type opsActionPolicy struct {
	// catalog 是平台能力目录。
	catalog *capability.Catalog
	// risks 是工具危险等级标注表。
	risks *capability.ToolRiskTable
}

// 编译期断言：动作策略覆盖应用层端口。
var _ opschatapp.ActionPolicy = (*opsActionPolicy)(nil)

// newOpsActionPolicy 构造动作策略；目录或等级表构造失败时返回错误。
func newOpsActionPolicy() (*opsActionPolicy, error) {
	// catalog、catalogErr 是平台能力目录与构造错误。
	catalog, catalogErr := capability.PlatformCatalog()
	if catalogErr != nil {
		return nil, catalogErr
	}
	// risks、risksErr 是工具危险等级表与构造错误。
	risks, risksErr := capability.PlatformToolRisks()
	if risksErr != nil {
		return nil, risksErr
	}
	return &opsActionPolicy{catalog: catalog, risks: risks}, nil
}

// Evaluate 求值一个写动作；未列入运营白名单或未登记等级的工具一律拒绝。
func (p *opsActionPolicy) Evaluate(_ context.Context, userID int64, toolName string, confirmed bool) (capability.Decision, capability.Risk, error) {
	if p == nil || p.catalog == nil || p.risks == nil {
		return capability.DecisionDeny, "", nil
	}
	if !opschatapp.WriteToolAllowed(toolName) {
		return capability.DecisionDeny, "", nil
	}
	// risk、ok 是标注表命中的危险等级。
	risk, ok := p.risks.Lookup(toolName)
	if !ok {
		return capability.DecisionDeny, "", nil
	}
	// decision 是唯一权限求值点的结论。
	decision := capability.Evaluate(p.catalog, capability.Request{
		Principal:  capability.Principal{Kind: capability.PrincipalOpsAgentWeb, UserID: userID},
		Capability: toolName,
		Confirmed:  confirmed,
	})
	return decision, risk, nil
}

// opsAutoApproveReader 从用户设置读取免授权开关。
type opsAutoApproveReader struct {
	// settings 是用户设置应用服务；nil 时按关闭处理。
	settings *settingsapp.Service
}

// 编译期断言：免授权读取器覆盖应用层端口。
var _ opschatapp.AutoApproveReader = opsAutoApproveReader{}

// newOpsAutoApproveReader 构造免授权读取器。
func newOpsAutoApproveReader(settings *settingsapp.Service) opsAutoApproveReader {
	return opsAutoApproveReader{settings: settings}
}

// AutoApprove 返回开关是否开启；读取失败按关闭处理。
func (r opsAutoApproveReader) AutoApprove(ctx context.Context, userID int64) (bool, error) {
	if r.settings == nil {
		return false, nil
	}
	// value、err 是用户设置原文与读取错误。
	value, err := r.settings.GetUser(ctx, userID, opschatapp.AutoApproveSettingKey)
	if err != nil {
		return false, nil
	}
	// text 是收敛后的开关值。
	text := strings.TrimSpace(value)
	return strings.EqualFold(text, "true") || text == "1", nil
}
