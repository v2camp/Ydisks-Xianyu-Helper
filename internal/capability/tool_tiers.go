// tool_tiers.go 登记 MCP 对外暴露工具与运营档位的映射关系。
//
// 与 tool_risk.go 的分工：tool_risk.go 描述动作的误用代价（安全标注），
// 本文件描述日常运营是否用得到（暴露面控制）。两者正交，新增工具必须双表登记。
// 档位表不参与业务求值，只被 MCP 传输层投影为工具可见性过滤器。

package capability

import "fmt"

// ToolTier 表示工具在 MCP 暴露面的运营档位。
type ToolTier string

const (
    // TierCore 是核心档：运营动线必需的高频工具，默认开放。
    TierCore ToolTier = "core"
    // TierOptional 是按需档：有明确场景才用的工具，默认关闭。
    TierOptional ToolTier = "optional"
    // TierRestricted 是受限档：删除、清空、平台同步与本地 CRUD，默认关闭。
    TierRestricted ToolTier = "restricted"
)

// Valid 报告档位值是否为已定义常量之一。
func (t ToolTier) Valid() bool {
    return t == TierCore || t == TierOptional || t == TierRestricted
}

// ToolTierSpec 是一条工具档位声明。
type ToolTierSpec struct {
    // Name 是工具名，与各传输层暴露名及危险等级表一致。
    Name string
    // Tier 是该工具的运营档位。
    Tier ToolTier
}

// ToolTierTable 是工具档位的只读注册表；装配期构建后不再变更，可并发读取。
type ToolTierTable struct {
    // tiers 按工具名索引档位，构建完成后只读。
    tiers map[string]ToolTier
}

// NewToolTierTable 用给定声明构建档位表；非法或重名声明直接报错。
func NewToolTierTable(specs ...ToolTierSpec) (*ToolTierTable, error) {
    // table 是构建中的名称索引。
    table := make(map[string]ToolTier, len(specs))
    // spec 是当前待登记声明。
    for _, spec := range specs {
        if spec.Name == "" || !spec.Tier.Valid() {
            return nil, fmt.Errorf("工具档位声明非法，无法登记：%q", spec.Name)
        }
        // exists 表示同名工具是否已被占用。
        if _, exists := table[spec.Name]; exists {
            return nil, fmt.Errorf("工具名重复，无法登记档位：%q", spec.Name)
        }
        table[spec.Name] = spec.Tier
    }
    return &ToolTierTable{tiers: table}, nil
}

// Lookup 按工具名查找档位；接收者为 nil 或未登记时 ok 为 false。
func (t *ToolTierTable) Lookup(name string) (ToolTier, bool) {
    if t == nil {
        return "", false
    }
    // tier 和 ok 分别是命中档位与命中标志。
    tier, ok := t.tiers[name]
    return tier, ok
}

// Len 返回已登记工具数量。
func (t *ToolTierTable) Len() int {
    if t == nil {
        return 0
    }
    return len(t.tiers)
}

// PlatformToolTiers 返回对外暴露面 130 个工具的档位表。
func PlatformToolTiers() (*ToolTierTable, error) {
    return NewToolTierTable(
        ToolTierSpec{Name: "account_delete", Tier: TierRestricted},
        ToolTierSpec{Name: "account_get", Tier: TierCore},
        ToolTierSpec{Name: "account_get_long_login", Tier: TierCore},
        ToolTierSpec{Name: "account_get_pause", Tier: TierCore},
        ToolTierSpec{Name: "account_list", Tier: TierCore},
        ToolTierSpec{Name: "account_list_all", Tier: TierOptional},
        ToolTierSpec{Name: "account_refresh_profile", Tier: TierRestricted},
        ToolTierSpec{Name: "account_restart", Tier: TierRestricted},
        ToolTierSpec{Name: "account_runtime_status", Tier: TierCore},
        ToolTierSpec{Name: "account_set_auto_bargain", Tier: TierOptional},
        ToolTierSpec{Name: "account_set_auto_confirm", Tier: TierCore},
        ToolTierSpec{Name: "account_set_auto_consign", Tier: TierOptional},
        ToolTierSpec{Name: "account_set_long_login", Tier: TierCore},
        ToolTierSpec{Name: "account_set_pause", Tier: TierCore},
        ToolTierSpec{Name: "account_set_remark", Tier: TierRestricted},
        ToolTierSpec{Name: "account_set_status", Tier: TierCore},
        ToolTierSpec{Name: "account_task_get_settings", Tier: TierCore},
        ToolTierSpec{Name: "account_task_list_runs", Tier: TierCore},
        ToolTierSpec{Name: "account_task_run", Tier: TierOptional},
        ToolTierSpec{Name: "account_task_update_settings", Tier: TierOptional},
        ToolTierSpec{Name: "account_update_settings", Tier: TierRestricted},
        ToolTierSpec{Name: "admin_background_tasks", Tier: TierCore},
        ToolTierSpec{Name: "admin_stats", Tier: TierCore},
        ToolTierSpec{Name: "admin_user_delete", Tier: TierRestricted},
        ToolTierSpec{Name: "admin_user_list", Tier: TierOptional},
        ToolTierSpec{Name: "ai_models_list", Tier: TierCore},
        ToolTierSpec{Name: "ai_reply_get", Tier: TierCore},
        ToolTierSpec{Name: "ai_reply_list", Tier: TierCore},
        ToolTierSpec{Name: "ai_reply_set", Tier: TierCore},
        ToolTierSpec{Name: "ai_test_connection", Tier: TierCore},
        ToolTierSpec{Name: "analytics_dashboard", Tier: TierCore},
        ToolTierSpec{Name: "analytics_orders", Tier: TierOptional},
        ToolTierSpec{Name: "analytics_valid_orders", Tier: TierOptional},
        ToolTierSpec{Name: "auth_whoami", Tier: TierCore},
        ToolTierSpec{Name: "card_append_data", Tier: TierCore},
        ToolTierSpec{Name: "card_create", Tier: TierCore},
        ToolTierSpec{Name: "card_delete", Tier: TierRestricted},
        ToolTierSpec{Name: "card_get", Tier: TierCore},
        ToolTierSpec{Name: "card_list", Tier: TierCore},
        ToolTierSpec{Name: "card_test_api", Tier: TierOptional},
        ToolTierSpec{Name: "card_update", Tier: TierCore},
        ToolTierSpec{Name: "chat_buyer_note_get", Tier: TierCore},
        ToolTierSpec{Name: "chat_buyer_note_set", Tier: TierRestricted},
        ToolTierSpec{Name: "chat_history_refresh", Tier: TierCore},
        ToolTierSpec{Name: "chat_item_list", Tier: TierCore},
        ToolTierSpec{Name: "chat_mark_read", Tier: TierCore},
        ToolTierSpec{Name: "chat_message_list", Tier: TierCore},
        ToolTierSpec{Name: "chat_quick_reply_add", Tier: TierOptional},
        ToolTierSpec{Name: "chat_quick_reply_delete", Tier: TierRestricted},
        ToolTierSpec{Name: "chat_quick_reply_list", Tier: TierCore},
        ToolTierSpec{Name: "chat_send_image", Tier: TierCore},
        ToolTierSpec{Name: "chat_send_text", Tier: TierCore},
        ToolTierSpec{Name: "chat_session_delete", Tier: TierRestricted},
        ToolTierSpec{Name: "chat_session_list", Tier: TierCore},
        ToolTierSpec{Name: "chat_session_refresh_contacts", Tier: TierRestricted},
        ToolTierSpec{Name: "default_reply_clear_records", Tier: TierRestricted},
        ToolTierSpec{Name: "default_reply_delete", Tier: TierRestricted},
        ToolTierSpec{Name: "default_reply_get", Tier: TierCore},
        ToolTierSpec{Name: "default_reply_list", Tier: TierCore},
        ToolTierSpec{Name: "default_reply_set", Tier: TierOptional},
        ToolTierSpec{Name: "issue_list", Tier: TierCore},
        ToolTierSpec{Name: "issue_resolve_deferred", Tier: TierCore},
        ToolTierSpec{Name: "issue_resolve_run", Tier: TierCore},
        ToolTierSpec{Name: "item_batch_cancel", Tier: TierRestricted},
        ToolTierSpec{Name: "item_batch_create", Tier: TierOptional},
        ToolTierSpec{Name: "item_batch_delete", Tier: TierRestricted},
        ToolTierSpec{Name: "item_batch_get", Tier: TierOptional},
        ToolTierSpec{Name: "item_batch_list", Tier: TierOptional},
        ToolTierSpec{Name: "item_batch_preview", Tier: TierOptional},
        ToolTierSpec{Name: "item_batch_result_csv", Tier: TierOptional},
        ToolTierSpec{Name: "item_batch_retry_failed", Tier: TierRestricted},
        ToolTierSpec{Name: "item_batch_start", Tier: TierOptional},
        ToolTierSpec{Name: "item_category_recommend", Tier: TierOptional},
        ToolTierSpec{Name: "item_create", Tier: TierRestricted},
        ToolTierSpec{Name: "item_delete", Tier: TierRestricted},
        ToolTierSpec{Name: "item_get", Tier: TierCore},
        ToolTierSpec{Name: "item_list", Tier: TierCore},
        ToolTierSpec{Name: "item_publish_single", Tier: TierOptional},
        ToolTierSpec{Name: "item_reply_delete", Tier: TierRestricted},
        ToolTierSpec{Name: "item_reply_get", Tier: TierCore},
        ToolTierSpec{Name: "item_reply_list", Tier: TierCore},
        ToolTierSpec{Name: "item_reply_set", Tier: TierOptional},
        ToolTierSpec{Name: "item_set_multi_quantity", Tier: TierRestricted},
        ToolTierSpec{Name: "item_set_multi_spec", Tier: TierRestricted},
        ToolTierSpec{Name: "item_sync_all", Tier: TierRestricted},
        ToolTierSpec{Name: "item_sync_page", Tier: TierRestricted},
        ToolTierSpec{Name: "item_update", Tier: TierRestricted},
        ToolTierSpec{Name: "keyword_add", Tier: TierOptional},
        ToolTierSpec{Name: "keyword_delete", Tier: TierRestricted},
        ToolTierSpec{Name: "keyword_delete_by_index", Tier: TierRestricted},
        ToolTierSpec{Name: "keyword_list", Tier: TierCore},
        ToolTierSpec{Name: "keyword_replace", Tier: TierRestricted},
        ToolTierSpec{Name: "keyword_update", Tier: TierOptional},
        ToolTierSpec{Name: "mcp_audit_list", Tier: TierCore},
        ToolTierSpec{Name: "notification_channel_create", Tier: TierOptional},
        ToolTierSpec{Name: "notification_channel_delete", Tier: TierRestricted},
        ToolTierSpec{Name: "notification_channel_get", Tier: TierCore},
        ToolTierSpec{Name: "notification_channel_list", Tier: TierCore},
        ToolTierSpec{Name: "notification_channel_test", Tier: TierCore},
        ToolTierSpec{Name: "notification_channel_update", Tier: TierOptional},
        ToolTierSpec{Name: "notification_uncertain_list", Tier: TierCore},
        ToolTierSpec{Name: "notification_uncertain_list_all", Tier: TierOptional},
        ToolTierSpec{Name: "order_get", Tier: TierCore},
        ToolTierSpec{Name: "order_list", Tier: TierCore},
        ToolTierSpec{Name: "order_manual_ship", Tier: TierCore},
        ToolTierSpec{Name: "order_refresh", Tier: TierOptional},
        ToolTierSpec{Name: "order_refresh_job_cancel", Tier: TierOptional},
        ToolTierSpec{Name: "order_refresh_job_create", Tier: TierOptional},
        ToolTierSpec{Name: "order_refresh_job_get", Tier: TierCore},
        ToolTierSpec{Name: "order_refresh_single", Tier: TierCore},
        ToolTierSpec{Name: "rule_create", Tier: TierCore},
        ToolTierSpec{Name: "rule_delete", Tier: TierRestricted},
        ToolTierSpec{Name: "rule_list", Tier: TierCore},
        ToolTierSpec{Name: "rule_list_all", Tier: TierOptional},
        ToolTierSpec{Name: "rule_preview", Tier: TierCore},
        ToolTierSpec{Name: "rule_trigger_counts", Tier: TierRestricted},
        ToolTierSpec{Name: "rule_update", Tier: TierCore},
        ToolTierSpec{Name: "settings_get_system", Tier: TierCore},
        ToolTierSpec{Name: "settings_set_system", Tier: TierOptional},
        ToolTierSpec{Name: "settings_update_system", Tier: TierOptional},
        ToolTierSpec{Name: "settings_user_get", Tier: TierCore},
        ToolTierSpec{Name: "settings_user_list", Tier: TierCore},
        ToolTierSpec{Name: "settings_user_set", Tier: TierOptional},
        ToolTierSpec{Name: "system_ping", Tier: TierCore},
        ToolTierSpec{Name: "system_version", Tier: TierCore},
        ToolTierSpec{Name: "template_create", Tier: TierCore},
        ToolTierSpec{Name: "template_delete", Tier: TierRestricted},
        ToolTierSpec{Name: "template_get", Tier: TierCore},
        ToolTierSpec{Name: "template_list", Tier: TierCore},
        ToolTierSpec{Name: "template_update", Tier: TierOptional},
    )
}
