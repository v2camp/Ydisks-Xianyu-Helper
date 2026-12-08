import { useCallback,useEffect,useRef,useState } from 'react';
import type { SaveBarState } from '../ui/SaveBar';
import type { UserIntegrationSettings } from '../api-contract/userIntegrations';
import { getUserIntegrations,updateUserIntegrations } from '../api-contract/userIntegrations';

/** DEFAULT_INTEGRATION_SAVE_SCOPE 是未声明作用域的保存请求使用的默认标识。 */
export const DEFAULT_INTEGRATION_SAVE_SCOPE = 'default';

/** UserIntegrationsState 是当前用户 AI、QQ 与 SMTP 集成配置的异步状态。 */
export interface UserIntegrationsState {
  /** settings 是当前用户的集成配置草稿；敏感键只含 configured 标记。 */
  settings: UserIntegrationSettings;
  /** loading 表示读取是否仍在进行。 */
  loading: boolean;
  /** loadError 是读取失败的用户可见文案。 */
  loadError: string;
  /** saveState 是最近一次保存的状态，供未声明作用域的调用方直接消费。 */
  saveState: SaveBarState;
  /** saveScope 是最近一次保存请求所属的作用域标识。 */
  saveScope: string;
  /** saveError 是保存失败的具体原因。 */
  saveError: string;
  /** saving 表示保存请求是否正在执行。 */
  saving: boolean;
  /** setSettings 更新集成配置草稿。 */
  setSettings: React.Dispatch<React.SetStateAction<UserIntegrationSettings>>;
  /** load 重新读取当前用户的集成配置。 */
  load: () => Promise<void>;
  /** save 保存当前草稿；override 用于只提交部分键，scope 用于标识发起保存的配置卡。 */
  save: (override?: UserIntegrationSettings, scope?: string) => Promise<void>;
  /** saveStateFor 读取指定配置卡的保存状态；非该卡发起的保存一律视为空闲。 */
  saveStateFor: (scope: string) => SaveBarState;
  /** resetSaveState 在成功提示结束后复位保存状态；传入 scope 时只复位该卡。 */
  resetSaveState: (scope?: string) => void;
}

/** useUserIntegrations 统一管理当前用户 AI、QQ 与 SMTP 配置的读取与保存，供多个 feature 共用。 */
export const useUserIntegrations = (): UserIntegrationsState => {
  // settings 保存当前用户的集成配置草稿。
  const [settings, setSettings] = useState<UserIntegrationSettings>({});
  // loading 表示读取是否仍在进行。
  const [loading, setLoading] = useState(true);
  // loadError 保存读取失败的用户可见文案。
  const [loadError, setLoadError] = useState('');
  // saving 表示保存请求是否正在执行。
  const [saving, setSaving] = useState(false);
  // saveState 保存最近一次保存请求的四态。
  const [saveState, setSaveState] = useState<SaveBarState>('idle');
  // saveScope 保存最近一次保存请求的发起作用域，用于按配置卡隔离反馈。
  const [saveScope, setSaveScope] = useState(DEFAULT_INTEGRATION_SAVE_SCOPE);
  // saveError 保存保存失败的具体原因。
  const [saveError, setSaveError] = useState('');
  // loadGeneration 隔离读取请求的旧响应；保存请求不得复用它，否则回读会让保存态永久悬挂。
  const loadGeneration = useRef(0);
  // loadAbort 保存当前读取请求的取消控制器。
  const loadAbort = useRef<AbortController | null>(null);
  // saveGeneration 隔离保存请求的旧响应，并允许后来的保存取代先前的保存。
  const saveGeneration = useRef(0);
  // saveAbort 保存当前保存请求的取消控制器。
  const saveAbort = useRef<AbortController | null>(null);

  // load 读取当前用户的集成配置并丢弃过期响应。
  const load = useCallback(/* 读取回调在组件挂载、保存成功后或手动刷新时执行。 */ async () => {
    // current 是本次读取的代次。
    const current = ++loadGeneration.current;
    loadAbort.current?.abort();
    // controller 允许卸载或下一次读取取消当前请求。
    const controller = new AbortController();
    loadAbort.current = controller;
    setLoading(true);
    setLoadError('');
    try {
      // result 是当前用户的集成配置，敏感键只含 configured 标记。
      const result = await getUserIntegrations({ signal: controller.signal });
      if (current !== loadGeneration.current) return;
      setSettings(result || {});
    } catch (/* error 是读取失败原因，不包含任何秘密值。 */ error) {
      if (current !== loadGeneration.current || controller.signal.aborted) return;
      console.error('加载用户集成配置失败', error);
      setLoadError('读取集成配置失败，请重试');
    } finally {
      if (current === loadGeneration.current) setLoading(false);
    }
  }, []);

  // save 提交当前集成配置草稿或调用方指定的局部载荷。
  const save = useCallback(/* 保存回调把草稿提交给用户集成接口。 */ async (override?: UserIntegrationSettings, scope: string = DEFAULT_INTEGRATION_SAVE_SCOPE) => {
    // current 是本次保存的代次；与 loadGeneration 分离，回读不会让本次保存态失去归属。
    const current = ++saveGeneration.current;
    // payload 是本次实际提交的载荷；局部编辑的配置卡用它收窄提交范围。
    const payload = override ?? settings;
    saveAbort.current?.abort();
    // controller 允许新的保存或卸载取消本次请求。
    const controller = new AbortController();
    saveAbort.current = controller;
    setSaveScope(scope);
    setSaveError('');
    if (Object.keys(payload).length === 0) {
      // 空载荷不发请求，也不覆盖服务端现值；只回收本次保存提示与被取代请求的忙碌状态。
      setSaving(false);
      setSaveState('success');
      return;
    }
    setSaving(true);
    setSaveState('saving');
    try {
      await updateUserIntegrations(payload, { signal: controller.signal });
      if (current !== saveGeneration.current) return;
      setSaveState('success');
      // 回读服务端真值：只有落库成功的键才会重新回显，避免把界面上的值当成已保存。
      await load();
    } catch (/* error 是保存失败原因，不包含任何秘密值。 */ error) {
      if (current !== saveGeneration.current || controller.signal.aborted) return;
      console.error('保存用户集成配置失败', error);
      setSaveError('保存失败，请检查输入后重试');
      setSaveState('error');
    } finally {
      if (current === saveGeneration.current) setSaving(false);
    }
  }, [load, settings]);

  // saveStateFor 只把反馈交给发起该次保存的配置卡，其他卡保持空闲可继续编辑保存。
  const saveStateFor = useCallback(
    // scope 是配置卡的稳定标识。
    (scope: string): SaveBarState => (saveState === 'idle' || saveScope === scope ? saveState : 'idle'),
    [saveScope, saveState],
  );

  // resetSaveState 在成功提示结束后复位保存态；传入 scope 时只复位该卡，避免清掉别处刚出现的反馈。
  const resetSaveState = useCallback(
    // scope 是请求复位的配置卡标识；缺省表示无条件复位。
    (scope?: string) => {
      if (scope !== undefined && saveScope !== scope) return;
      setSaveState('idle');
    },
    [saveScope],
  );

  useEffect(/* 挂载时读取一次，卸载时取消未完成请求。 */ () => {
    void load();
    return (/* cleanup 使旧响应失效并取消请求。 */ () => {
      loadGeneration.current += 1;
      loadAbort.current?.abort();
      saveGeneration.current += 1;
      saveAbort.current?.abort();
    });
  }, [load]);

  return { settings, loading, loadError, saveState, saveScope, saveError, saving, setSettings, load, save, saveStateFor, resetSaveState };
};
