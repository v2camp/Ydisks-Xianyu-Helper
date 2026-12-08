import { useCallback,useEffect,useRef,useState } from 'react';
import { cancelOpsPendingAction,cancelOpsTurn,confirmOpsPendingAction,getOpsAgentPushSettings,getOpsAutoApprove,getOpsChannels,getOpsPendingActions,getOpsThreadMessages,getOpsThreads,isOpsTurnConflict,listOpsNotifyChannels,saveOpsAgentPushSettings,sendOpsThreadMessage,setOpsAutoApprove } from './api';
import type { OpsAgentPushSettings,OpsChannelView,OpsNotifyChannelView,OpsPendingActionView,OpsThreadMessageView,OpsThreadView } from './models';
import { EMPTY_OPS_PUSH_SETTINGS } from './models';
import { EMPTY_STREAMING,applyDelta,ensureTodayThread,isHistoricalThread,mergeThreadMessages,parseOpsEventFrame,upsertPendingAction,upsertToolStep } from './state';
import type { OpsStreamingState } from './state';
import { useUserEventsByPrefix } from '../../../shared/realtime/userEvents';
import { useUserIntegrations } from '../../../shared/async/useUserIntegrations';

/** OPS_THREAD_PAGE_LIMIT 是线程列表默认读取条数。 */
const OPS_THREAD_PAGE_LIMIT = 30;
/** OPS_MESSAGE_PAGE_LIMIT 是线程消息单页条数。 */
const OPS_MESSAGE_PAGE_LIMIT = 50;
/** OPS_PENDING_ACTION_LIMIT 是单线程待确认动作读取条数。 */
const OPS_PENDING_ACTION_LIMIT = 50;

/** localDateLabel 把浏览器本地日期格式化为 YYYY-MM-DD，用于选中今日线程。 */
const localDateLabel = (date: Date = new Date()): string => {
  // month 是补零后的一基月份文本。
  const month = String(date.getMonth() + 1).padStart(2, '0');
  // day 是补零后的日期文本。
  const day = String(date.getDate()).padStart(2, '0');
  return `${date.getFullYear()}-${month}-${day}`;
};

/** isOpsAbortError 判断错误是否来自主动取消，取消不向页面展示。 */
const isOpsAbortError = (error: unknown): boolean => error instanceof Error && error.message === '请求已取消';

/** opsErrorText 提取用户可见错误文本；非 Error 使用回退文案。 */
const opsErrorText = (error: unknown, fallback: string): string => (error instanceof Error && error.message ? error.message : fallback);

/** UseOpsThreadsResult 是运营后台对话数据层的完整返回契约。 */
export interface UseOpsThreadsResult {
  /** threads 是按日期倒序的运营线程列表。 */
  threads: OpsThreadView[];
  /** selectedThread 是当前选中的线程；null 表示尚未选择。 */
  selectedThread: OpsThreadView | null;
  /** messages 是当前线程按时间正序的消息流。 */
  messages: OpsThreadMessageView[];
  /** pendingActions 是当前线程的待确认动作列表。 */
  pendingActions: OpsPendingActionView[];
  /** agentStatus 是 Agent 运行状态：running、completed、failed 或空串。 */
  agentStatus: string;
  /** streaming 是本回合的流式过程；落库消息到达或线程切换时清空。 */
  streaming: OpsStreamingState;
  /** loading 表示线程列表是否正在读取。 */
  loading: boolean;
  /** messagesLoading 表示当前线程消息是否正在读取。 */
  messagesLoading: boolean;
  /** hasMoreMessages 表示当前线程是否还有更早消息可加载。 */
  hasMoreMessages: boolean;
  /** sending 表示管理员消息是否正在发送。 */
  sending: boolean;
  /** error 保存最近一次读取、发送或动作失败信息；空串表示无错误。 */
  error: string;
  /** notice 保存动作成功等轻提示；空串表示无提示。 */
  notice: string;
  /** draft 是输入框草稿；发送成功后自动清空。 */
  draft: string;
  /** setDraft 更新输入框草稿。 */
  setDraft: (value: string) => void;
  /** selectThread 切换当前线程并重新读取消息与动作。 */
  selectThread: (thread: OpsThreadView) => void;
  /** loadOlderMessages 从当前消息流首条之前加载更早一页。 */
  loadOlderMessages: () => void;
  /** send 向今日线程发送一条管理员消息；历史线程或空文本直接拒绝。 */
  send: (content: string) => Promise<boolean>;
  /** confirmAction 确认并执行指定待确认动作。 */
  confirmAction: (actionId: number) => Promise<boolean>;
  /** cancelAction 取消指定待确认动作。 */
  cancelAction: (actionId: number) => Promise<boolean>;
  /** cancelTurn 取消当前线程的在途回合；没有在途回合时返回 false。 */
  cancelTurn: () => Promise<boolean>;
  /** refresh 重新读取线程列表并保留当前选中线程。 */
  refresh: () => void;
}

/** useOpsThreads 管理线程列表、消息分页、发送、动作确认与运营实时事件。 */
export const useOpsThreads = (): UseOpsThreadsResult => {
  // threads 保存按日期倒序的线程列表。
  const [threads, setThreads] = useState<OpsThreadView[]>([]);
  // selectedThread 是当前选中的线程；切换线程会重置消息与动作。
  const [selectedThread, setSelectedThread] = useState<OpsThreadView | null>(null);
  // messages 保存当前线程按时间正序的消息流。
  const [messages, setMessages] = useState<OpsThreadMessageView[]>([]);
  // pendingActions 保存当前线程的待确认动作列表。
  const [pendingActions, setPendingActions] = useState<OpsPendingActionView[]>([]);
  // agentStatus 保存 Agent 运行状态；线程切换时重置。
  const [agentStatus, setAgentStatus] = useState('');
  // streaming 保存本回合的流式正文与工具步骤；不落库，收到落库消息即清空。
  const [streaming, setStreaming] = useState<OpsStreamingState>(EMPTY_STREAMING);
  // loading 表示线程列表是否正在读取。
  const [loading, setLoading] = useState(false);
  // messagesLoading 表示当前线程消息是否正在读取。
  const [messagesLoading, setMessagesLoading] = useState(false);
  // hasMoreMessages 表示当前线程是否还有更早消息可加载。
  const [hasMoreMessages, setHasMoreMessages] = useState(false);
  // sending 表示管理员消息是否正在发送，单飞期间拒绝再次发送。
  const [sending, setSending] = useState(false);
  // error 保存最近一次失败信息。
  const [error, setError] = useState('');
  // notice 保存动作成功等轻提示。
  const [notice, setNotice] = useState('');
  // draft 是输入框草稿；发送成功后清空。
  const [draft, setDraft] = useState('');

  // threadsController 保存当前可取消的线程列表请求。
  const threadsController = useRef<AbortController | null>(null);
  // threadsSequence 递增标记最新的线程列表读取代次。
  const threadsSequence = useRef(0);
  // messagesController 保存当前可取消的消息读取请求。
  const messagesController = useRef<AbortController | null>(null);
  // messagesSequence 递增标记最新的消息读取代次，切换线程后丢弃旧响应。
  const messagesSequence = useRef(0);
  // actionsController 保存当前可取消的动作列表请求。
  const actionsController = useRef<AbortController | null>(null);
  // actionsSequence 递增标记最新的动作列表读取代次。
  const actionsSequence = useRef(0);
  // sendController 保存当前可取消的发送请求，卸载时中止。
  const sendController = useRef<AbortController | null>(null);
  // actionController 保存当前可取消的动作确认或取消请求。
  const actionController = useRef<AbortController | null>(null);
  // selectedThreadRef 保存最新选中线程，供实时帧与晚到响应判断归属。
  const selectedThreadRef = useRef<OpsThreadView | null>(null);

  // selectedThreadRef 在每次渲染后同步最新值，避免实时回调读取过期线程。
  selectedThreadRef.current = selectedThread;

  /** loadMessages 读取线程消息；beforeId 缺省读取最新一页，append 为真时合并更早一页。 */
  const loadMessages = useCallback(/* 当前回调封装消息读取的取消、代次与分页合并。 */ (threadId: number, beforeId: number | undefined, append: boolean) => {
    messagesController.current?.abort();
    // controller 是本次消息请求的取消控制器。
    const controller = new AbortController();
    messagesController.current = controller;
    messagesSequence.current += 1;
    // sequence 是本次消息读取的代次，晚到的旧响应会因代次不符被丢弃。
    const sequence = messagesSequence.current;
    setMessagesLoading(true);
    setError('');
    void getOpsThreadMessages(threadId, beforeId, OPS_MESSAGE_PAGE_LIMIT, { signal: controller.signal })
      .then(/* page 是归一后的线程消息分页结果。 */ page => {
        if (sequence !== messagesSequence.current || controller.signal.aborted) return;
        setMessages(/* updater 按追加或替换合并消息，并按主键去重升序。 */ current => (append ? mergeThreadMessages(current, page.messages) : page.messages));
        setHasMoreMessages(page.hasMore);
      })
      .catch(/* reason 是消息读取失败或取消原因；取消不提示。 */ reason => {
        if (sequence !== messagesSequence.current || isOpsAbortError(reason)) return;
        setError(opsErrorText(reason, '读取线程消息失败'));
      })
      .finally(/* 当前回调在消息读取结束后收敛加载标记。 */ () => {
        if (sequence === messagesSequence.current) setMessagesLoading(false);
      });
  }, []);

  /** loadPendingActions 读取指定线程的待确认动作列表。 */
  const loadPendingActions = useCallback(/* 当前回调封装动作列表读取的取消与代次。 */ (threadId: number) => {
    actionsController.current?.abort();
    // controller 是本次动作列表请求的取消控制器。
    const controller = new AbortController();
    actionsController.current = controller;
    actionsSequence.current += 1;
    // sequence 是本次动作列表读取的代次。
    const sequence = actionsSequence.current;
    void getOpsPendingActions(threadId, OPS_PENDING_ACTION_LIMIT, { signal: controller.signal })
      .then(/* list 是归一后的待确认动作列表。 */ list => {
        if (sequence !== actionsSequence.current || controller.signal.aborted) return;
        setPendingActions(list);
      })
      .catch(/* reason 是动作列表读取失败或取消原因；取消不提示。 */ reason => {
        if (sequence !== actionsSequence.current || isOpsAbortError(reason)) return;
        setError(opsErrorText(reason, '读取待确认动作失败'));
      });
  }, []);

  /** selectThread 切换当前线程，清空旧消息与动作后并行加载最新数据。 */
  const selectThread = useCallback(/* 当前回调切换选中线程并重置派生状态。 */ (thread: OpsThreadView) => {
    messagesController.current?.abort();
    actionsController.current?.abort();
    messagesSequence.current += 1;
    actionsSequence.current += 1;
    setSelectedThread(thread);
    setMessages([]);
    setPendingActions([]);
    setHasMoreMessages(false);
    setAgentStatus('');
    setStreaming(EMPTY_STREAMING);
    setError('');
    setNotice('');
    if (thread.id <= 0) return;
    loadMessages(thread.id, undefined, false);
    loadPendingActions(thread.id);
  }, [loadMessages, loadPendingActions]);

  /** loadThreads 读取线程列表；preserveSelection 为真时优先保留当前选中线程。 */
  const loadThreads = useCallback(/* 当前回调封装线程列表读取、取消、代次与默认选中。 */ (preserveSelection: boolean) => {
    threadsController.current?.abort();
    // controller 是本次线程列表请求的取消控制器。
    const controller = new AbortController();
    threadsController.current = controller;
    threadsSequence.current += 1;
    // sequence 是本次线程列表读取的代次。
    const sequence = threadsSequence.current;
    setLoading(true);
    setError('');
    void getOpsThreads(OPS_THREAD_PAGE_LIMIT, { signal: controller.signal })
      .then(/* list 是归一后的线程列表，按服务端日期倒序。 */ list => {
        if (sequence !== threadsSequence.current || controller.signal.aborted) return;
        // today 是浏览器本地今日日期，用于补齐今日占位线程与自动选中。
        const today = localDateLabel();
        // ensured 是补齐今日占位线程后的展示列表；当天没有消息时也能开始第一轮对话。
        const ensured = ensureTodayThread(list, today);
        setThreads(ensured);
        // currentID 是刷新前选中的线程主键，用于保留用户正在阅读的线程。
        const currentID = selectedThreadRef.current?.id;
        // preserved 是刷新后仍存在的原选中线程；今日占位线程按日期保留。
        const preserved = preserveSelection
          ? ensured.find(/* thread 是当前比较的线程项。 */ thread => thread.id === currentID || (currentID === 0 && thread.threadDate === today))
          : undefined;
        // target 是本次应选中的线程：优先原选中，其次今日，最后列表首条。
        const target = preserved ?? ensured.find(/* thread 是当前比较的线程项。 */ thread => thread.threadDate === today) ?? ensured[0];
        if (target) {
          selectThread(target);
          return;
        }
        setSelectedThread(null);
        setMessages([]);
        setPendingActions([]);
        setHasMoreMessages(false);
        setAgentStatus('');
      })
      .catch(/* reason 是线程列表读取失败或取消原因；取消不提示。 */ reason => {
        if (sequence !== threadsSequence.current || isOpsAbortError(reason)) return;
        setError(opsErrorText(reason, '读取运营线程失败'));
      })
      .finally(/* 当前回调在线程列表读取结束后收敛加载标记。 */ () => {
        if (sequence === threadsSequence.current) setLoading(false);
      });
  }, [selectThread]);

  /** refresh 重新读取线程列表并保留当前选中线程。 */
  const refresh = useCallback(/* 当前回调保留选中线程刷新列表。 */ () => loadThreads(true), [loadThreads]);

  /** loadOlderMessages 以当前首条消息主键为游标加载更早一页。 */
  const loadOlderMessages = useCallback(/* 当前回调按首条消息主键分页加载更早消息。 */ () => {
    if (!selectedThread || selectedThread.id <= 0 || messages.length === 0 || messagesLoading) return;
    loadMessages(selectedThread.id, messages[0].id, true);
  }, [loadMessages, messages, messagesLoading, selectedThread]);

  /** send 向今日线程发送管理员消息；历史线程在 Hook 层直接拒绝。 */
  const send = useCallback(/* 当前回调封装发送的守卫、取消、去重合并与 409 映射。 */ async (content: string): Promise<boolean> => {
    // trimmed 是去除首尾空白后的待发送文本。
    const trimmed = content.trim();
    // target 是发送开始时的线程快照，响应到达时用于判断是否仍停留在原线程。
    const target = selectedThreadRef.current;
    if (!target || sending || trimmed === '') return false;
    // placeholderThread 表示当前选中的是今日占位线程，发送成功后由真实线程替换。
    const placeholderThread = target.id <= 0;
    if (!placeholderThread && isHistoricalThread(target.threadDate, localDateLabel())) {
      setError('历史会话只读，无法发送');
      return false;
    }
    sendController.current?.abort();
    // controller 是本次发送请求的取消控制器。
    const controller = new AbortController();
    sendController.current = controller;
    setSending(true);
    setError('');
    setNotice('');
    try {
      // result 是发送成功后服务端返回的管理员消息与线程摘要。
      const result = await sendOpsThreadMessage(trimmed, { signal: controller.signal });
      if (controller.signal.aborted) return false;
      // 仍停留在原线程或今日占位线程时才把消息并入当前消息流，避免串到已切换的线程。
      if (selectedThreadRef.current?.id === target.id) {
        setMessages(/* updater 合并返回消息并按主键去重，抵消 WS 回显重复。 */ current => mergeThreadMessages(current, [result.message]));
        setSelectedThread(/* 今日占位线程在发送成功后替换为服务端返回的真实线程。 */ result.thread);
      }
      setThreads(/* updater 用返回线程替换列表项，缺失时插入首位。 */ current => {
        // withoutPlaceholder 是移除今日占位线程后的列表副本。
        const withoutPlaceholder = current.filter(/* thread 是当前列表项。 */ thread => thread.id > 0);
        if (withoutPlaceholder.some(/* thread 是当前比较的线程项。 */ thread => thread.id === result.thread.id)) {
          return withoutPlaceholder.map(/* thread 是当前列表项，命中时替换为最新摘要。 */ thread => (thread.id === result.thread.id ? result.thread : thread));
        }
        return [result.thread, ...withoutPlaceholder];
      });
      // 发送成功后服务端已启动 Agent 回合；乐观置为运行中，避免首条消息场景错过 running 帧后重复发送。
      setAgentStatus('running');
      setDraft(/* updater 仅在草稿仍是本次发送文本时清空。 */ current => (current.trim() === trimmed ? '' : current));
      return true;
    } catch (/* reason 是发送失败或取消原因；取消不提示。 */ reason) {
      if (controller.signal.aborted || isOpsAbortError(reason)) return false;
      if (isOpsTurnConflict(reason)) {
        setError('Agent 正在处理上一条消息，请稍后再试');
        return false;
      }
      setError(opsErrorText(reason, '发送消息失败'));
      return false;
    } finally {
      if (!controller.signal.aborted) setSending(false);
    }
  }, [sending]);

  /** resolveAction 确认或取消待确认动作，并用服务端返回状态覆盖本地动作。 */
  const resolveAction = useCallback(/* 当前回调封装动作确认与取消的共用流程。 */ async (actionId: number, mode: 'confirm' | 'cancel'): Promise<boolean> => {
    actionController.current?.abort();
    // controller 是本次动作请求的取消控制器。
    const controller = new AbortController();
    actionController.current = controller;
    setError('');
    setNotice('');
    try {
      // updated 是服务端处理后的动作状态。
      const updated = mode === 'confirm'
        ? await confirmOpsPendingAction(actionId, { signal: controller.signal })
        : await cancelOpsPendingAction(actionId, { signal: controller.signal });
      if (controller.signal.aborted) return false;
      if (selectedThreadRef.current?.id === updated.threadId) {
        setPendingActions(/* updater 按动作主键覆盖最新状态。 */ current => upsertPendingAction(current, updated));
      }
      setNotice(mode === 'confirm' ? '已确认并执行动作' : '已取消动作');
      return true;
    } catch (/* reason 是动作失败或取消原因；取消不提示。 */ reason) {
      if (controller.signal.aborted || isOpsAbortError(reason)) return false;
      setError(opsErrorText(reason, mode === 'confirm' ? '确认动作失败' : '取消动作失败'));
      return false;
    }
  }, []);

  /** cancelTurn 取消当前线程的在途回合，成功后立即清空运行状态与流式预览。 */
  const cancelTurn = useCallback(/* 当前回调取消在途回合并收口界面状态。 */ async (): Promise<boolean> => {
    // thread 是当前选中线程；今日占位线程尚未落库，没有可取消的回合。
    const thread = selectedThreadRef.current;
    if (!thread || thread.id <= 0) return false;
    try {
      await cancelOpsTurn(thread.id);
      setAgentStatus('cancelled');
      setStreaming(EMPTY_STREAMING);
      return true;
    } catch (/* reason 是取消失败或取消原因。 */ reason) {
      if (isOpsAbortError(reason)) return false;
      setError(opsErrorText(reason, '取消回合失败'));
      return false;
    }
  }, []);

  /** confirmAction 确认并执行指定待确认动作。 */
  const confirmAction = useCallback(/* 当前回调以确认模式执行动作。 */ (actionId: number): Promise<boolean> => resolveAction(actionId, 'confirm'), [resolveAction]);

  /** cancelAction 取消指定待确认动作。 */
  const cancelAction = useCallback(/* 当前回调以取消模式执行动作。 */ (actionId: number): Promise<boolean> => resolveAction(actionId, 'cancel'), [resolveAction]);

  // mountEffect 在挂载时读取首屏线程列表，并在卸载时中止全部在途请求。
  useEffect(/* 当前副作用触发首屏线程读取并返回卸载清理。 */ () => {
    loadThreads(false);
    return /* 清理函数取消线程、消息、动作与发送请求，防止卸载后写入状态。 */ () => {
      threadsController.current?.abort();
      messagesController.current?.abort();
      actionsController.current?.abort();
      sendController.current?.abort();
      actionController.current?.abort();
    };
  }, [loadThreads]);

  useUserEventsByPrefix(['ops.'], /* 当前回调只处理属于选中线程的运营实时帧。 */ frame => {
    // parsed 是归一后的运营帧；未知类型或缺少载荷时忽略。
    const parsed = parseOpsEventFrame(frame);
    if (!parsed) return;
    if (selectedThreadRef.current?.id !== parsed.threadId) return;
    if (parsed.message) {
      // incoming 是实时到达的单条线程消息。
      const incoming = parsed.message;
      setMessages(/* updater 合并实时消息并按主键去重。 */ current => mergeThreadMessages(current, [incoming]));
      // Agent 回复落库后流式预览不再需要，直接收口避免与正式气泡重复。
      if (incoming.actor === 'agent') setStreaming(EMPTY_STREAMING);
    }
    if (parsed.pendingAction) {
      // action 是实时到达或更新的待确认动作。
      const action = parsed.pendingAction;
      setPendingActions(/* updater 按动作主键覆盖最新状态。 */ current => upsertPendingAction(current, action));
    }
    if (parsed.type === 'ops.agent_status' && typeof parsed.status === 'string') {
      setAgentStatus(parsed.status);
      // 终态表示回合已结束，无论成功失败都清空流式预览。
      if (parsed.status !== 'running') setStreaming(EMPTY_STREAMING);
    }
    if (parsed.type === 'ops.delta' && typeof parsed.delta === 'string') {
      // delta 是本次增量的累积正文。
      const delta = parsed.delta;
      // seq 是本次增量的序号；落后于已应用值时由 applyDelta 丢弃。
      const seq = parsed.seq ?? 0;
      setStreaming(/* updater 应用增量并保留工具步骤。 */ current => ({ ...current, ...applyDelta(current, delta, seq) }));
    }
    if (parsed.tool) {
      // step 是本次工具过程快照；开始与结束事件按调用标识合并成一条。
      const step = parsed.tool;
      setStreaming(/* updater 按调用标识合并工具步骤。 */ current => ({ ...current, tools: upsertToolStep(current.tools, step) }));
    }
  });

  return {
    threads, selectedThread, messages, pendingActions, agentStatus, streaming,
    loading, messagesLoading, hasMoreMessages, sending, error, notice, draft, setDraft,
    selectThread, loadOlderMessages, send, confirmAction, cancelAction, cancelTurn, refresh,
  };
};

/** UseOpsAutoApproveResult 是免授权开关 Hook 的返回契约。 */
export interface UseOpsAutoApproveResult {
  /** enabled 表示免授权是否开启。 */
  enabled: boolean;
  /** loading 表示首次读取是否进行中。 */
  loading: boolean;
  /** saving 表示保存请求是否进行中。 */
  saving: boolean;
  /** error 保存读取或保存失败信息；空串表示无错误。 */
  error: string;
  /** setEnabled 保存开关状态，成功后以本地状态为准展示。 */
  setEnabled: (enabled: boolean) => Promise<boolean>;
  /** refresh 重新读取开关状态。 */
  refresh: () => void;
}

/** useOpsAutoApprove 读取并保存用户级免授权开关 ops.auto_approve。 */
export const useOpsAutoApprove = (): UseOpsAutoApproveResult => {
  // enabled 表示免授权开关当前是否开启。
  const [enabled, setEnabledState] = useState(false);
  // loading 表示首次读取是否进行中。
  const [loading, setLoading] = useState(false);
  // saving 表示保存请求是否进行中。
  const [saving, setSaving] = useState(false);
  // error 保存读取或保存失败信息。
  const [error, setError] = useState('');
  // loadController 保存可取消的读取请求。
  const loadController = useRef<AbortController | null>(null);
  // saveController 保存可取消的保存请求。
  const saveController = useRef<AbortController | null>(null);
  // loadSequence 递增标记最新读取代次。
  const loadSequence = useRef(0);

  /** reload 重新读取免授权开关。 */
  const reload = useCallback(/* 当前回调封装免授权状态读取的取消与代次。 */ () => {
    loadController.current?.abort();
    // controller 是本次读取的取消控制器。
    const controller = new AbortController();
    loadController.current = controller;
    loadSequence.current += 1;
    // sequence 是本次读取的代次。
    const sequence = loadSequence.current;
    setLoading(true);
    setError('');
    void getOpsAutoApprove({ signal: controller.signal })
      .then(/* value 是服务端归一后的开关状态。 */ value => {
        if (sequence !== loadSequence.current || controller.signal.aborted) return;
        setEnabledState(value);
      })
      .catch(/* reason 是读取失败或取消原因；取消不提示。 */ reason => {
        if (sequence !== loadSequence.current || isOpsAbortError(reason)) return;
        setError(opsErrorText(reason, '读取免授权开关失败'));
      })
      .finally(/* 当前回调在读取结束后收敛加载标记。 */ () => {
        if (sequence === loadSequence.current) setLoading(false);
      });
  }, []);

  /** setEnabled 保存免授权开关；失败时保留原状态并返回 false。 */
  const setEnabled = useCallback(/* 当前回调封装开关保存的取消与错误处理。 */ async (next: boolean): Promise<boolean> => {
    saveController.current?.abort();
    // controller 是本次保存的取消控制器。
    const controller = new AbortController();
    saveController.current = controller;
    setSaving(true);
    setError('');
    try {
      await setOpsAutoApprove(next, { signal: controller.signal });
      if (controller.signal.aborted) return false;
      setEnabledState(next);
      return true;
    } catch (/* reason 是保存失败或取消原因；取消不提示。 */ reason) {
      if (controller.signal.aborted || isOpsAbortError(reason)) return false;
      setError(opsErrorText(reason, '保存免授权开关失败'));
      return false;
    } finally {
      if (!controller.signal.aborted) setSaving(false);
    }
  }, []);

  // mountEffect 在挂载时读取一次开关状态，卸载时中止在途请求。
  useEffect(/* 当前副作用触发首屏免授权读取并返回卸载清理。 */ () => {
    reload();
    return /* 清理函数取消读取与保存请求。 */ () => {
      loadController.current?.abort();
      saveController.current?.abort();
    };
  }, [reload]);

  return { enabled, loading, saving, error, setEnabled, refresh: reload };
};

/** UseOpsChannelsResult 是通道状态 Hook 的返回契约。 */
export interface UseOpsChannelsResult {
  /** channels 是通道选择器状态列表，Web 通道始终可用。 */
  channels: OpsChannelView[];
  /** loading 表示通道状态是否正在读取。 */
  loading: boolean;
  /** error 保存通道读取失败信息；空串表示无错误。 */
  error: string;
  /** refresh 重新读取通道状态。 */
  refresh: () => void;
}

/** useOpsChannels 读取通道选择器状态。 */
export const useOpsChannels = (): UseOpsChannelsResult => {
  // channels 保存通道选择器状态列表。
  const [channels, setChannels] = useState<OpsChannelView[]>([]);
  // loading 表示通道状态是否正在读取。
  const [loading, setLoading] = useState(false);
  // error 保存通道读取失败信息。
  const [error, setError] = useState('');
  // controllerRef 保存可取消的通道读取请求。
  const controllerRef = useRef<AbortController | null>(null);
  // sequenceRef 递增标记最新通道读取代次。
  const sequenceRef = useRef(0);

  /** loadChannels 读取通道状态；切换或重复调用时取消旧请求。 */
  const loadChannels = useCallback(/* 当前回调封装通道读取的取消与代次。 */ () => {
    controllerRef.current?.abort();
    // controller 是本次通道读取的取消控制器。
    const controller = new AbortController();
    controllerRef.current = controller;
    sequenceRef.current += 1;
    // sequence 是本次通道读取的代次。
    const sequence = sequenceRef.current;
    setLoading(true);
    setError('');
    void getOpsChannels({ signal: controller.signal })
      .then(/* list 是归一后的通道状态列表。 */ list => {
        if (sequence !== sequenceRef.current || controller.signal.aborted) return;
        setChannels(list);
      })
      .catch(/* reason 是通道读取失败或取消原因；取消不提示。 */ reason => {
        if (sequence !== sequenceRef.current || isOpsAbortError(reason)) return;
        setError(opsErrorText(reason, '读取通道状态失败'));
      })
      .finally(/* 当前回调在读取结束后收敛加载标记。 */ () => {
        if (sequence === sequenceRef.current) setLoading(false);
      });
  }, []);

  // mountEffect 在挂载时读取通道状态，卸载时中止在途请求。
  useEffect(/* 当前副作用触发首屏通道读取并返回卸载清理。 */ () => {
    loadChannels();
    return /* 清理函数取消通道读取请求。 */ () => controllerRef.current?.abort();
  }, [loadChannels]);

  return { channels, loading, error, refresh: loadChannels };
};

/** OPS_QQ_AGENT_CONVERSATION_KEY 是 QQ 消息进入运营 Agent 对话的用户集成键。 */
const OPS_QQ_AGENT_CONVERSATION_KEY = 'qqbot.agent_conversation';

/** UseOpsAgentSettingsResult 是运营 Agent 设置面板的完整返回契约。 */
export interface UseOpsAgentSettingsResult {
  /** push 是出站推送绑定草稿。 */
  push: OpsAgentPushSettings;
  /** qqConversation 表示 QQ 消息是否进入运营 Agent 对话。 */
  qqConversation: boolean;
  /** channels 是可选的通知渠道列表。 */
  channels: OpsNotifyChannelView[];
  /** qqReady 表示 QQ 机器人凭据是否就绪。 */
  qqReady: boolean;
  /** allowlistConfigured 表示 QQ 白名单是否已配置。 */
  allowlistConfigured: boolean;
  /** loading 表示首次读取是否进行中。 */
  loading: boolean;
  /** saving 表示保存是否进行中。 */
  saving: boolean;
  /** error 是读取或保存失败的用户可见文案。 */
  error: string;
  /** notice 是保存成功的轻提示。 */
  notice: string;
  /** dirty 表示当前草稿与已保存状态不一致。 */
  dirty: boolean;
  /** setPushChannel 勾选或取消一个推送渠道。 */
  setPushChannel: (channelID: number, selected: boolean) => void;
  /** setPushKind 切换某一类推送。 */
  setPushKind: (kind: 'reply' | 'actions' | 'failures', enabled: boolean) => void;
  /** setQQConversation 切换 QQ 远程对话开关。 */
  setQQConversation: (enabled: boolean) => void;
  /** save 提交推送绑定与 QQ 开关。 */
  save: () => Promise<void>;
  /** reload 重新读取设置与渠道列表。 */
  reload: () => void;
}

/** useOpsAgentSettings 读取并保存运营 Agent 的通道绑定：推送渠道、推送类别与 QQ 远程对话。 */
export const useOpsAgentSettings = (): UseOpsAgentSettingsResult => {
  // integrations 管理 QQ 远程对话开关所在的集成配置。
  const integrations = useUserIntegrations();
  // push 是推送绑定草稿。
  const [push, setPush] = useState<OpsAgentPushSettings>({ ...EMPTY_OPS_PUSH_SETTINGS });
  // savedPush 是读取时的推送绑定快照，用于判断脏状态。
  const [savedPush, setSavedPush] = useState<OpsAgentPushSettings>({ ...EMPTY_OPS_PUSH_SETTINGS });
  // channels 是可选通知渠道。
  const [channels, setChannels] = useState<OpsNotifyChannelView[]>([]);
  // loading 表示推送设置与渠道列表是否仍在读取。
  const [loading, setLoading] = useState(true);
  // saving 表示保存请求是否进行中。
  const [saving, setSaving] = useState(false);
  // error 是读取或保存失败文案。
  const [error, setError] = useState('');
  // notice 是保存成功提示。
  const [notice, setNotice] = useState('');
  // loadSequence 递增标记最新读取代次，丢弃过期响应。
  const loadSequence = useRef(0);

  // load 读取推送绑定与渠道列表；失败时给出统一错误文案。
  const load = useCallback(/* 读取回调在挂载与手动重试时执行。 */ () => {
    loadSequence.current += 1;
    // sequence 是本次读取的代次。
    const sequence = loadSequence.current;
    setLoading(true);
    setError('');
    setNotice('');
    void Promise.all([getOpsAgentPushSettings(), listOpsNotifyChannels()])
      .then(/* values 是推送绑定与渠道列表的读取结果。 */ ([settings, list]) => {
        if (sequence !== loadSequence.current) return;
        setPush(settings);
        setSavedPush(settings);
        setChannels(list);
      })
      .catch(/* reason 是读取失败原因。 */ reason => {
        if (sequence !== loadSequence.current) return;
        setError(opsErrorText(reason, '读取 Agent 设置失败'));
      })
      .finally(/* 收敛回调结束加载标记。 */ () => {
        if (sequence === loadSequence.current) setLoading(false);
      });
  }, []);

  useEffect(/* 挂载时读取推送绑定与渠道列表。 */ () => {
    load();
  }, [load]);

  // qqConversation 是 QQ 远程对话开关的当前值。
  const qqConversation = integrations.settings[OPS_QQ_AGENT_CONVERSATION_KEY] === true;
  // savedQQConversation 是服务端已保存的开关值，用于判断脏状态。
  const savedQQConversation = qqConversation;
  // qqReady 表示 QQ 机器人凭据是否就绪。
  const qqReady = integrations.settings['qqbot.app_id'] !== undefined && integrations.settings['qqbot.app_secret_configured'] === true;
  // allowlistConfigured 表示 QQ 白名单是否已配置。
  const allowlistConfigured = String(integrations.settings['qqbot.command_openids'] ?? '').trim() !== '';
  // qqDraft 是本次编辑中的 QQ 开关；null 表示未改动。
  const [qqDraft, setQQDraft] = useState<boolean | null>(null);
  // qqValue 是面板展示的 QQ 开关值。
  const qqValue = qqDraft ?? qqConversation;
  // dirty 表示推送绑定或 QQ 开关与已保存状态不一致。
  const dirty = qqDraft !== null ? qqDraft !== savedQQConversation : JSON.stringify(push) !== JSON.stringify(savedPush);

  /** setPushChannel 勾选或取消一个推送渠道。 */
  const setPushChannel = (channelID: number, selected: boolean): void => {
    setNotice('');
    setPush(/* 更新回调按主键增删渠道并保持升序。 */ current => {
      // ids 是当前渠道集合。
      const ids = new Set(current.pushChannelIDs);
      if (selected) ids.add(channelID);
      else ids.delete(channelID);
      return { ...current, pushChannelIDs: [...ids].sort(/* 排序回调按主键升序。 */ (left, right) => left - right) };
    });
  };

  /** setPushKind 切换某一类推送开关。 */
  const setPushKind = (kind: 'reply' | 'actions' | 'failures', enabled: boolean): void => {
    setNotice('');
    setPush(/* 更新回调按类别写入对应字段。 */ current => {
      if (kind === 'reply') return { ...current, pushReply: enabled };
      if (kind === 'actions') return { ...current, pushActions: enabled };
      return { ...current, pushFailures: enabled };
    });
  };

  /** save 提交推送绑定与 QQ 远程对话开关；两类配置分别落库。 */
  const save = useCallback(/* 保存回调串行提交推送绑定与集成配置。 */ async (): Promise<void> => {
    setSaving(true);
    setError('');
    setNotice('');
    try {
      await saveOpsAgentPushSettings(push);
      // 只有 QQ 开关被改动时才提交集成配置，避免无谓写入。
      if (qqDraft !== null && qqDraft !== qqConversation) {
        await integrations.save({ [OPS_QQ_AGENT_CONVERSATION_KEY]: qqDraft ? '1' : '0' }, 'ops-agent-settings');
      }
      setSavedPush(push);
      setQQDraft(null);
      setNotice('Agent 设置已保存');
    } catch (/* failure 是保存失败或取消原因。 */ failure) {
      setError(opsErrorText(failure, '保存 Agent 设置失败'));
    } finally {
      setSaving(false);
    }
  }, [push, qqDraft, qqConversation, integrations]);

  /** setQQConversation 切换 QQ 远程对话开关草稿。 */
  const setQQConversation = (enabled: boolean): void => {
    setNotice('');
    setQQDraft(enabled);
  };

  return {
    push, qqConversation: qqValue, channels, qqReady, allowlistConfigured,
    loading: loading || integrations.loading, saving: saving || integrations.saving,
    error: error || integrations.loadError || integrations.saveError,
    notice, dirty,
    setPushChannel, setPushKind, setQQConversation, save, reload: load,
  };
};
