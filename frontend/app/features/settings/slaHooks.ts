// slaHooks 管理发货 SLA 账号下拉的读取状态；网络请求只经由本 feature 的 api 适配层。
import { useEffect, useState } from 'react';
import { getSlaAccountOptions } from './api';
import type { SlaAccountOption } from './models';

/** SlaAccountOptionsState 是账号下拉 Hook 对外暴露的只读状态。 */
export interface SlaAccountOptionsState {
  /** accounts 是当前可添加的账号选项，未加载完成或读取失败时为空数组。 */
  accounts: SlaAccountOption[];
  /** loading 表示账号选项请求仍在进行中，成功或失败后回到 false。 */
  loading: boolean;
  /** error 是账号选项读取失败的可展示原因，正常时为空字符串。 */
  error: string;
}

/** useSlaAccountOptions 在挂载后读取账号下拉选项，卸载时取消请求并丢弃过期响应。 */
export const useSlaAccountOptions = (): SlaAccountOptionsState => {
  // accounts 是当前可用的账号下拉选项。
  const [accounts, setAccounts] = useState<SlaAccountOption[]>([]);
  // loading 标记账号选项请求是否仍在进行中。
  const [loading, setLoading] = useState(true);
  // error 保存账号选项读取失败的原因，成功时清空。
  const [error, setError] = useState('');

  useEffect(/* 本 effect 只在挂载时读取账号选项，并在卸载时中止在途请求。 */ () => {
    // controller 提供本次请求使用的取消信号，卸载时立即中止。
    const controller = new AbortController();
    // active 标识当前 effect 代次，卸载后的过期响应不得写回状态。
    let active = true;
    setLoading(true);
    setError('');
    getSlaAccountOptions({ signal: controller.signal })
      .then(/* options 是本次读取到的账号下拉选项，仅当前代次可以接收。 */ options => {
        if (!active) return;
        setAccounts(options);
        setLoading(false);
      })
      .catch(/* reason 是账号读取失败原因，仅当前代次展示错误。 */ (reason: unknown) => {
        if (!active) return;
        setAccounts([]);
        setError(reason instanceof Error ? reason.message : String(reason));
        setLoading(false);
      });
    return /* cleanup 中止请求并使当前代次失效，避免过期响应覆盖最新状态。 */ () => {
      active = false;
      controller.abort();
    };
  }, []);

  return { accounts, loading, error };
};
