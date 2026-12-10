# 发货 SLA 配置卡迁移 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 把发货 SLA 配置从订单页迁到系统设置页「安全阀门」区，改为受控卡片并复用页级保存条，订单页只保留倒计时消费端。

**Architecture:** 配置真搬迁到 settings feature（跨 feature 引用被 `featureArchitecture.test.ts` 禁止），解析/序列化逻辑随卡迁入；订单页删配置卡、Hook、解析、专用 API，保留 `SlaCountdownCell` 与 `slaCountdown.ts`。存储仍是系统设置 `delivery_sla_config`（scope=system），看门狗与 OrderDTO 计算完全不动。

**Tech Stack:** React + Vite + Vitest + TypeScript，Go e2e（Playwright）。

**Spec:** `docs/superpowers/specs/2026-12-10-delivery-sla-settings-migration-design.md`

## Global Constraints

- 实施必须在 `.worktree/<任务名>` 内完成；主工作区保持部署工作区，不直接改代码。
- 本机禁止并发跑多个 go 命令；`go test` 单测加 `-run TestName -v -count=1`。
- 新增或修改的声明必须有中文语义注释（`go run ./tools/commentlint -mode check -root .`、`npm --prefix frontend run comments:check`）。
- feature 之间禁止 import 对方内部文件；网络访问只能经本 feature `api.ts`；组件禁止直接 `fetch`。
- 存储键恒为 `delivery_sla_config`，系统设置 scope=system；不得写入用户设置或客服 Agent 租户配置。
- `api/openapi.yaml` 是唯一契约源；本任务不改契约，不改生成类型。
- 前端源码变更后必须 `npm run build --prefix frontend` 重建 `internal/webui/static`，并单开 `build(webui)` 提交。
- 本任务涉及页面渲染与触发类型变化，最终必须跑 `scripts/compose-functional.sh` 的 `webui-e2e-test`；合并后需再跑一次。
- 一条提交只做一件事，首行中文类型+简述，测试与改动同批。
- `Settings` chunk 预算当前 30KiB、实测 30218 字节，迁入后必须按实测值上调并写明理由。

## Review Focus

- 非法 JSON 被读入草稿后，页级保存是否会被历史非法值卡住：卡内加载时须回写合法草稿并保留提示；测试在 Task 2。
- 账号 ID 接口失败时，默认分钟数是否仍能编辑并保存：只禁用账号覆盖区，不阻断整页；测试在 Task 2。
- 白名单是否保留 `delivery_sla_config`：漏加会让页级保存静默丢键；测试在 Task 2。
- 订单页是否彻底无 SLA 配置入口但倒计时列仍在：测试在 Task 3。
- 迁入后 chunk 是否仍在预算内、e2e 落点是否同步：验证在 Task 4。

---

### Task 1: settings feature 接收 SLA 解析逻辑与保存白名单

**Files:**
- Create: `frontend/app/features/settings/slaState.ts`
- Create: `frontend/app/features/settings/slaState.test.ts`
- Modify: `frontend/app/features/settings/models.ts:52-58`
- Modify: `frontend/app/features/settings/constants.ts:40-53`
- Modify: `frontend/app/features/settings/state.test.ts:63-73`

**Interfaces:**
- Consumes: 无（本任务为被后续任务消费的基础层）。
- Produces: `DeliverySlaConfig`、`DEFAULT_DELIVERY_SLA_CONFIG`、`parseDeliverySlaConfig(raw: unknown): { config: DeliverySlaConfig; invalid: boolean }`、`serializeDeliverySlaConfig(config: DeliverySlaConfig): string`，均从 `slaState.ts` 导出；`SystemSettings['delivery_sla_config']` 字段；`SYSTEM_SETTING_KEYS` 含 `'delivery_sla_config'`。

- [ ] **Step 1: 写失败测试——解析与序列化语义**

在 `frontend/app/features/settings/slaState.test.ts` 写入（从 `orders/slaConfig.test.ts` 移植，import 指向 `./slaState`）：

```ts
import { describe, expect, test } from 'vitest';
import { DEFAULT_DELIVERY_SLA_CONFIG, parseDeliverySlaConfig, serializeDeliverySlaConfig } from './slaState';

describe('parseDeliverySlaConfig', () => {
  test('缺失或空白按默认关闭展示且不告警', () => {
    expect(parseDeliverySlaConfig(undefined)).toEqual({ config: DEFAULT_DELIVERY_SLA_CONFIG, invalid: false });
    expect(parseDeliverySlaConfig('   ')).toEqual({ config: DEFAULT_DELIVERY_SLA_CONFIG, invalid: false });
  });
  test('合法 JSON 解析默认分钟数与账号覆盖', () => {
    expect(parseDeliverySlaConfig(JSON.stringify({ default_minutes: 30, per_account: { acc1: 45, acc2: 0 } }))).toEqual({
      config: { default_minutes: 30, per_account: { acc1: 45, acc2: 0 } }, invalid: false,
    });
  });
  test('非法 JSON 与非对象回退默认并要求提示', () => {
    expect(parseDeliverySlaConfig('{not json')).toEqual({ config: DEFAULT_DELIVERY_SLA_CONFIG, invalid: true });
    expect(parseDeliverySlaConfig('[1,2]')).toEqual({ config: DEFAULT_DELIVERY_SLA_CONFIG, invalid: true });
  });
  test('非法分钟数回退默认并丢弃非法覆盖条目', () => {
    expect(parseDeliverySlaConfig(JSON.stringify({ default_minutes: -5, per_account: { good: 20, bad: 'x' } }))).toEqual({
      config: { default_minutes: 0, per_account: { good: 20 } }, invalid: false,
    });
  });
  test('序列化往返保持默认分钟数与账号覆盖', () => {
    const config = { default_minutes: 60, per_account: { acc1: 0, acc2: 90 } };
    expect(JSON.parse(serializeDeliverySlaConfig(config))).toEqual(config);
  });
});
```

- [ ] **Step 2: 运行测试确认失败**

Run: `npm --prefix frontend test -- app/features/settings/slaState.test.ts`
Expected: FAIL，提示找不到 `./slaState`。

- [ ] **Step 3: 实现 `slaState.ts`**

按上述导出签名实现。语义严格照搬 `frontend/app/features/orders/slaConfig.ts`：`coerceSlaMinutes` 对非有限数/负值回退，向下取整；空白原文不告警；非法原文与非对象告警；`per_account` 逐项校验丢弃非法条目。所有声明与字段写中文语义注释，说明单位（分钟）、0=关闭、`per_account` 以 cookie_id 为键。

- [ ] **Step 4: 运行测试确认通过**

Run: `npm --prefix frontend test -- app/features/settings/slaState.test.ts`
Expected: PASS，5 个测试全过。

- [ ] **Step 5: 写失败测试——白名单保留 SLA 键**

在 `frontend/app/features/settings/state.test.ts` 增加：

```ts
test('system 保存草稿保留 delivery_sla_config SLA JSON',
  () => {
    const slaJSON = JSON.stringify({ default_minutes: 45, per_account: { acc1: 0 } });
    expect(buildPersistableSettings({ ...settingsFixture, delivery_sla_config: slaJSON }, 'system')).toEqual({
      log_level: 'info',
      renewal_log_retention_days: 15,
      delivery_sla_config: slaJSON,
    });
  });
```

- [ ] **Step 6: 运行测试确认失败**

Run: `npm --prefix frontend test -- app/features/settings/state.test.ts`
Expected: FAIL，`delivery_sla_config` 被白名单裁掉。

- [ ] **Step 7: 补齐模型字段与白名单**

在 `frontend/app/features/settings/models.ts` 的 `SystemSettings` 内、`delivery_content_guard` 字段之后加：

```ts
  /** 发货 SLA 配置 JSON 字符串：default_minutes 为默认分钟数，per_account 以 cookie_id 为键覆盖，0 表示关闭。 */
  delivery_sla_config?: string;
```

在 `frontend/app/features/settings/constants.ts` 的 `SYSTEM_SETTING_KEYS` 中加 `'delivery_sla_config',`（放在 `'delivery_content_guard'` 之后）。

- [ ] **Step 8: 运行测试确认通过**

Run: `npm --prefix frontend test -- app/features/settings/state.test.ts`
Expected: PASS。

- [ ] **Step 9: 提交**

```bash
git add frontend/app/features/settings/slaState.ts frontend/app/features/settings/slaState.test.ts frontend/app/features/settings/models.ts frontend/app/features/settings/constants.ts frontend/app/features/settings/state.test.ts
git commit -m "feat(settings): 接收发货 SLA 配置解析与系统保存白名单"
```

---

### Task 2: settings feature 账号下拉 API 与受控 SLA 配置卡

**Files:**
- Create: `frontend/app/features/settings/slaHooks.ts`
- Create: `frontend/app/features/settings/slaHooks.test.tsx`
- Create: `frontend/app/features/settings/components/DeliverySlaConfigCard.tsx`
- Create: `frontend/app/features/settings/components/DeliverySlaConfigCard.test.tsx`
- Modify: `frontend/app/features/settings/api.ts:1-10`
- Modify: `frontend/app/features/settings/models.ts:58` 之后
- Modify: `frontend/app/features/settings/pages/Settings.tsx:16,163-202`
- Modify: `frontend/app/features/settings/pages/Settings.test.tsx:8-20,49-60,77-92`

**Interfaces:**
- Consumes: Task 1 的 `parseDeliverySlaConfig`、`serializeDeliverySlaConfig`、`DeliverySlaConfig`、`DEFAULT_DELIVERY_SLA_CONFIG`；`SystemSettings`（`settings/models.ts`）；`contractClient`、`runContractRequest`（`shared/api-contract/client`）。
- Produces: `getSlaAccountOptions(options?: RequestControlOptions): Promise<SlaAccountOption[]>`（`settings/api.ts`）；`SlaAccountOption`（`settings/models.ts`，字段 `cookie_id: string`、`label: string`）；`useSlaAccountOptions(): { accounts: SlaAccountOption[]; loading: boolean; error: string }`（`settings/slaHooks.ts`）；`DeliverySlaConfigCard`（受控组件，props 见 Step 5）。

- [ ] **Step 1: 写失败测试——账号下拉适配**

在 `frontend/app/features/settings/slaHooks.test.tsx` 写入：

```tsx
// @vitest-environment jsdom
import { act, renderHook, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, test, vi } from 'vitest';
import { getSlaAccountOptions } from './api';
import { useSlaAccountOptions } from './slaHooks';

vi.mock('./api', () => ({ getSlaAccountOptions: vi.fn() }));
const optionsMock = vi.mocked(getSlaAccountOptions);

beforeEach(() => {
  vi.clearAllMocks();
  optionsMock.mockResolvedValue([{ cookie_id: 'acc1', label: '账号一' }]);
});

describe('useSlaAccountOptions', () => {
  test('加载账号并在卸载时取消请求', async () => {
    const hook = renderHook(() => useSlaAccountOptions());
    await waitFor(() => expect(hook.result.current.accounts).toEqual([{ cookie_id: 'acc1', label: '账号一' }]));
    expect(hook.result.current.loading).toBe(false);
    expect(optionsMock.mock.calls[0][0]?.signal?.aborted).toBe(false);
    hook.unmount();
    expect(optionsMock.mock.calls[0][0]?.signal?.aborted).toBe(true);
  });
  test('账号接口失败时暴露错误且账号为空', async () => {
    optionsMock.mockRejectedValue(new Error('账号读取失败'));
    const hook = renderHook(() => useSlaAccountOptions());
    await waitFor(() => expect(hook.result.current.error).toContain('账号读取失败'));
    expect(hook.result.current.accounts).toEqual([]);
  });
});
```

- [ ] **Step 2: 运行测试确认失败**

Run: `npm --prefix frontend test -- app/features/settings/slaHooks.test.tsx`
Expected: FAIL，找不到 `./slaHooks` 与 `getSlaAccountOptions` 导出。

- [ ] **Step 3: 实现账号下拉适配与 Hook**

`frontend/app/features/settings/models.ts` 在 `SystemSettings` 之后加：

```ts
/** SlaAccountOption 是发货 SLA 账号覆盖下拉的一项，cookie_id 为写入配置的键，label 为展示名。 */
export interface SlaAccountOption {
  /** cookie_id 是账号标识，与 delivery_sla_config.per_account 的键一致。 */
  cookie_id: string;
  /** label 是账号备注名或 ID，仅用于展示。 */
  label: string;
}
```

`frontend/app/features/settings/api.ts`：import 增加 `SlaAccountOption`（本地模型）与 `RequestControlOptions`；新增：

```ts
/** getSlaAccountOptions 读取账号 ID 清单与摘要，生成 SLA 账号覆盖下拉项；摘要失败时降级为仅展示 ID。 */
export const getSlaAccountOptions = async (options?: RequestControlOptions): Promise<SlaAccountOption[]>
```

实现要点照搬 `orders/api.ts:82-97`：并行读 `/api/v1/accounts` 与 `/api/v1/accounts/details`（摘要失败 `catch` 为 `[]`），按 `cookie_id` 索引摘要，label 取 `remark || nickname || id`。网络只经 `runContractRequest` + `contractClient`，路径必须 `/api/v1` 前缀。注意 `settings/api.ts` 现有的 `vi.mock('./api')` 工厂在 `hooks.test.tsx` 和 `Settings.test.tsx` 中缺该导出会模块加载期崩，Step 7 会补。

`frontend/app/features/settings/slaHooks.ts` 实现 `useSlaAccountOptions()`：`useEffect` 内建 `AbortController`，调用 `getSlaAccountOptions({ signal })`，卸载时 `controller.abort()`；用布尔变量或 signal 判定丢弃过期响应；`error` 取 `Error.message`，取消不报错。中文注释覆盖返回值四个字段。

- [ ] **Step 4: 运行测试确认通过**

Run: `npm --prefix frontend test -- app/features/settings/slaHooks.test.tsx`
Expected: PASS。

- [ ] **Step 5: 写失败测试——受控卡行为**

在 `frontend/app/features/settings/components/DeliverySlaConfigCard.test.tsx` 写入：

```tsx
// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, describe, expect, test, vi } from 'vitest';
import { useSlaAccountOptions } from '../slaHooks';
import type { SystemSettings } from '../api';
import { DeliverySlaConfigCard } from './DeliverySlaConfigCard';

vi.mock('../slaHooks', () => ({ useSlaAccountOptions: vi.fn() }));
const accountsMock = vi.mocked(useSlaAccountOptions);
// accountsValue 是账号下拉的确定性替身。
const accountsValue = { accounts: [{ cookie_id: 'acc1', label: '账号一' }, { cookie_id: 'acc2', label: '账号二' }], loading: false, error: '' };

afterEach(() => { cleanup(); vi.clearAllMocks(); });

const renderCard = (settings: SystemSettings, onChange: (patch: Partial<SystemSettings>) => void) => {
  accountsMock.mockReturnValue(accountsValue);
  return render(<DeliverySlaConfigCard settings={settings} onChange={onChange} />);
};

describe('DeliverySlaConfigCard', () => {
  test('回填默认分钟数与账号覆盖，编辑只发补丁不自行保存', () => {
    const onChange = vi.fn();
    renderCard({ delivery_sla_config: JSON.stringify({ default_minutes: 30, per_account: { acc1: 45 } }) }, onChange);
    expect((screen.getByLabelText('默认分钟数') as HTMLInputElement).value).toBe('30');
    expect((screen.getByLabelText('覆盖分钟数 acc1') as HTMLInputElement).value).toBe('45');
    fireEvent.change(screen.getByLabelText('默认分钟数'), { target: { value: '60' } });
    expect(JSON.parse(onChange.mock.calls.at(-1)?.[0]?.delivery_sla_config ?? '{}')).toEqual({
      default_minutes: 60, per_account: { acc1: 45 },
    });
    expect(screen.queryByText('保存 SLA 配置')).toBeNull();
  });

  test('非法 JSON 回写合法草稿并保留提示', () => {
    const onChange = vi.fn();
    renderCard({ delivery_sla_config: '{not json' }, onChange);
    expect(screen.getByText(/配置 JSON 非法/)).toBeTruthy();
    expect((screen.getByLabelText('默认分钟数') as HTMLInputElement).value).toBe('0');
    expect(JSON.parse(onChange.mock.calls[0][0].delivery_sla_config ?? '{}')).toEqual({ default_minutes: 0, per_account: {} });
  });

  test('账号接口失败只禁用覆盖区，默认分钟仍可编辑', () => {
    const onChange = vi.fn();
    accountsMock.mockReturnValue({ accounts: [], loading: false, error: '账号读取失败' });
    renderCard({ delivery_sla_config: '{}' }, onChange);
    fireEvent.change(screen.getByLabelText('默认分钟数'), { target: { value: '20' } });
    expect(JSON.parse(onChange.mock.calls.at(-1)?.[0]?.delivery_sla_config ?? '{}').default_minutes).toBe(20);
    expect((screen.getByText('添加账号覆盖') as HTMLButtonElement).disabled).toBe(true);
  });

  test('覆盖行支持新增与删除', () => {
    const onChange = vi.fn();
    renderCard({ delivery_sla_config: JSON.stringify({ default_minutes: 30, per_account: { acc1: 30 } }) }, onChange);
    fireEvent.click(screen.getByText('添加账号覆盖'));
    expect(screen.getByLabelText('覆盖分钟数 acc2')).toBeTruthy();
    fireEvent.click(screen.getByLabelText('删除账号覆盖 acc1'));
    expect(screen.queryByLabelText('覆盖分钟数 acc1')).toBeNull();
  });
});
```

- [ ] **Step 6: 运行测试确认失败**

Run: `npm --prefix frontend test -- app/features/settings/components/DeliverySlaConfigCard.test.tsx`
Expected: FAIL，找不到 `./DeliverySlaConfigCard`。

- [ ] **Step 7: 实现受控配置卡**

新建 `frontend/app/features/settings/components/DeliverySlaConfigCard.tsx`，props：

```ts
// DeliverySlaConfigCardProps 描述系统设置页发货 SLA 配置卡的受控输入。
interface DeliverySlaConfigCardProps {
  /** settings 是当前系统配置草稿，SLA 原文保存在 delivery_sla_config。 */
  settings: SystemSettings;
  /** onChange 把 SLA JSON 补丁写回系统配置草稿，由页级保存条统一提交。 */
  onChange: (patch: Partial<SystemSettings>) => void;
}
```

实现要点：

- `parseDeliverySlaConfig(settings.delivery_sla_config)` 得到 `{ config, invalid }`，`invalid` 时渲染「配置 JSON 非法，已回退默认值；保存后覆盖为合法 JSON。」；用 `useEffect` 在 `invalid` 为真时 `onChange({ delivery_sla_config: serializeDeliverySlaConfig(DEFAULT_DELIVERY_SLA_CONFIG) })`，依赖数组取 `[settings.delivery_sla_config, invalid, onChange]`；回写后原文变为合法 JSON，`invalid` 转假，effect 不再触发。
- 卡片标题「发货 SLA」；描述「按付款时间计算发货时限；0 表示关闭。」；「0=关闭」只在默认分钟输入帮助文字里保留一次。
- 默认分钟 `<label htmlFor="delivery-sla-default-minutes">默认分钟数</label>` + `type="number" min={0}` + `className="w-full max-w-xs ios-input ..."`；`setDefaultMinutes` 归一非法/负值为 0。
- 账号覆盖：`useSlaAccountOptions()` 提供账号，`error` 非空时「添加账号覆盖」按钮 disabled 且显示错误文本；增删与账号迁移逻辑照搬旧卡（迁移用 `removeAccountOverride` + `upsertAccountOverride`）。
- 写补丁统一走 `onChange({ delivery_sla_config: serializeDeliverySlaConfig(next) })`；**不得**发网络请求、不得渲染独立保存按钮或 success/error 消息。
- 所有声明、字段、参数写中文语义注释。

同时补齐两个 mock 工厂：`frontend/app/features/settings/hooks.test.tsx:8-13` 与 `frontend/app/features/settings/pages/Settings.test.tsx:8-20` 的 `vi.mock('./api')` 工厂新增 `getSlaAccountOptions: vi.fn()`，避免模块加载期崩。

- [ ] **Step 8: 运行测试确认通过**

Run: `npm --prefix frontend test -- app/features/settings/components/DeliverySlaConfigCard.test.tsx app/features/settings/hooks.test.tsx app/features/settings/pages/Settings.test.tsx`
Expected: PASS。

- [ ] **Step 9: 挂载到系统设置页并写失败测试**

在 `frontend/app/features/settings/pages/Settings.test.tsx` 的 `SYSTEM_SETTINGS_FIXTURE` 加 `delivery_sla_config: '{"default_minutes":30,"per_account":{}}'`，在 `vi.mock('../api')` 工厂加 `getSlaAccountOptions: vi.fn()`，`beforeEach` 设 `vi.mocked(getSlaAccountOptions).mockResolvedValue([{ cookie_id: 'acc1', label: '账号一' }])`。新增测试：

```tsx
test('发货 SLA 卡随系统配置一起保存', async () => {
  render(<Settings />);
  expect(await screen.findByText('发货 SLA')).toBeTruthy();
  fireEvent.change(screen.getByLabelText('默认分钟数'), { target: { value: '75' } });
  fireEvent.click(screen.getByRole('button', { name: '保存系统配置' }));
  await waitFor(() => expect(updateSettingsMock).toHaveBeenCalledTimes(1));
  const payload = updateSettingsMock.mock.calls[0][0] as Record<string, unknown>;
  expect(JSON.parse(String(payload.delivery_sla_config))).toEqual({ default_minutes: 75, per_account: {} });
});
```

- [ ] **Step 10: 运行测试确认失败**

Run: `npm --prefix frontend test -- app/features/settings/pages/Settings.test.tsx`
Expected: FAIL，找不到「发货 SLA」。

- [ ] **Step 11: 挂载卡片**

`frontend/app/features/settings/pages/Settings.tsx`：import `DeliverySlaConfigCard`，在「安全阀门」区 `DeliveryGuardCard` 之后插入：

```tsx
<DeliverySlaConfigCard settings={settings} onChange={/* patch 把 SLA 草稿补丁合并进系统配置草稿。 */ patch => setSettings(current => current ? { ...current, ...patch } : current)} />
```

注意 `setSettings` 用函数式更新（AGENTS.md §1.4），不要写回闭包里的旧 `settings`。

- [ ] **Step 12: 运行测试确认通过**

Run: `npm --prefix frontend test -- app/features/settings/pages/Settings.test.tsx`
Expected: PASS。

- [ ] **Step 13: 提交**

```bash
git add frontend/app/features/settings/slaHooks.ts frontend/app/features/settings/slaHooks.test.tsx frontend/app/features/settings/components/DeliverySlaConfigCard.tsx frontend/app/features/settings/components/DeliverySlaConfigCard.test.tsx frontend/app/features/settings/api.ts frontend/app/features/settings/models.ts frontend/app/features/settings/hooks.test.tsx frontend/app/features/settings/pages/Settings.tsx frontend/app/features/settings/pages/Settings.test.tsx
git commit -m "feat(settings): 系统设置页挂载受控发货 SLA 配置卡"
```

---

### Task 3: orders feature 收缩为倒计时消费端

**Files:**
- Delete: `frontend/app/features/orders/components/DeliverySlaConfigCard.tsx`
- Delete: `frontend/app/features/orders/components/DeliverySlaConfigCard.test.tsx`
- Delete: `frontend/app/features/orders/slaConfigHooks.ts`
- Delete: `frontend/app/features/orders/slaConfig.ts`
- Delete: `frontend/app/features/orders/slaConfig.test.ts`
- Modify: `frontend/app/features/orders/api.ts:1-19,82-113`
- Modify: `frontend/app/features/orders/models.ts:145` 附近
- Modify: `frontend/app/features/orders/pages/OrderList.tsx:6,43-50,117-118`
- Modify: `frontend/app/shell/AuthenticatedShell.tsx:185`
- Modify: `frontend/app/features/orders/pages/OrderList.test.tsx:110-128`

**Interfaces:**
- Consumes: Task 2 的 settings 侧卡已可用，订单页不再提供配置入口。
- Produces: 订单页无 `isAdmin` prop；`OrderList` 默认导出签名变为无参；倒计时列与 `SlaCountdownCell` 原样保留。

- [ ] **Step 1: 写失败测试——订单页不再渲染 SLA 配置**

在 `frontend/app/features/orders/pages/OrderList.test.tsx` 的「筛选栏和同步保留」用例末尾加：

```tsx
expect(screen.queryByText('发货 SLA')).toBeNull();
expect(screen.queryByText('保存 SLA 配置')).toBeNull();
```

并把该用例的 `render(<OrderList />)` 改为 `render(<OrderList isAdmin />)`。

- [ ] **Step 2: 运行测试确认失败**

Run: `npm --prefix frontend test -- app/features/orders/pages/OrderList.test.tsx`
Expected: FAIL，管理员模式下仍能找到「发货 SLA」。

- [ ] **Step 3: 删除 orders 侧配置实现**

删除 Task 3 Files 中列出的 5 个文件。`frontend/app/features/orders/api.ts` 删除 `getSlaAccounts`、`getDeliverySlaConfigRaw`、`updateDeliverySlaConfig` 与 import 中的 `SlaAccountOption`、`normalizeSystemSettingsUpdate`；保留 `getAccountDetails`（`orders/hooks.ts:116` 仍用）。`frontend/app/features/orders/models.ts` 删除 `SlaAccountOption`。

- [ ] **Step 4: 订单页去掉管理员 prop 与配置卡**

`frontend/app/features/orders/pages/OrderList.tsx`：删除 `DeliverySlaConfigCard` import、`OrderListProps` 接口、`isAdmin` 解构与 `<DeliverySlaConfigCard visible={isAdmin} />`；组件签名改为 `const OrderList: React.FC = () =>`。`frontend/app/shell/AuthenticatedShell.tsx:185` 改为 `case 'orders': return <OrderList />;`。测试里的 `render(<OrderList isAdmin />)` 改回 `render(<OrderList />)`。

- [ ] **Step 5: 运行测试确认通过**

Run: `npm --prefix frontend test -- app/features/orders/pages/OrderList.test.tsx app/features/orders/slaCountdown.test.ts app/features/orders/components/SlaCountdownCell.test.tsx`
Expected: PASS，且倒计时相关测试保持绿。

- [ ] **Step 6: 运行架构与注释门禁**

Run: `go run ./tools/architecturecheck`
Run: `npm --prefix frontend run comments:check`
Run: `npm --prefix frontend run typecheck`
Expected: 全部 PASS，无跨 feature import、无缺中文注释、无悬空类型。

- [ ] **Step 7: 提交**

```bash
git add -A frontend/app/features/orders frontend/app/shell/AuthenticatedShell.tsx
git commit -m "refactor(orders): 移除订单页发货 SLA 配置卡"
```

---

### Task 4: 重建前端产物、校准 chunk 预算与同步 e2e 断言

**Files:**
- Modify: `frontend/bundleBoundary.test.ts:21-22`
- Modify: `internal/browser/webui_smoke_integration_test.go:496-513`
- Modified by build: `internal/webui/static/assets/*`

**Interfaces:**
- Consumes: Task 1-3 的全部前端改动。
- Produces: 重建后的嵌入产物；上调后的 `Settings` chunk 预算；e2e 对「设置页有 SLA 卡、订单页无配置卡」的断言。

- [ ] **Step 1: 写失败测试——e2e 落点断言**

在 `internal/browser/webui_smoke_integration_test.go` 的 `assertE2EPageRendered(t, page, errors, "/app/orders")` 之后加：

```go
// 订单页只保留倒计时列，SLA 配置入口已迁到系统设置页。
waitE2EForText(t, page, "发货倒计时", e2eNavigateTimeout)
// saveButtonCount 统计订单页残留的 SLA 保存按钮，必须为零。
saveButtonCount, countErr := page.GetByText("保存 SLA 配置", playwright.PageGetByTextOptions{Exact: playwright.Bool(false)}).Count()
if countErr != nil || saveButtonCount != 0 {
	failE2EWithScreenshot(t, page, fmt.Sprintf("订单页不应残留 SLA 配置保存按钮，实际计数 %d，错误 %v", saveButtonCount, countErr))
}
```

在系统设置页 `assertE2EPageRendered(t, page, errors, "/app/settings")` 之后、`assertMCPServiceCardFlow` 之前加：

```go
// 发货 SLA 配置卡必须随系统设置页挂载，证明配置入口已归位。
waitE2EForText(t, page, "发货 SLA", e2eNavigateTimeout)
```

- [ ] **Step 2: 运行测试确认失败**

该用例依赖容器与真实 Chromium，本机不直接跑。确认改动已写入、且 `go test ./internal/browser -run TestWebUISmokeAdminFlow -count=1` 在无服务时不会误报 PASS（预期因连接失败跳过或失败，不作为门禁）。

- [ ] **Step 3: 重建前端嵌入产物**

Run: `npm run build --prefix frontend`
Expected: PASS，`internal/webui/static/assets/` 生成新的 `Settings-*.js` 与 `OrderList-*.js`。

- [ ] **Step 4: 测量并校准 Settings chunk 预算**

Run: `ls -l internal/webui/static/assets/Settings-*.js internal/webui/static/assets/OrderList-*.js`
把 `frontend/bundleBoundary.test.ts` 的 `Settings` 预算改为大于实测字节的最近 4KiB 边界，注释写明「发货 SLA 卡迁入后实测 N 字节」。确认 `OrderList` 实测仍小于 40KiB；若明显下降不必下调预算，避免扩大改动面。

- [ ] **Step 5: 运行预算与本机全量门禁**

Run: `npm --prefix frontend test -- bundleBoundary.test.ts`
Run: `make check`
Expected: 全部 PASS。

- [ ] **Step 6: 提交前端产物与预算校准**

```bash
git add frontend/bundleBoundary.test.ts internal/webui/static
git commit -m "build(webui): 重建前端嵌入产物并校准 Settings 分片预算"
```

- [ ] **Step 7: 提交 e2e 断言**

```bash
git add internal/browser/webui_smoke_integration_test.go
git commit -m "test(e2e): 同步发货 SLA 配置卡迁移后的落点断言"
```

- [ ] **Step 8: 容器 e2e 门禁**

Run（在 worktree 内，先 `docker compose ls` 确认项目名）：

```bash
docker compose ls
sh scripts/compose-functional.sh build seed-sqlite
sh scripts/compose-functional.sh build webui-e2e-test
sh scripts/compose-functional.sh run --rm webui-e2e-test
```

Expected: PASS，`TestWebUISmokeAdminFlow` 通过且生产容器未被改动。合并到 main 后需再跑一次同上门禁。

---

## 合并与收尾

- 在 worktree 内依次执行 `git log --oneline` 核对 7 条提交，再回主工作区 `git merge --no-ff <分支名>`。
- 合并后重跑 Task 4 Step 8 的容器 e2e 门禁，确认合入产物与测试一致。
- 按项目规则评估是否打 `-local` tag：本次为跨多文件结构改动，属「大的改进」，合并后打 tag 并记录回滚方式。
- 合并后用 `git worktree remove` 清理 worktree。
