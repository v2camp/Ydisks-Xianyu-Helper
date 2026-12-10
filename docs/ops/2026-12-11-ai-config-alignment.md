# AI 边界与语料配置对齐执行记录（2026-12-11）

> 对应台账：`docs/SDD.md` A7（边界配置对齐）、C3（FAQ 覆盖度）。
> 执行计划：`docs/superpowers/plans/2026-12-11-wave1-ai-config-alignment.md`。

## 0. 环境

| 项 | 值 |
|---|---|
| 执行时间 | 2026-12-11 00:40~01:10（GMT+8） |
| 服务地址 | `http://127.0.0.1:59188`（本机 curl 必须 `--noproxy '*'`） |
| 运行镜像 | `v1.0.61-local-20261211`，commit `832dbb25bae2`，build_time `2026-12-10T16:43:34Z` |
| 配置来源 | `GET /api/v1/settings/system`（只读） |
| 配置写入 | `PUT /api/v1/settings/system/{key}`，body `{"value":"<json字符串>","action":"replace"}` |
| 生效方式 | 热加载：`loadScope` 与 `loadKnowledge` 每次生成都读 `Settings.Get`，改完即生效，无需重启 |

## 1. 变更前快照

`docs/ops/2026-12-11-ai-config-before.json`（4192 字节）记录两份配置的完整原文。

**边界配置（`ai_scope_config`）实测**：

- `negative` 为**空串**。这是正常态而非失效：`loadScope` 编译时以 `builtinComplaintExpr`（投诉/站外引流/转人工词表）作为基础负向词，配置里的 `negative` 只做追加。
- 意图清单为运营自定义体系，共 9 条，与代码内置 id 不同名：

| 线上 id | 对应内置语义 | enabled | ai |
|---|---|---|---|
| `bargain` | bargain | true | true |
| `product_qa` | consult | true | true |
| `delivery` | order | true | true |
| `stock` | stock | true | true |
| `refund` | refund | true | true |
| `spec` | spec | true | **true（与基线相反）** |
| `usage` | usage | true | **true（与基线相反）** |
| `fulfillment` | 无内置对应（"没收到/链接失效/已付款"） | true | true |
| `shipping` | shipping | true | true |

- 与台账 A7 的三点判定一致：缺 `inquiry`；`spec`/`usage` 为 `ai=true`；其余意图均允许接管。
- 台账未记录的两处事实：意图 id 是自定义体系（无 `order`/`consult`）；线上多一条 `fulfillment`。

**语料配置（`ai_knowledge_config`）实测**：`faq` 6 条（发货/资源码/退款/更新/赠送/链接与提取码），`catalog` 0 条。缺「发票」「发货时效」两条，与 C3 判定一致。

## 2. 变更内容

### 2.1 `ai_scope_config`：两处开关 + 两个新意图

| 变更 | 前 | 后 | 原因 |
|---|---|---|---|
| `spec.ai` | `true` | `false` | 无规格事实源，允许接管会重演 11-07「编造 34 集」 |
| `usage.ai` | `true` | `false` | 有效期/会员承诺无事实源 |
| 新增 `inquiry` | 无 | `{enabled:true, ai:true, match:"多少钱\|什么价格\|怎么卖\|怎么购买\|怎么下单"}` | 询价是最高频问法，价格由价格守卫兜底，可接管 |
| 新增 `invoice` | 无 | `{enabled:true, ai:false, match:"发票\|开票\|开发票\|要发票\|能开票吗\|开票信息"}` | 发票能否开具无事实源；保留意图仅用于归因标注与人工路由 |

其余 9 条意图（`bargain`/`product_qa`/`delivery`/`stock`/`refund`/`fulfillment`/`shipping`）原样保留，`negative` 保持空串（内置投诉词表兜底）。

### 2.2 `ai_knowledge_config`：补两条 FAQ

| 类别 | match | answer |
|---|---|---|
| 发货 | `多久发货\|什么时候发货\|几天发货\|发货时间\|今天能发吗` | 发货时间以拍下后平台显示的预计发货时间为准，拍下后可在订单里查看发货进度。 |
| 售后 | `发票\|开票\|开发票\|要发票\|能开票吗` | 发票问题需要人工核实：请把抬头和税号发我，能否开具与具体票种以核实结果为准。 |

## 3. 验证结果

### 3.1 边界变更（沙箱试跑，`POST /api/v1/chat/ai-simulate`）

商品 `1107083789014`（27 年考研资料），账号 `2206802628110`：

| 买家问句 | 命中意图 | 接管 | 结论 |
|---|---|---|---|
| 一共多少钱 | `inquiry` | true | 询价恢复接管，1187ms 真实生成 |
| 这个什么价格 | `inquiry` | true | 同上，1024ms |
| 一共几本 | `spec` | false | 规格题不再接管，且 `latency_ms=0` 证明未调用模型 |
| 有度盘的吗 | `delivery` | true | 渠道问仍接管，789ms |
| 能开发票吗 | `invoice` | false | 发票题转人工，不编造 |

五条样本均**只命中一个意图**，未出现多命中组合。多命中的接管结论仍由当前"任一允许即接管"逻辑决定，需等 W5 的优先级改造。

### 3.2 语料变更

| 买家问句 | 命中意图 | 实际回复（截取） | 结论 |
|---|---|---|---|
| 多久发货 | `delivery` | 「拍下后以平台显示的预计发货时间为准，在订单里就能查看发货进度」 | 新 FAQ 生效 |
| 有度盘的吗 | `delivery` | 「是，这款发百度网盘，付款后通过闲鱼消息发你链接」 | 未误命中时效条目 |

### 3.3 发票条目的两次反复（重要教训）

第一次补 FAQ 后，「能开发票吗」返回 `hit_intents=[]`、`takeover=false`：**FAQ 只提供知识，不决定准入**，没有意图命中时 AI 根本不接管，补的语料不会被用到。

补 `invoice` 意图（`ai=true`）后，「能开发票吗」被接管，但模型回复「**可以的**，麻烦把发票抬头和税号发我」——把「需要人工核实」推断成「可以开票」，属新引入的编造。

把 answer 改硬为「能否开具与具体票种以核实结果为准」后，模型仍回「**可以开**，麻烦把抬头和税号发我，能否开具以及具体票种我这边核实后回复你」——前半句依旧是肯定结论。**靠文案措辞约束模型不可靠**。

最终按项目既定原则（无事实源不接管，与 `spec`/`usage` 同口径）把 `invoice.ai` 收回 `false`：发票题不接管、转人工，不产生编造。FAQ 条目保留，待商家给出确定口径后再放开接管。

**结论**：C3 的「发货时效」已修复并生效；「发票」只做到「不编造」，真正修复需要商家提供开票口径，届时把 `invoice.ai` 改回 `true` 即可（一条配置变更，零代码）。

### 3.4 写入回读

两次写入（`ai_scope_config`、`ai_knowledge_config`）均返回 `{"success":true}`，回读与写入值逐字段相等；`ai_scope_config` 意图数 11，`ai_knowledge_config` 的 `faq` 8 条。

## 4. 回滚方式

把 `docs/ops/2026-12-11-ai-config-before.json` 里两个键的原文重新 PUT 回去：

```bash
python3 - <<'PY'
import json
d = json.load(open('docs/ops/2026-12-11-ai-config-before.json'))
for key in ('ai_scope_config', 'ai_knowledge_config'):
    json.dump({'value': json.dumps(d[key], ensure_ascii=False), 'action': 'replace'},
              open(f'/tmp/rollback_{key}.json', 'w'), ensure_ascii=False)
PY
curl -sS --noproxy '*' -b /tmp/xianyu-cookie.txt -X PUT -H 'Content-Type: application/json' \
  --data-binary @/tmp/rollback_ai_scope_config.json \
  http://127.0.0.1:59188/api/v1/settings/system/ai_scope_config
curl -sS --noproxy '*' -b /tmp/xianyu-cookie.txt -X PUT -H 'Content-Type: application/json' \
  --data-binary @/tmp/rollback_ai_knowledge_config.json \
  http://127.0.0.1:59188/api/v1/settings/system/ai_knowledge_config
```
