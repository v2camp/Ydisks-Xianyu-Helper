// ops_thread_proposal.go 向运行时暴露运营线程动作提议端口。
package composition

import opschatapp "xianyu-go/internal/application/opschat"

// OpsThreadProposals 返回运营线程动作提议端口；未装配时返回 nil 接口。
func (services *Services) OpsThreadProposals() opschatapp.ProposalPort {
	if services == nil || services.opsThreads == nil {
		return nil
	}
	return services.opsThreads
}
