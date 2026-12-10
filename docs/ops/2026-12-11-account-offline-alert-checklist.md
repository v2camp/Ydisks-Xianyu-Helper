# 账号离线告警部署检查清单（2026-12-11）

> 对应台账 `docs/SDD.md` A9。代码部分（主循环守护重启）已随 Wave 2 合并；
> 但"告警能真的送到人"取决于运营配置，不在代码里，必须在部署后逐条核对。

## 为什么需要这份清单

2026-12-01 18:24 至 12-05 23:43，账号 `213683525` 静默 4 天 5 小时：期间买家消息无人应答，
而系统日志反复出现「通知事件未找到已启用渠道」——**告警事件产生了，但没有渠道可投递**。
代码修好"账号会自己重连"只解决一半，另一半是"重连失败时有人知道"。

## 检查项

### 1. 至少有一个启用的通知渠道

```bash
docker exec -i ydisks-xianyu-helper-postgres-1 psql -U xianyu -d xianyu -tAc \
"SELECT count(*) FROM notification_channels WHERE enabled=1"
```

**期望**：≥ 1。为 0 时所有告警只落站内通知中心，不推送，等于无人值守。

若为 0，先到 Web 端「接入与通知 → 通知渠道」建一条（企微机器人 / 钉钉 / 飞书 / Telegram 任一），
并完成一次「测试发送」。

### 2. 渠道订阅必须包含 `account_offline`

```bash
docker exec -i ydisks-xianyu-helper-postgres-1 psql -U xianyu -d xianyu -tAc \
"SELECT id, type, event_types FROM notification_channels WHERE enabled=1"
```

**期望**：`event_types` 为空数组/空串（表示全部事件），或明确包含 `account_offline`。

### 3. 演练一次（必须做，不能只看配置）

1. 选一个**非生产账号**，在 Web 端停用它。
2. 观察站内通知中心是否出现 `account_offline` 事件。
3. 观察推送渠道是否收到消息（企微/钉钉群内可见）。
4. 重新启用该账号。

**期望**：站内与推送都能收到。只收到站内说明第 1 项未满足。

### 4. 核对生产容器未被重启

演练只应影响账号状态，不应重建容器：

```bash
docker compose -p ydisks-xianyu-helper ps --format '{{.Name}} {{.Status}}' | head -5
```

**期望**：`app-1` 与 `postgres-1` 的 `Status` 里的 `Up ...` 起始时间早于本次演练时间。

## 守护重启的日志取证

代码合并后，账号主循环退出会留下结构化日志，用于判断"是偶发退出还是持续失败"：

```
账号运行结束，准备重连  account=<cookie_id> err=<摘要> retry_in=5s attempt=1
```

- `retry_in` 按 5s → 10s → 20s … 收敛到 5 分钟。
- `attempt` 是连续失败次数；一次运行超过 60 秒会被视为已稳定，下次失败重新从 1 开始。

排查单账号是否在自愈，看 `attempt` 是否持续增长：增长到多次仍不见「启动账号」，说明凭证已失效，
需要人工重新登录，而不是继续等。

## 未覆盖的部分

- 通知渠道的**内容模板**不在本清单校验范围：渠道能收到事件即算通过，文案质量另议。
- 平台侧「消息会话被服务端移除」这类不可恢复错误，代码只能报警不能自愈，仍需人工扫码。
