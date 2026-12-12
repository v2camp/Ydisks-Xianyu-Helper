package composition

import (
	"fmt"

	"xianyu-go/internal/adapter"
	accountapp "xianyu-go/internal/application/account"
)

// accountProfileServices 汇总账号资料、长登录、设置与摘要四个应用用例。
type accountProfileServices struct {
	// profile 是账号资料刷新用例。
	profile *accountapp.ProfileService
	// longLogin 是账号长登录用例。
	longLogin *accountapp.LongLoginService
	// settings 是账号设置用例。
	settings *accountapp.SettingsService
	// summaries 是账号摘要用例。
	summaries *accountapp.SummaryService
}

// newAccountProfileServices 构造账号资料、长登录、设置与摘要用例。
// 它把平台调用、Cookie 快照合并与凭证写回限制在组合根与适配器内。
func newAccountProfileServices(dependencies Dependencies, accountRepository *adapter.AccountLoginRepository,
	sessionRecovery adapter.SessionRecoveryHandler) (accountProfileServices, error) {
	// services 是逐步装配的用例集合。
	var services accountProfileServices
	// profileErr 是账号资料服务装配失败原因。
	var profileErr error
	services.profile, profileErr = accountapp.NewProfileService(accountRepository, adapter.NewAccountProfilePort(accountRepository, dependencies.MTopClient, dependencies.UpdateRunningCookie, sessionRecovery, dependencies.Logger))
	if profileErr != nil {
		return accountProfileServices{}, fmt.Errorf("构造账号资料服务失败: %w", profileErr)
	}
	// longLoginErr 是账号长登录服务装配失败原因。
	var longLoginErr error
	services.longLogin, longLoginErr = accountapp.NewLongLoginService(
		accountRepository,
		adapter.NewLongLoginAdapter(accountRepository, dependencies.LongLoginClient, dependencies.UpdateRunningCookie, dependencies.Logger),
	)
	if longLoginErr != nil {
		return accountProfileServices{}, fmt.Errorf("构造账号长登录服务失败: %w", longLoginErr)
	}
	// settingsRuntime 将运行时启停绑定到协调器 Context，避免把请求 Context 错误当成账号实例生命周期。
	settingsRuntime := accountapp.SettingsRuntime(settingsRuntimeTransport{manager: dependencies.Manager, lifecycleContext: dependencies.LifecycleContext})
	// settingsErr 是账号设置服务装配失败原因。
	var settingsErr error
	services.settings, settingsErr = accountapp.NewSettingsService(dependencies.AccountDependencies.NewAccountSettingsRepository(), settingsRuntime)
	if settingsErr != nil {
		return accountProfileServices{}, fmt.Errorf("构造账号设置服务失败: %w", settingsErr)
	}
	// accountSummaryRepository 保存普通用户与管理员共用的摘要查询适配器。
	accountSummaryRepository := dependencies.AccountDependencies.NewAccountSummaryRepository()
	// summariesErr 是账号摘要服务装配失败原因。
	var summariesErr error
	services.summaries, summariesErr = accountapp.NewSummaryService(accountSummaryRepository, accountSummaryRepository)
	if summariesErr != nil {
		return accountProfileServices{}, fmt.Errorf("构造账号摘要服务失败: %w", summariesErr)
	}
	return services, nil
}
