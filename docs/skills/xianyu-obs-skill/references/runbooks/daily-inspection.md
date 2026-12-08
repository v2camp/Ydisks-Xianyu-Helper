# 运营动线 1：每日巡检（扩展 daily_inspection）

目标：按顺序摸清账号、自动化、订单与卡密现状，输出可执行的当日待办。全程只用只读工具与只读资源，不产生副作用。

## 步骤

1. **服务自检**：调用 `system_ping` 确认协议链路与鉴权正常；调用 `system_version` 记录服务能力基线；调用 `auth_whoami` 确认执行身份为 admin。任一失败先停下来排障，不继续后续步骤。

2. **MCP 与关键开关**：调用 `settings_get_system`，确认 `mcp.server.enabled` 为启用、关键业务开关符合预期。敏感键只返回是否已配置的标记，不尝试读取原文。

3. **账号状态**：调用 `account_list` 查看归属账号；再调 `account_runtime_status` 看运行时状态。对 `enabled=false` 或暂停未过期的账号说明原因；对 WS 无响应的账号标记待查（注意：单账号离线看 WS 响应收到情况，不看心跳总数）。

4. **全局计数**：读取只读资源 `ydisks://dashboard`，或调用 `analytics_dashboard`。标记数量为 0 或明显偏离常态的项（账号数、卡券组、关键词、订单）。注意 `available_card_stock` 只统计 `data` 类型组。

5. **自动化异常**：调用 `issue_list`，列出 needs_review 运行与死信任务。每条记录 order_id、trigger_type、错误摘要，并按「平台状态是否确定」初判处置方向——本步骤只分类，不执行处置（处置走动线 2）。

6. **待发货订单**：调用 `order_list`，参数 `status=pending_ship`、`page`、`page_size`（≤200）。找出长时间未发货的订单，标记 order_id 与停留时长。

7. **卡密库存**：调用 `card_list`，只看 `type=data` 组的库存行数（text 组是话术模板不消耗库存）。对低于 5 行的组标记待补货；若线上全为 text 组、available=0，属正常，不误报。

8. **汇总输出**：分三段给结论——「今日必办」「需人工核对」「观察项」；每条给出建议工具与关键参数。needs_review 一律进「需人工核对」，禁止自动重放。

## 收尾提醒

安全提醒：本动线只读，无需 confirm。若汇总后要执行任何发货、删除、发送或改配置动作，转到对应动线，先说明影响、取得人工明确同意后再传 `confirm=true`；结果不确定的动作禁止自动重试。
