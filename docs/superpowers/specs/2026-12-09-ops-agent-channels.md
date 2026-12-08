# 运营 Agent 多通道路由与远程对话

> 实现以代码为准。本文件记录通道能力边界、配置模型与安全约定，改版时同步更新。

## 1. 背景与目标

运营页原先只有 Web 后台对话：`/api/v1/agent/ops/channels` 只返回 Web 与 `ops_channel_endpoints` 的只读状态，后者没有任何写入入口；线程消息的 `source_channel` 全部写死 `web`；QQ 机器人入站只认固定命令（销量/健康/会话），与 Agent 对话互不相通。

本次补齐三件事：

1. 运营页的「Agent 设置」：可选多个推送通道、QQ 远程对话开关与推送内容开关。
2. 出站：Agent 回复、待确认动作、回合失败按绑定推送到多个通知渠道。
3. 入站：白名单内的 QQ 消息进入运营 Agent 对话，回复同步回 QQ；任意端可用文字「确认 编号 / 取消 编号」处置待确认动作。

## 2. 通道能力矩阵（以现有基础设施为准）

| 通道 | 出站推送 | 入站对话 | 依据 |
|---|---|---|---|
| Web（内置） | 不需要（页面实时事件） | 支持 | WebSocket `ops.*` 帧 |
| QQ 机器人 | 支持（通知渠道类型 `qq`） | 支持 | 出站长连接网关 `internal/qqbot` |
| 飞书 / 钉钉 / 企微 / Telegram / 邮件 / Bark / Webhook | 支持 | 不支持 | 仅有出站发送实现；入站需公网 HTTPS 回调，本机部署无公网入口 |

因此「远程双向」当前只有 QQ 闭环，其他通道只能单向推送。企微等入站属于新子系统（回调验签 + 解密 + 公网入口），不在本次范围。

## 3. 配置模型

| 键 | 存储 | 语义 |
|---|---|---|
| `qqbot.agent_conversation` | 用户集成配置（`user_integrations`） | QQ 消息是否进入运营 Agent 对话；与 `qqbot.*` 同前缀，写入会触发网关对齐 |
| `ops.agent_channels` | 通用用户设置（JSON） | `push_channels` 渠道主键列表、`push_reply` / `push_actions` / `push_failures` 推送类别 |

- 拆成两处的原因：QQ 开关必须让网关进程按需启停与重建（监听器只对 `qqbot.*` 前缀触发 Reconcile），推送绑定则应随改随生效，不能触发连接重建。
- 网关启动条件从「`qqbot.commands_enabled` 为真」放宽为「命令开关或远程对话开关任一为真」，指纹纳入对话开关，切换后自动重建。
- 白名单复用 `qqbot.command_openids`，与命令服务同源：空名单拒绝所有发送者。

## 4. 入站路由

`qqbot.Gateway.handleEvent` 的顺序：解析报文 → 记录入站 → 尝试运营对话 → 命令服务。

- 已识别命令（销量/健康/会话/帮助及其别名）优先走命令服务，避免「对话」「会话」等别名被 Agent 抢占。
- 非命令文本交给 `OpsChatResponder`；开关关闭或发送者不在白名单时返回 `handled=false`，回落到命令服务（保持原有未授权提示）。
- 会话归属：入站与回复写入服务器本地当日的运营线程，`source_channel=qq`；回合在网关协程内同步执行，预算 100s（QQ 被动回复窗口 5 分钟），超时按失败文案回复。

## 5. 出站推送

- 端口：`opschat.OpsNotifier`；适配器 `composition.opsPushNotifier` 读取 `ops.agent_channels`，逐渠道调用 `notify.Notifier.SendToChannel`。
- 触发点：回合成功后（`reply`）、提议创建后（`action`）、回合失败（`failure`）；用户主动取消不推送。
- 推送在独立协程执行（`pushRuntime`：进程生命周期 Context + WaitGroup，`Close` 等待），单次预算 15s，正文截断 600 字，单渠道失败只记日志。
- 待确认动作推送正文包含 `#编号` 与「确认/取消」用法，是远程文本确认的唯一发现入口。

## 6. 文本确认协议

- 语法：`确认 12`、`确认#12`、`取消 12`；`确认` 后必须为纯数字，其余按普通对话处理。
- 执行：Web 发送与远程消息共用同一入口；命中指令时先落库管理员消息，再调用 `ConfirmPendingAction` / `CancelPendingAction`，不启动模型回合。
- 安全边界：动作归属当前用户、必须 pending 且未过期；失败原因（不存在/过期/已处理）作为系统消息写入线程并回给远程通道。远程写操作仍受能力目录与免授权开关约束，不会绕过审计。
- 卡片上展示 `#编号`，保证 Web 与远程说的是同一个动作。

## 7. 前端

- 「Agent 设置」区随抽屉一起渲染；运营页主分片 48.40 kB（预算校准到 48 KiB）。
  组件级动态 import 被 `featureArchitecture.test.ts` 限制在路由页面，设置区不能单独拆片，因此整体留在页面分片内。
- 设置区包含：QQ 远程对话开关（凭据/白名单缺失时给出阻断提示与跳转）、推送通道多选、推送内容三类开关、保存条与错误提示。
- 面板与 Hook 的读写分别走 `ops.agent_channels`（JSON）与用户集成接口（`qqbot.agent_conversation`）。

## 8. 验证

- Go：`go test ./internal/application/opschat ./internal/qqbot ./internal/composition/... ./internal/db`；`architecturecheck`、`commentlint`、`go build ./...`。
- 前端：`tsc --noEmit`、`vitest` 141 文件 879 用例、`comments:check`、`bundleBoundary`。
- 容器冒烟：`make e2e-webui`（`TestWebUISmokeAdminFlow`）。
- 未覆盖：真实 QQ 客户端收发、各通知渠道的线上投递（需真实凭据与平台账号），本轮只做替身与路由级验证。
