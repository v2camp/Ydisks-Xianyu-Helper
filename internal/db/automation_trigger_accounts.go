// automation_trigger_accounts.go 提供跨租户的规则账号查询。
//
// 后台定时扫描（评价补采等兜底任务）必须覆盖全部租户，按单租户查询会让其他租户
// 的账号失去离线补偿；本文件只暴露账号与触发类型两列，不读取动作、不解密凭证。
package db

import (
	"context"
	"strings"
)

// AutomationTriggerAccount 是跨租户扫描所需的最小规则事实：归属账号与触发类型。
type AutomationTriggerAccount struct {
	// CookieID 是规则归属的账号标识。
	CookieID string
	// TriggerType 是规则触发类型。
	TriggerType string
}

// ListEnabledTriggerAccounts 返回全部租户下指定触发类型的启用规则账号。
//
// 只取账号与触发类型两列，不解密凭证也不读取动作。
// triggerTypes 为空时返回空列表；结果按账号与触发类型稳定排序。
func (a *AutomationRules) ListEnabledTriggerAccounts(ctx context.Context, triggerTypes []string) ([]AutomationTriggerAccount, error) {
	if len(triggerTypes) == 0 {
		return nil, nil
	}
	// placeholders 是触发类型的 SQL 占位符列表。
	placeholders := make([]string, 0, len(triggerTypes))
	// args 是与占位符一一对应的查询参数。
	args := make([]any, 0, len(triggerTypes))
	for _, triggerType := range triggerTypes { // triggerType 是当前触发类型。
		placeholders = append(placeholders, "?")
		args = append(args, triggerType)
	}
	// rows、err 是规则账号结果集与查询失败原因。
	rows, err := a.DB.QueryContext(ctx, `
SELECT DISTINCT cookie_id, trigger_type
  FROM automation_rules
 WHERE deleted_at IS NULL AND enabled=1 AND trigger_type IN (`+strings.Join(placeholders, ",")+`)
 ORDER BY cookie_id, trigger_type`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	// out 是累积的账号事实。
	out := make([]AutomationTriggerAccount, 0, 8)
	for rows.Next() {
		// item 是当前行扫描结果。
		var item AutomationTriggerAccount
		// scanErr 是当前行扫描失败原因。
		if scanErr := rows.Scan(&item.CookieID, &item.TriggerType); scanErr != nil {
			return nil, scanErr
		}
		out = append(out, item)
	}
	return out, rows.Err()
}
