# Wave 1 · AI 边界与语料对齐（A7 + C3）

> **For agentic workers:** REQUIRED SUB-SKILL: 使用 superpowers:subagent-driven-development（推荐）或 superpowers:executing-plans 逐 Task 实施。步骤用 `- [ ]` 勾选跟踪。

**Goal:** 让线上 `ai_scope_config` 与代码内置基线一致（补 `inquiry`、`spec`/`usage` 收回不接管），并把「发票」「发货时效」两条缺失语料补进 `ai_knowledge_config`，使买家问价能被接管、规格题仍不被接管、两个高频问题有确定答案。

**Architecture:** 本波次**不改生产源码**，只改线上 `system_settings` 两行配置，并用只读沙箱验证行为变化。唯一的代码改动是一条基线守卫测试，锁定 `defaultScope` 的意图开关，防止未来有人把 `spec`/`usage` 改回可接管而无人发现。

**Tech Stack:** 后台 HTTP API（`/api/v1/session/login`、`/api/v1/settings/system/*`、`/api/v1/chat/ai-simulate`）· Go 测试（`internal/engine`）。

**Spec:** `docs/SDD.md` A7 与 C3 行；`internal/engine/ai_scope.go` 的 `defaultScope` 与 `aiFAQItem`。

## Global Constraints

- 线上写配置只能走 `PUT /api/v1/settings/system/{key}`，禁止直连生产库写表。
- 只读取证用 `db.OpenReadOnly` 或只读 API，禁止 `db.Open`。
- 本机 `curl` 访问 59188 必须加 `--noproxy '*'`。
- 登录用 `POST /api/v1/session/login`，body `{"username":"admin","password":"<XIANYU_ADMIN_PASSWORD>"}`，密码取自仓库根 `.env`，禁止出现在命令历史与提交里。
- 改动前后都必须有可回滚的配置快照。
- 语料答案不得出现商品专属信息，不得承诺平台未提供的事实（发票能否开、具体发货小时数）。
- 配置写入后必须回读，回读结果与写入值逐字段比对。

## Review Focus

- **配置漏掉 `negative` 字段**：整段回落内置负向词表是"看起来正常"的静默降级，投诉与站外引流拦截会变弱。Task 1.2 的回读断言必须检查 `negative` 非空且与备份一致。
- **`inquiry` 的 match 表达式与 `order` 重叠**：会把单一意图打成 `ambiguous`，接管率反而下降。Task 1.2 用真实问句样本逐条验证只命中一个意图。
- **FAQ 的 `match` 写得太宽**：例如把「发」写进时效条目会命中所有发货咨询，覆盖 channnel 事实。Task 1.3 用反向样本验证不误命中。

---

### Task 1: 取证与备份当前配置

**Files:**
- Create: `docs/ops/2026-12-11-ai-config-before.json`（配置快照，不含凭证）
- Create: `docs/ops/2026-12-11-ai-config-alignment.md`（执行记录，后续 Task 追加）

**Interfaces:**
- Consumes: 无
- Produces: 快照文件供 Task 1.2/1.3 比对与回滚；执行记录供 Task 1.4 引用

- [ ] **Step 1: 登录并保存 cookie**

```bash
cd /Users/wanghui/Code/Ydisks-Xianyu-Helper
ADMIN_PW=$(grep '^XIANYU_ADMIN_PASSWORD=' .env | cut -d= -f2-)
curl -sS --noproxy '*' -c /tmp/xianyu-cookie.txt \
  -H 'Content-Type: application/json' \
  -d "{\"username\":\"admin\",\"password\":\"$ADMIN_PW\"}" \
  http://127.0.0.1:59188/api/v1/session/login
```
Expected: HTTP 200，`/tmp/xianyu-cookie.txt` 生成，含会话 cookie。

- [ ] **Step 2: 只读导出两份配置**

```bash
curl -sS --noproxy '*' -b /tmp/xianyu-cookie.txt \
  http://127.0.0.1:59188/api/v1/settings/system \
  | python3 -c '
import json,sys
d=json.load(sys.stdin)
out={}
for k in ("ai_scope_config","ai_knowledge_config"):
    v=d.get(k,"")
    out[k]=json.loads(v) if isinstance(v,str) else v
print(json.dumps(out,ensure_ascii=False,indent=2))' \
  > docs/ops/2026-12-11-ai-config-before.json
```
Expected: 文件里两个键都是**已解析对象**（后续步骤直接 `json.load`，不要再 `json.loads`），`ai_scope_config.intents` 里**没有** `inquiry`。

- [ ] **Step 3: 断言现状与台账一致**

```bash
python3 - <<'PY'
import json
d = json.load(open('docs/ops/2026-12-11-ai-config-before.json'))
scope = d['ai_scope_config']
ids = {i['id']: i for i in scope['intents']}
assert 'inquiry' not in ids, '线上已补 inquiry，台账 A7 需重新取证'
assert ids['spec']['ai'] is True, 'spec 已收回，台账需更新'
assert ids['usage']['ai'] is True, 'usage 已收回，台账需更新'
assert scope.get('negative'), 'negative 字段缺失，不得继续'
print('现状与台账 A7 一致：缺 inquiry，spec/usage 仍 ai=true')
PY
```
Expected: 打印一致结论。若任一断言失败，停止本波次并回写 `docs/SDD.md` A7 行。

- [ ] **Step 4: 写执行记录头部**

在 `docs/ops/2026-12-11-ai-config-alignment.md` 写入：执行时间、镜像 `/health` 的 version 与 build_time、两份配置的变更前摘要、回滚方式（把 `2026-12-11-ai-config-before.json` 的值原样 PUT 回去）。

- [ ] **Step 5: Commit**

```bash
git add docs/ops/2026-12-11-ai-config-before.json docs/ops/2026-12-11-ai-config-alignment.md
git commit -m "docs(ops): 记录 AI 边界与语料配置变更前快照"
```

---

### Task 2: 对齐 `ai_scope_config`

**Files:**
- Modify: `docs/ops/2026-12-11-ai-config-alignment.md`（追加变更与验证结论）

**Interfaces:**
- Consumes: Task 1 的 `docs/ops/2026-12-11-ai-config-before.json`
- Produces: 线上 `ai_scope_config` 的最终值，供 Task 4 的守卫测试对齐

- [ ] **Step 1: 生成目标配置（只改三处）**

```bash
python3 - <<'PY'
import json
src = json.load(open('docs/ops/2026-12-11-ai-config-before.json'))
scope = src['ai_scope_config']
ids = {i['id']: i for i in scope['intents']}
ids['spec']['ai'] = False
ids['usage']['ai'] = False
if 'inquiry' not in ids:
    scope['intents'].append({
        'id': 'inquiry', 'enabled': True, 'ai': True,
        'match': '多少钱|什么价格|怎么卖|怎么购买|怎么下单',
    })
json.dump(scope, open('/tmp/ai_scope_config.target.json','w'), ensure_ascii=False)
print(json.dumps(scope, ensure_ascii=False, indent=2))
PY
```
Expected: 输出中 `inquiry` 存在且 `ai=true`，`spec`/`usage` 为 `ai=false`，`negative` 与其余意图原样保留。

- [ ] **Step 2: 写入线上**

`value` 是 JSON 字符串，必须整体作为一个字符串字段提交：

```bash
python3 - <<'PY'
import json
raw = open('/tmp/ai_scope_config.target.json').read()
json.dump({'value': raw, 'action': 'replace'}, open('/tmp/ai_scope_put.json','w'), ensure_ascii=False)
PY
curl -sS --noproxy '*' -b /tmp/xianyu-cookie.txt -X PUT \
  -H 'Content-Type: application/json' --data-binary @/tmp/ai_scope_put.json \
  http://127.0.0.1:59188/api/v1/settings/system/ai_scope_config
```
Expected: HTTP 200 且 `{"success":true}` 形态的 `OperationResponse`。

- [ ] **Step 3: 回读并逐字段比对**

```bash
python3 - <<'PY'
import json, subprocess
out = subprocess.check_output(['curl','-sS','--noproxy','*','-b','/tmp/xianyu-cookie.txt',
      'http://127.0.0.1:59188/api/v1/settings/system'], text=True)
raw = json.loads(out)['ai_scope_config']
live = json.loads(raw) if isinstance(raw, str) else raw
want = json.load(open('/tmp/ai_scope_config.target.json'))
assert live == want, '回读与写入不一致'
assert live['negative'], 'negative 为空，负向拦截失效'
print('回读一致，negative 非空')
PY
```
Expected: 打印一致结论。

- [ ] **Step 4: 用只读沙箱验证行为**

对四条真实问句逐条调用试跑沙箱（只读，不发送、不写归因表）：

```bash
for text in '一共多少钱' '什么价格' '全集一共多少集' '有度盘的吗'; do
  curl -sS --noproxy '*' -b /tmp/xianyu-cookie.txt \
    -H 'Content-Type: application/json' \
    -d "{\"account_id\":\"2206802628110\",\"text\":\"$text\"}" \
    http://127.0.0.1:59188/api/v1/chat/ai-simulate
  echo
done
```
Expected:
- 「一共多少钱」「什么价格」→ `intent=inquiry`、`takeover=true`
- 「全集一共多少集」→ `intent=stock`、不因 spec 被接管
- 「有度盘的吗」→ `intent=order`、`takeover=true`
- 任一问句出现两个意图（`ambiguous`）→ 停止，收窄 `inquiry` 的 match。

- [ ] **Step 5: 追加执行记录并 Commit**

记录变更前后差异、四条样本的实际返回（`intent`/`takeover`/`latency`）、回滚命令。

```bash
git add docs/ops/2026-12-11-ai-config-alignment.md
git commit -m "docs(ops): 对齐 AI 边界配置并记录沙箱验证"
```

---

### Task 3: 补齐两条缺失语料

**Files:**
- Modify: `docs/ops/2026-12-11-ai-config-alignment.md`（追加语料变更）

**Interfaces:**
- Consumes: Task 1 快照中的 `ai_knowledge_config`
- Produces: 线上 `ai_knowledge_config` 含 `invoice` 与 `shipping_time` 两条

- [ ] **Step 1: 确认商家口径（阻断点，必须先问）**

向王辉确认两个事实，任一未确认就用「不承诺」模板：

| 问题 | 若商家确认可开票 / 有明确时效 | 若未确认（安全模板） |
|---|---|---|
| 能否开发票 | answer 写确认的票种与流程 | 「发票需要人工确认：请把抬头和税号发我，我核实后回复你。」 |
| 发货时效 | answer 写确认的小时数或工作日 | 「发货时间以拍下后平台显示的预计发货时间为准，超时我会主动联系你。」 |

禁止把「以详情页为准」写进 answer：A4 已证明这类回避话术正是失败模式。

- [ ] **Step 2: 生成目标语料**

```bash
python3 - <<'PY'
import json
src = json.load(open('docs/ops/2026-12-11-ai-config-before.json'))
kb = src['ai_knowledge_config']
existing = {f['match'] for f in kb['faq']}
# answer 两段按 Step 1 的结论二选一，下面是未确认时的安全模板。
adds = [
  {'category': '售后', 'match': '发票|开票|开发票|要发票|能开票吗', 'answer': '发票需要人工确认：请把抬头和税号发我，我核实后回复你。'},
  {'category': '发货', 'match': '多久发货|什么时候发货|几天发货|发货时间|今天能发吗', 'answer': '发货时间以拍下后平台显示的预计发货时间为准，超时我会主动联系你。'},
]
for item in adds:
    if item['match'] not in existing:
        kb['faq'].append(item)
json.dump(kb, open('/tmp/ai_knowledge_config.target.json','w'), ensure_ascii=False)
print('FAQ 条数:', len(kb['faq']))
PY
```
Expected: 条数比线上多 2（若某条已存在则只多 1）。

- [ ] **Step 3: 写入并回读**

```bash
python3 - <<'PY'
import json
json.dump({'value': open('/tmp/ai_knowledge_config.target.json').read(), 'action': 'replace'},
          open('/tmp/ai_knowledge_put.json','w'), ensure_ascii=False)
PY
curl -sS --noproxy '*' -b /tmp/xianyu-cookie.txt -X PUT \
  -H 'Content-Type: application/json' --data-binary @/tmp/ai_knowledge_put.json \
  http://127.0.0.1:59188/api/v1/settings/system/ai_knowledge_config
python3 - <<'PY'
import json, subprocess
out = subprocess.check_output(['curl','-sS','--noproxy','*','-b','/tmp/xianyu-cookie.txt',
      'http://127.0.0.1:59188/api/v1/settings/system'], text=True)
raw = json.loads(out)['ai_knowledge_config']
live = json.loads(raw) if isinstance(raw, str) else raw
matches = [f['match'] for f in live['faq']]
assert any('发票' in m for m in matches), '发票条目未写入'
assert any('多久发货' in m for m in matches), '时效条目未写入'
print('回读含 2 条新语料，总条数', len(matches))
PY
```
Expected: 回读断言通过。

- [ ] **Step 4: 沙箱验证命中且不误命中**

```bash
for text in '能开发票吗' '多久发货' '有度盘的吗'; do
  curl -sS --noproxy '*' -b /tmp/xianyu-cookie.txt -H 'Content-Type: application/json' \
    -d "{\"account_id\":\"2206802628110\",\"text\":\"$text\"}" \
    http://127.0.0.1:59188/api/v1/chat/ai-simulate
  echo
done
```
Expected: 前两条回答里出现新增话术的关键句；第三条仍走卡密渠道事实，**不**出现「多久发货」话术（证明 match 未过宽）。

- [ ] **Step 5: Commit**

```bash
git add docs/ops/2026-12-11-ai-config-alignment.md
git commit -m "docs(ops): 补齐发票与发货时效语料并记录验证"
```

---

### Task 4: 基线守卫测试

**Files:**
- Create: `internal/engine/ai_scope_baseline_test.go`

**Interfaces:**
- Consumes: `internal/engine` 包的 `defaultScope`（同包测试可直接访问）
- Produces: 一个失败即说明"内置基线被改动"的契约测试；后续 Wave 4 的 `BuiltinIntentDefaults` 必须与它一致

- [ ] **Step 1: 写测试**

```go
package engine

import "testing"

// TestDefaultScopeIntentSwitches 锁定内置边界的意图开关，防止 spec/usage 被静默放开。
// 期望值与 docs/SDD.md A7 及 Wave 1 线上对齐结果一致：仅 spec 与 usage 不允许接管。
func TestDefaultScopeIntentSwitches(t *testing.T) {
	// want 是意图 id 到「是否允许 AI 接管」的期望表，顺序不作为断言目标。
	want := map[string]bool{
		IntentBargain: true, IntentRefund: true, IntentStock: true,
		IntentShipping: true, IntentOrder: true, IntentInquiry: true,
		IntentConsult: true, IntentSpec: false, IntentUsage: false,
	}
	// got 是内置边界实际编译出的开关表。
	got := make(map[string]bool, len(defaultScope.intents))
	for _, intent := range defaultScope.intents {
		got[intent.id] = intent.allowAI
	}
	for id, allow := range want {
		// ok 表示该意图是否存在于内置边界。
		value, ok := got[id]
		if !ok {
			t.Fatalf("内置边界缺少意图 %s", id)
		}
		if value != allow {
			t.Fatalf("意图 %s 的 allowAI=%v，期望 %v", id, value, allow)
		}
	}
}
```

- [ ] **Step 2: 跑测试确认通过（现状已符合）**

```bash
go test ./internal/engine -run TestDefaultScopeIntentSwitches -v -count=1
```
Expected: PASS。

- [ ] **Step 3: 反向验证测试有效**

临时把 `defaultScope` 里 `IntentSpec` 的 `allowAI` 改为 `true`，重跑测试。
Expected: FAIL，报「意图 spec 的 allowAI=true，期望 false」。改回原值后再次 PASS。

- [ ] **Step 4: 跑注释门禁与提交**

```bash
go run ./tools/commentlint -mode check -root .
make check
git add internal/engine/ai_scope_baseline_test.go
git commit -m "test(engine): 锁定内置边界意图开关"
```

---

## 本波次的完成判定

- 线上 `ai_scope_config` 回读含 `inquiry`、`spec.ai=false`、`usage.ai=false`、`negative` 非空。
- 沙箱四条问句的 `intent`/`takeover` 与 Task 2 Step 4 期望一致，无 `ambiguous`。
- 线上 `ai_knowledge_config` 含发票与时效两条，第三条样本不误命中。
- `TestDefaultScopeIntentSwitches` 在 `main` 上通过。
- `docs/ops/2026-12-11-ai-config-alignment.md` 含变更前后差异、验证输出、回滚命令。
- `docs/SDD.md` 的 A7 与 C3 行状态改为 `已生效`，并写明验证依据。
