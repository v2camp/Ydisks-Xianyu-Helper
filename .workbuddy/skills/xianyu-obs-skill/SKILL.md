---
name: xianyu-obs-skill
description: 通过闲鱼助手的对外 MCP 服务（130 个工具、7 个只读资源、5 个内置提示）完成账号、订单、商品、卡密、自动化、聊天、通知、AI 与系统设置的运营操作，并提供安装接入指南与运营动线剧本。当用户要求接入或调用闲鱼助手 MCP、查询或修改其账号/订单/商品/卡密/自动化配置、做每日巡检/异常处置/新账号开通/卡密补货/AI 体检，或询问如何启动服务、暴露 MCP 端点、配置令牌鉴权与客户端连接，以及提示工具过多需要精简筛选工具时使用本技能。
agent_created: true
---

# 闲鱼助手 MCP 运营

## 用途与定位

本技能把 Ydisks-Xianyu-Helper 的**对外 MCP 服务**（入站，让外部 AI 客户端调用本系统）封装为可按需加载的知识包。服务以 Streamable HTTP 端点 `http://<host>:59188/mcp` 暴露 **130 个工具、7 个只读资源、5 个内置提示**，以固定管理员身份执行。

消歧：本技能讲**入站**服务；AI 设置页的「外部 MCP 工具」（`mcp.servers`）是**出站**客户端配置，方向相反、互不影响。

## 三级渐进式披露（如何使用本技能）

按「先入口、再按需加载」的顺序，不要把全部参考文件一次性读进上下文：

1. **元数据层**：`name` + `description` 常驻，判断本技能是否匹配当前任务。
2. **入口层（本文件）**：触发后读取，掌握安全红线、工具域路由与动线索引。
3. **参考层（按需）**：仅在确定要操作某域或某动线时，读取对应 `references/` 文件。

加载规则：

- 首次调用或排障 → 读 `references/installation.md`。
- 客户端提示「启用工具数量过多」、要精简工具 → 读 `references/tool-trimming.md`（三档勾选清单）。
- 调用任一工具前 → 读 `references/safety-and-conventions.md`（强制红线）。
- 要操作某域 → 只读 `references/tools-<域>.md`，不读其他域。
- 要执行运营任务 → 只读 `references/runbooks/<动线>.md`。
- 查资源 URI 或内置提示名 → 读 `references/resources-and-prompts.md`。

## 强制安全红线（每次工具调用前）

1. **confirm 门**：标记「需 confirm=true」的工具（37 个，含发送、发货、删除、发布、刷新、连通性测试等），未明确影响、未获人工同意前不得传 `confirm=true`；框架会在缺参时零副作用拒绝。
2. **needs_review 禁止自动重放**：结果不确定的动作禁止自动重试或重发，必须先人工核对平台真实状态。步骤全 success 只证明接口返回成功，不等于买家收到。
3. **凭证零触碰**：不读写 Cookie/Token/密码/密钥原文；明文卡密不可经 MCP 读回。
4. **归属校验**：几乎所有业务工具都要 `account_id`（即 cookie_id），先用 `account_list` 确认目标账号，勿凭记忆填写。
5. **节奏**：先只读摸底 → 再本地可逆写入 → 最后破坏性动作（人工确认后）→ 只读复核。

完整约定见 `references/safety-and-conventions.md`。

## 工具域路由（130 个工具，按域分文件）

| 用户意图 | 参考文件 | 工具数 | 典型工具 |
| --- | --- | --- | --- |
| 自检、审计、全局统计、管理员 | `references/tools-selfcheck-admin.md` | 8 | `system_ping`、`mcp_audit_list`、`admin_stats` |
| 账号列表、开关、长登录、重启、自动任务 | `references/tools-account.md` | 21 | `account_list`、`account_set_status`、`account_task_run` |
| 订单查询、刷新、发货、分析、异常 | `references/tools-orders.md` | 14 | `order_list`、`order_manual_ship`、`analytics_dashboard` |
| 商品货架、同步、发布、批量铺货 | `references/tools-items.md` | 20 | `item_list`、`item_publish_single`、`item_batch_start` |
| 卡券组、卡密追加、发卡测试 | `references/tools-cards.md` | 7 | `card_list`、`card_append_data`、`card_test_api` |
| 规则、模板、默认回复、关键词、指定商品回复 | `references/tools-automation.md` | 27 | `rule_preview`、`template_create`、`keyword_replace` |
| 会话、消息、发送、快捷回复、买家备注 | `references/tools-chat.md` | 14 | `chat_session_list`、`chat_send_text`、`chat_history_refresh` |
| 通知渠道、测试发送、不确定通知 | `references/tools-notifications.md` | 8 | `notification_channel_list`、`notification_channel_test` |
| 系统设置、AI 回复设置、模型与连通性 | `references/tools-settings-ai.md` | 11 | `settings_get_system`、`ai_reply_set`、`ai_test_connection` |

每个分域文件逐条列出工具的参数、类型、必填、枚举、危险等级与 confirm 要求，全部由源码导出，勿凭记忆改写。

## 运营动线（扩展内置 5 个提示）

| 任务 | 动线文件 | 基础提示 |
| --- | --- | --- |
| 每日巡检 | `references/runbooks/daily-inspection.md` | `daily_inspection` |
| 处理 needs_review 订单与异常 | `references/runbooks/resolve-needs-review.md` | `resolve_needs_review_orders` |
| 新账号自动化开通 | `references/runbooks/account-onboarding.md` | `onboard_account_automation` |
| 卡密低库存排查补货 | `references/runbooks/restock-low-stock.md` | `restock_low_stock_cards` |
| AI 配置体检 | `references/runbooks/ai-config-health-check.md` | `ai_config_health_check` |

动线在内置提示基础上补充了参数细节、判断分支、复核步骤与人工确认提醒。内置提示本身只产出剧本、不执行动作；要真正执行仍走 MCP 工具调用。

## 安装与接入速览

完整步骤见 `references/installation.md`。要点：

- 端点：`http://127.0.0.1:59188/mcp`，与 Web 共用端口，不新开监听。
- 鉴权：`Authorization: Bearer <令牌>`。令牌在「Agent 中心 → 对外 MCP 服务」生成（明文只出现一次）或用环境变量 `XIANYU_MCP_TOKEN` 引导；持久化令牌只存 SHA-256 哈希。
- 客户端：在 `mcpServers` 配置 url 与 headers 后重启，用 `tools/list` 验证看到 130 个工具。
- 未启用或无令牌时 `/mcp` 返回 404（设计行为）；本机 `curl` 需加 `--noproxy '*'` 绕过代理。
- 跨机访问需映射端口并打开「允许非本机访问」，只在可信网络使用。

## 数据来源与维护

工具定义来自 `internal/mcp/tools_*.go` 注册逻辑，危险等级来自 `internal/capability/tool_risk.go`，安装事实来自 `README.md` 与 `docs/wiki/MCP开放服务.zh-CN.md`。源码变更后需同步更新对应 `references/tools-*.md`；核对工具数以 `tools/list` 返回为准（当前 130 个，wiki 标题的 136 为旧数字）。
