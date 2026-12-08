# 运营动线 3：新账号自动化开通向导（扩展 onboard_account_automation）

目标：为指定账号按依赖顺序开通卡密、发货模板、自动化规则、自动确认与 AI 议价，最后做连通性验证。参数 `account_id` 必填——即闲鱼账号标识（cookie_id），先用 `account_list` 确认，勿凭记忆填写。

## 前置确认

先用 `account_get` 确认账号存在、已启用；用 `account_get_long_login` 确认长期登录状态正常。账号归属不对就停手，后续所有工具都按 `account_id` 归属执行。

## 步骤（每步完成给出确认结论）

1. **任务配置**：调用 `account_task_get_settings` 查看自动评价、擦亮与每日定时下架配置；需要时用 `account_task_update_settings`（本地写入）设置下架开关、下架时间与白名单。注意：`account_task_run` 的 `task_type=delist` 会真实下架白名单商品且不可自动恢复，非必要不手动触发。

2. **卡密组**：调用 `card_list` 检查是否已有可用卡券组。没有则 `card_create` 新建——按发货形态选 type：`text` 发货话术、`data` 逐行卡密、`api` 接口取卡。data 组的 `data_content` 写入后不可经 MCP 读回，只追加用 `card_append_data`。

3. **发货模板**：调用 `template_list` 检查模板；没有则 `template_create` 新建，模板变量键将在规则里绑定卡密组。

4. **规则预检与保存**：先用 `rule_preview` 校验规则草稿（付款后发货建议 `send_card` 或 `send_template`），确认无误再用 `rule_create` 保存。用 `rule_list` 复核规则已启用。注意：固定改价规则与 AI 议价不能同时启用，避免冲突（见动线 5）。

5. **自动确认发货**：需要时调用 `account_set_auto_confirm`（本地写入）打开开关。记住发卡是自动确认发货前的最后一步，顺序不能颠倒。

6. **AI 议价配置**：调用 `ai_reply_get` 查看现状，用 `ai_reply_set` 配置折扣上限与砍价轮次。系统无「最低价」配置项，只有相对上限：`max_discount_percent` 与 `max_discount_amount` 取更严格者；不要把特定商品的专属信息写进全局策略话术。

7. **连通性验证**：调用 `ai_test_connection` 用目标模型做一次连通性测试，记录延迟与回复摘要。若失败，区分是密钥问题还是服务地址问题。

8. **汇总**：输出三类结果——「已开通」「待人工确认」「尚未配置」；每项给出对应工具与参数。

## 收尾提醒

安全提醒：以上多数步骤是本地可逆写入，不需要 confirm；但 `account_set_long_login`、`account_task_run`、`account_delete` 等属破坏性或账号级动作，必须先说明影响、取得人工明确同意后才传 `confirm=true`。开通完成后用只读工具逐项复核，不要只信写入返回。
