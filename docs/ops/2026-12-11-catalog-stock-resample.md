# C2「目录/库存前后矛盾」复采样结论（2026-12-11）

> 对应台账：`docs/SDD.md` C2。原证据来自 11-07 catalog 报告的 3/4，唯一失败是
> 「全集一共34集」编造集数，被怀疑属于独立的「库存口径矛盾」问题。
> 本次复采样目标是判定它是否仍是独立问题。

## 采样方法（只读）

```bash
docker exec -i ydisks-xianyu-helper-postgres-1 psql -U xianyu -d xianyu -c "
SELECT count(*) FROM ai_decision_log WHERE created_at >= now() - interval '30 days';
"
```

近 30 天 `ai_decision_log` 共 **101 行**，其中消息预览含「集 / 库存 / 多少 / 几」的共 **3 行**：

```sql
SELECT to_char(d.created_at AT TIME ZONE 'Asia/Shanghai','MM-DD HH24:MI') AS t,
       d.intent_label, d.takeover, d.chat_id, d.message_preview
FROM ai_decision_log d
WHERE d.created_at >= now() - interval '30 days'
  AND (d.message_preview LIKE '%集%' OR d.message_preview LIKE '%多少%'
       OR d.message_preview LIKE '%库存%' OR d.message_preview LIKE '%几%')
ORDER BY d.created_at DESC;
```

## 样本（3 条，全量）

| 时间（北京） | 意图 | 接管 | 买家原文 | 归类 |
|---|---|---|---|---|
| 11-28 08:55 | `chitchat` | 否 | 那一共多少钱 | **询价漏接**（A7，已于 12-11 修复） |
| 11-21 03:09 | `ambiguous` | 是 | 请问自提最低多少 | **多意图**（A5，已于 12-11 按优先级修复） |
| 11-19 07:39 | `bargain` | 是 | 你好最低多少出? | 正常砍价，无异常 |

`ambiguous` 那条正是台账 A5 提到的「同时命中 bargain 与 shipping，已正常接管」的同一例。

## 结论

**C2 在近 30 天无复现证据，判定为不可独立复现，按「并入 A7/A5」关闭。**

依据：

1. 3 条数量类问法里没有一条涉及「目录/库存口径与商品页不一致」。
2. 2 条异常全部落在已知并已修复的类别（询价漏接、多意图按 OR 判定）。
3. 原 11-07 那次失败本身是「编造集数」，属规格事实缺口，与库存口径无关。

## 局限（必须如实记录）

- **样本量只有 3 条**，不足以证明该类问题不存在，只能说 30 天窗口内未复现。
- `message_preview` 是 60 字预览，长消息可能被截断后未命中关键词，存在漏采。
- 该账号近 30 天流量本身偏低（101 条决策），低频问题可能没有暴露机会。

## 后续动作

- 台账 C2 关闭，不再单独排期。
- 若后续 `ai_generation_log` 出现「库存/数量」类回答与商品事实不符的样本，按新证据重开，
  届时优先怀疑规格事实源（`spec` 意图已收回不接管，理论上不会再由 AI 直接作答数量）。
