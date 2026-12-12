import {
AlertCircle,Bot,Check,CheckCheck,ImagePlus,Loader2,MessageCircleMore,PackageSearch,PanelRightClose,PanelRightOpen,
RefreshCw,Search,Send,Smile,UserRound,Wifi,WifiOff,X,
} from 'lucide-react';
import React from 'react';
import Lightbox from 'yet-another-react-lightbox';
import 'yet-another-react-lightbox/styles.css';
import { AudioMessage } from '../components/AudioMessage';
import BrowserNotificationToggle from '../components/BrowserNotificationToggle';
import { ChatItemPickerDialog } from '../components/ChatItemPickerDialog';
import AIDiagnosisPanel from '../components/AIDiagnosisPanel';
import AISimulatePanel from '../components/AISimulatePanel';
import ChatMetadataFeature from '../components/ChatMetadataFeature';
import { ConversationListItem } from '../components/ConversationListItem';
import { DeleteConversationDialog } from '../components/DeleteConversationDialog';
import { ItemMessageCard } from '../components/ItemMessageCard';
import { useChat,type ChatFocusRequest } from '../hooks';
import type { ChatSession } from '../models';
import { isAIMessage,shouldShowAIBadge,unreadBadgeClassName,unreadBadgeLabel } from '../state';
import { CHIP_TONE_STYLES } from '../../../../shared/ui/tokens';
import { ChatShell } from '../../../../shared/chat/ChatShell';
import { MessageBubble } from '../../../../shared/chat/MessageBubble';

/** AgentPanelTab 表示客服助手抽屉的页签标识，按本会话与全局两个作用域划分。 */
type AgentPanelTab = 'diagnosis' | 'config' | 'simulate' | 'product-profiles' | 'knowledge';

/** ChatProps 描述聊天页可选的跨 feature 注入内容。 */
export interface ChatProps {
  /** customerAgentConfig 是应用壳注入的全局客服配置面板节点，聊天页不感知其实现。 */
  customerAgentConfig?: React.ReactNode;
  /** productProfilePanel 是应用壳注入的货品档案页面节点，作为全局事实源页签渲染。 */
  productProfilePanel?: React.ReactNode;
  /** knowledgePanel 是应用壳注入的知识库页面节点，作为全局事实源页签渲染。 */
  knowledgePanel?: React.ReactNode;
  /** focusTarget 是规则页死信卡片发起的一次性会话聚焦目标。 */
  focusTarget?: ChatFocusRequest;
  /** onFocusHandled 在会话聚焦目标被消费后通知应用壳清除载荷。 */
  onFocusHandled?: () => void;
}

// Chat 展示实时会话、消息分页和消息发送界面。
const Chat: React.FC<ChatProps> = ({ customerAgentConfig, productProfilePanel, knowledgePanel, focusTarget, onFocusHandled }) => {
  // chatState 是 Chat feature Hook 提供的状态、引用和交互动作。
  const {
    accounts, activeAccountID, activeChatID, activeAccount, selectedSession, filteredSessions,
    messages, search, unreadOnly, minAIReplyCount, sessionDays, draft, loading, messagesLoading, olderLoading, hasOlder, contactsLoading,
    hasMoreContacts, emojiOpen, sending, error, sendNotice, liveState, pendingImage, scrollRef, imageInputRef, setActiveAccountID,
    setActiveChatID, setSearch, setUnreadOnly, setMinAIReplyCount, setSessionDays, setDraft, setEmojiOpen, reloadSessions, loadMoreContacts,
    loadOlderMessages, handleMessageScroll, handleSend, handleQuickReply, handleImage, handlePastedImages, confirmSendImage, closeImagePreview, retrySend, retryAvailable,
    deletingChatID, deleteError, deleteConversation, clearDeleteError, acceptOutgoingMessage, unreadForAccount, emojiURL, xianyuEmojis, renderXianyuText, formatClock, messageTime,
  } = useChat(focusTarget, onFocusHandled);


  // imageMessages 保存当前会话中的图片消息，供灯箱按消息顺序浏览。
  const imageMessages = React.useMemo(/* 当前回调筛选当前会话中的图片消息。 */ () => messages.filter(/* 当前回调判断消息是否为图片类型。 */ message => message.message_type === 'image'), [messages]);
  // imageSlides 将聊天图片转换为灯箱组件所需的展示模型。
  const imageSlides = React.useMemo(/* 当前回调构造灯箱图片展示数据。 */ () => imageMessages.map(/* 当前回调转换单条图片消息。 */ message => ({ src: message.content, alt: '聊天图片' })), [imageMessages]);
  // lightboxIndex 保存当前灯箱图片下标；负值表示灯箱关闭。
  const [lightboxIndex, setLightboxIndex] = React.useState(-1);
  // openLightbox 根据消息键打开对应的图片灯箱。
  const openLightbox = React.useCallback(/* 当前回调定位并打开指定聊天图片。 */ (messageKey: string): void => {
    setLightboxIndex(imageMessages.findIndex(/* 当前回调匹配图片消息键。 */ item => item.message_key === messageKey));
  }, [imageMessages]);
  // quickReplyPanelOpen 保存右侧快捷回复抽屉的展开状态；页面卸载后恢复默认收起。
  const [quickReplyPanelOpen, setQuickReplyPanelOpen] = React.useState(false);
  // agentPanelOpen 控制右侧客服抽屉的展开状态；页面卸载后恢复默认收起。
  const [agentPanelOpen, setAgentPanelOpen] = React.useState(false);
  // highlightedMessageKey 是被跳转定位后短暂高亮的消息键；空串表示无高亮。
  const [highlightedMessageKey, setHighlightedMessageKey] = React.useState('');
  // highlightTimer 保存高亮恢复定时器；卸载时清理，避免对已卸载组件写状态。
  const highlightTimer = React.useRef<number | null>(null);
  // agentPanelTab 是抽屉当前页签，覆盖会话级诊断与四项全局配置。
  const [agentPanelTab, setAgentPanelTab] = React.useState<AgentPanelTab>('diagnosis');
  // itemPickerOpen 控制当前会话的居中商品选择弹窗。
  const [itemPickerOpen, setItemPickerOpen] = React.useState(false);
	// deleteTarget 保存等待用户确认清空的会话，空值表示确认框关闭。
	const [deleteTarget, setDeleteTarget] = React.useState<ChatSession | null>(null);

  React.useEffect(/* 当前副作用在账号或会话变化时关闭旧上下文中的商品弹窗。 */ () => {
    setItemPickerOpen(false);
  }, [activeAccountID, activeChatID]);

  React.useEffect(/* 当前副作用在切换会话时收起客服抽屉，避免展示上一个会话的诊断。 */ () => {
    setAgentPanelOpen(false);
  }, [activeChatID]);

	React.useEffect(/* 当前副作用在账号切换时关闭旧账号的删除确认框。 */ () => {
		setDeleteTarget(null);
	}, [activeAccountID]);

	/** 打开指定会话的删除确认框，不改变当前选中会话。 */
	const openDeleteDialog = React.useCallback(/* 当前回调记录用户通过独立垃圾桶按钮选中的会话。 */ (session: ChatSession): void => {
		clearDeleteError();
		setDeleteTarget(session);
	}, [clearDeleteError]);

	/** 确认清空当前弹窗会话，失败时保留上下文供用户重试。 */
	const confirmDeleteConversation = React.useCallback(/* 当前回调只在后端完成事务后关闭确认框。 */ async (): Promise<void> => {
		if (!deleteTarget) return;
		// deleted 表示后端已经完成会话隐藏和消息物理清空。
		const deleted = await deleteConversation(deleteTarget.account_id, deleteTarget.chat_id);
		if (deleted) setDeleteTarget(null);
	}, [deleteConversation, deleteTarget]);

  // loadedAIMessages 是已加载消息里的 AI 回复，按时间正序，供头部逐条跳转。
  const loadedAIMessages = React.useMemo(/* 当前回调筛出可跳转的 AI 回复。 */ () => messages.filter(/* message 是当前待判定的消息。 */ message => isAIMessage(message)), [messages]);

  /** jumpToAIMessage 滚动定位到指定消息并短暂高亮，便于人工核对该条 AI 话术。 */
  const jumpToAIMessage = React.useCallback(/* 当前回调按消息键定位并高亮一条 AI 回复。 */ (messageKey: string): void => {
    if (!messageKey) return;
    // target 是对应消息的气泡容器；未渲染时保持当前滚动位置。
    const target = scrollRef.current?.querySelector(`[data-testid="chat-message-${messageKey}"]`);
    if (!target) return;
    target.scrollIntoView({ block: 'center', behavior: 'smooth' });
    setHighlightedMessageKey(messageKey);
    // 连续跳转时先清掉上一个定时器，避免旧定时器提前取消新高亮。
    if (highlightTimer.current !== null) window.clearTimeout(highlightTimer.current);
    highlightTimer.current = window.setTimeout(/* 短暂高亮后恢复常态，避免整页残留标记。 */ () => {
      highlightTimer.current = null;
      setHighlightedMessageKey('');
    }, 2000);
  }, [scrollRef]);

  React.useEffect(/* 组件卸载时清理未触发的高亮定时器。 */ () => {
    return /* cleanup 在卸载时清理定时器，避免对已卸载组件写状态。 */ () => {
      if (highlightTimer.current !== null) window.clearTimeout(highlightTimer.current);
    };
  }, []);

  return (
    <>
      <ChatShell
        title="在线聊天"
        subtitle="复用账号实时连接，消息按账号完全隔离"
        actions={
          <>
            <BrowserNotificationToggle />
            <div className={`flex items-center gap-2 rounded-full px-3 py-1.5 text-xs font-bold ${liveState === 'online' ? 'bg-success-50 text-success-700' : liveState === 'connecting' ? 'bg-warning-50 text-warning-700' : 'bg-danger-50 text-danger-700'}`}>
              {liveState === 'online' ? <Wifi className="h-3.5 w-3.5" /> : <WifiOff className="h-3.5 w-3.5" />}
              {liveState === 'online' ? '实时同步中' : liveState === 'connecting' ? '正在连接' : '连接已断开'}
            </div>
          </>
        }
        tabs={accounts.map(/* 当前回调处理集合中的单个元素。 */ account => {
          // active 当前状态。
          const active = account.id === activeAccountID;
          // unread unread，负责当前功能中的对应处理。
          const unread = unreadForAccount(account.id);
          // unreadLabel 保存账号未读徽标的展示文本。
          const unreadLabel = unreadBadgeLabel(unread);
          // online 响应当前用户操作（line）。
          const online = account.runtime_state === 'online';
          return (
            <button key={account.id} type="button" role="tab" aria-selected={active} onClick={/* 当前回调处理用户交互或异步状态变化。 */ () => setActiveAccountID(account.id)}
              className={`relative flex h-11 shrink-0 items-center gap-2 border-b-2 px-3 text-sm font-extrabold transition-colors ${active ? 'border-brand-500 text-brand-700' : 'border-transparent text-slate-500 hover:text-slate-900'}`}>
              <span className={`h-2 w-2 rounded-full ${online ? 'bg-success-500' : 'bg-slate-300'}`} />
              <span className="max-w-36 truncate">{account.nickname || account.remark || account.id}</span>
              {unread > 0 && <span aria-label={`未读消息 ${unreadLabel} 条`} className={unreadBadgeClassName(unread)}>{unreadLabel}</span>}
            </button>
          );
        })}
        sidebar={accounts.length === 0 ? null : (
          <>
            <div className="space-y-3 border-b border-slate-200 p-3">
              <div className="relative">
                <Search className="absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-slate-400" />
                <input value={search} onChange={/* 当前回调处理用户交互或异步状态变化。 */ event => setSearch(event.target.value)} placeholder="搜索用户、商品或消息"
                  className="h-10 w-full rounded-xl border border-slate-200 bg-white pl-9 pr-3 text-sm outline-none transition focus:border-brand-400 focus:ring-2 focus:ring-brand-100" />
              </div>
              <div className="flex flex-wrap items-center gap-1.5">
                <button type="button" onClick={/* 当前回调处理用户交互或异步状态变化。 */ () => setUnreadOnly(/* 当前回调处理用户交互或异步状态变化。 */ value => !value)}
                  className={`rounded-lg px-2.5 py-1.5 text-xs font-bold ${unreadOnly ? 'bg-brand-100 text-brand-700' : 'text-slate-500 hover:bg-slate-100'}`}>
                  {unreadOnly ? '只看未读' : '全部会话'}
                </button>
                {/* AI 条数下限：只看机器人回复过一定次数的会话，便于集中排查 AI 话术。 */}
                <label className="flex items-center gap-1 rounded-lg px-1.5 py-1 text-xs text-slate-500" title="只看 AI 回复条数不少于该值的会话">
                  AI ≥
                  <input
                    type="number"
                    min={0}
                    value={minAIReplyCount || ''}
                    onChange={/* 输入变化更新 AI 回复条数下限，空值视为不限。 */ event => setMinAIReplyCount(Math.max(0, Number(event.target.value) || 0))}
                    aria-label="AI 回复条数下限"
                    placeholder="不限"
                    className="h-7 w-14 rounded-lg border border-slate-200 bg-white px-2 text-center text-xs outline-none focus:border-brand-400"
                  />
                </label>
                {/* 时间窗口：按最近消息日期收窄列表，与 AI 条数、未读、关键词叠加生效。 */}
                <select
                  value={sessionDays}
                  onChange={/* 选择变化更新最近消息天数窗口，0 表示不限。 */ event => setSessionDays(Number(event.target.value))}
                  aria-label="最近消息时间范围"
                  className="h-7 rounded-lg border border-slate-200 bg-white px-1.5 text-xs text-slate-600 outline-none focus:border-brand-400"
                >
                  <option value={0}>全部时间</option>
                  <option value={1}>今天</option>
                  <option value={7}>近 7 天</option>
                  <option value={30}>近 30 天</option>
                </select>
                <button type="button" title="刷新会话" onClick={/* 当前回调处理用户交互或异步状态变化。 */ () => void reloadSessions(activeAccountID)} className="ml-auto rounded-lg p-2 text-slate-400 hover:bg-slate-100 hover:text-slate-700">
                  <RefreshCw className="h-4 w-4" />
                </button>
              </div>
            </div>
            <div className="min-h-0 flex-1 overflow-y-auto">
              {filteredSessions.map(/* 当前回调处理集合中的单个元素。 */ session => (
                <ConversationListItem key={session.chat_id} session={session} active={session.chat_id === activeChatID} formatClock={formatClock} onSelect={/* 当前回调切换当前聊天。 */ () => setActiveChatID(session.chat_id)} onDelete={/* 当前回调打开会话删除确认框且不触发选择按钮。 */ () => openDeleteDialog(session)} deleteDisabled={sending && session.chat_id === activeChatID} />
              ))}
              {filteredSessions.length === 0 && <div className="px-6 py-16 text-center text-sm text-slate-400">当前账号暂无匹配会话</div>}
              {hasMoreContacts && !search && !unreadOnly && minAIReplyCount === 0 && sessionDays === 0 && <div className="flex justify-center p-4">
                <button type="button" onClick={/* 当前回调处理用户交互或异步状态变化。 */ () => void loadMoreContacts()} disabled={contactsLoading}
                  className="flex items-center gap-2 rounded-full border border-slate-200 bg-white px-4 py-2 text-xs font-bold text-slate-500 shadow-sm hover:border-brand-200 hover:text-brand-600 disabled:opacity-50">
                  {contactsLoading && <Loader2 className="h-3.5 w-3.5 animate-spin" />}{contactsLoading ? '正在加载' : '加载更多历史联系人'}
                </button>
              </div>}
            </div>
          </>
        )}
        sidebarWidthClassName="grid-cols-[320px_minmax(0,1fr)]"
        loading={loading}
      >
        {accounts.length === 0 ? (
          <div className="flex flex-1 flex-col items-center justify-center text-center">
            <MessageCircleMore className="h-12 w-12 text-slate-300" />
            <h3 className="mt-4 font-black text-slate-800">暂无启用账号</h3>
            <p className="mt-1 text-sm text-slate-500">先在账号管理中启用账号，聊天会话会自动出现。</p>
            {/* 无账号时仍需能进入客服助手维护全局配置与事实源。 */}
            <button type="button" onClick={/* 当前回调打开客服助手并落到全局页签。 */ () => { setAgentPanelTab('config'); setAgentPanelOpen(true); }} className="mt-5 flex items-center gap-2 rounded-xl border border-slate-200 bg-white px-4 py-2 text-xs font-bold text-slate-600 shadow-sm transition hover:border-brand-200 hover:text-brand-600">
              <Bot className="h-4 w-4" />AI 客服助手
            </button>
          </div>
        ) : selectedSession ? (
          <>
            <div className="flex h-20 shrink-0 items-start gap-3 border-b border-slate-200 bg-white px-5 pt-4">
              <div className="min-w-0">
                <div className="truncate text-sm font-black text-slate-950">{selectedSession.peer_name || selectedSession.peer_user_id}</div>
                <div className="mt-0.5 flex flex-col text-xs text-slate-500"><span>用户 ID：</span><span className="truncate">{selectedSession.peer_user_id}</span></div>
              </div>
              {/* 头部 AI 标记与逐条跳转：总数来自会话摘要，可选项只覆盖已加载消息。 */}
              {(selectedSession.ai_reply_count ?? 0) > 0 && (
                <div className="flex shrink-0 items-center gap-1.5">
                  <span className="rounded-md bg-accent-100 px-1.5 py-0.5 text-[10px] font-bold text-accent-800" title="本会话 AI 自动回复总条数">AI 回复 {selectedSession.ai_reply_count}</span>
                  <select
                    value=""
                    onChange={/* 选择一条 AI 回复即滚动定位到该消息。 */ event => jumpToAIMessage(event.target.value)}
                    aria-label="跳转到 AI 回复"
                    className="h-7 max-w-[11rem] rounded-lg border border-slate-200 bg-white px-1.5 text-[11px] text-slate-600 outline-none focus:border-brand-400"
                  >
                    <option value="">跳到第几条（已加载 {loadedAIMessages.length}）</option>
                    {loadedAIMessages.map(/* message 是当前可跳转的 AI 回复。 */ (message, index) => (
                      <option key={message.message_key} value={message.message_key}>{`第 ${index + 1} 条 · ${messageTime(message.sent_at)}`}</option>
                    ))}
                  </select>
                </div>
              )}
              <span className={`ml-auto rounded-full px-2.5 py-1 text-[10px] font-bold ${activeAccount?.runtime_state === 'online' ? 'bg-success-50 text-success-700' : 'bg-slate-100 text-slate-500'}`}>
                {activeAccount?.runtime_state === 'online' ? '账号在线' : '账号离线'}
              </span>
            </div>
            <div ref={scrollRef} onScroll={handleMessageScroll} className="min-h-0 flex-1 space-y-5 overflow-y-auto px-6 py-5">
              {messagesLoading ? <div className="flex justify-center py-12"><Loader2 className="h-6 w-6 animate-spin text-brand-500" /></div> : <>
                {hasOlder && <div className="flex justify-center pb-1">
                  <button type="button" onClick={/* 当前回调处理用户交互或异步状态变化。 */ () => void loadOlderMessages()} disabled={olderLoading}
                    className="flex items-center gap-2 rounded-full border border-slate-200 bg-white px-4 py-1.5 text-xs font-bold text-slate-500 shadow-sm transition hover:border-brand-200 hover:text-brand-600 disabled:opacity-50">
                    {olderLoading && <Loader2 className="h-3.5 w-3.5 animate-spin" />}{olderLoading ? '正在加载' : '加载更早消息'}
                  </button>
                </div>}
                {messages.map(/* 当前回调处理集合中的单个元素。 */ (message, index) => {
                // outgoing 是否为发送方消息。
                const outgoing = message.direction === 'outgoing';
                // isAI 表示该条出站消息由 AI 自动回复产生。
                const isAI = isAIMessage(message);
                // showAIBadge 只在连续 AI 回合的首条渲染徽标，避免长对话重复标记。
                const showAIBadge = shouldShowAIBadge(messages, index);
                // system 系统。
                const system = message.message_type === 'system';
                if (system) {
                  return (
                    <MessageBubble key={message.message_key} role="system" timestamp={messageTime(message.sent_at)} testId={`chat-message-${message.message_key}`}>
                      {renderXianyuText(message.content)}
                    </MessageBubble>
                  );
                }
                // author 是气泡上方展示的发送者名称。
                const author = outgoing ? (activeAccount?.nickname || activeAccount?.remark || '我') : (selectedSession.peer_name || message.sender_name || selectedSession.peer_user_id);
                // avatar 是消息方向的头像节点。
                const avatar = outgoing
                  ? <div className={`h-9 w-9 shrink-0 overflow-hidden rounded-full ring-2 ring-white ${isAI ? 'bg-accent-100' : 'bg-brand-100'}`}>
                    {isAI ? <Bot className="m-2 h-5 w-5 text-accent-700" /> : activeAccount?.avatar_url ? <img src={activeAccount.avatar_url} alt="我" className="h-full w-full object-cover" /> : <UserRound className="m-2 h-5 w-5 text-brand-600" />}
                  </div>
                  : <div className="h-9 w-9 shrink-0 overflow-hidden rounded-full bg-slate-200 ring-2 ring-white">
                    {selectedSession.peer_avatar_url ? <img src={selectedSession.peer_avatar_url} alt={selectedSession.peer_name || '用户'} className="h-full w-full object-cover" /> : <UserRound className="m-2 h-5 w-5 text-slate-500" />}
                  </div>;
                // status 是发送方消息的送达状态图标。
                const status = outgoing ? (message.status === 'failed' ? <AlertCircle className="h-3 w-3 text-danger-500" aria-label="发送失败" /> : message.read_status === 2 ? <CheckCheck className="h-3 w-3 text-brand-500" aria-label="对方已读" /> : message.status === 'sent' ? <Check className="h-3 w-3 text-brand-500" aria-label="已发送未读" /> : <Check className="h-3 w-3" aria-label="发送中" />) : undefined;
                // bareMessage 表示媒体与商品消息自带视觉样式，不再套文本气泡背景。
                const bareMessage = message.message_type === 'item' || message.message_type === 'image' || message.message_type === 'video' || message.message_type === 'audio';
                return (
                  <MessageBubble key={message.message_key} className={highlightedMessageKey === message.message_key ? 'rounded-2xl ring-2 ring-accent-400' : undefined} role={outgoing ? 'outgoing' : 'incoming'} author={author} authorBadge={showAIBadge ? <span className={`px-1.5 py-0.5 text-[9px] font-bold ${CHIP_TONE_STYLES.ai}`}>AI</span> : undefined} avatar={avatar} timestamp={messageTime(message.sent_at)} status={status} bare={bareMessage} tone={isAI ? 'ai' : 'default'} testId={`chat-message-${message.message_key}`}>
                    {message.message_type === 'item' ? (
                      <ItemMessageCard content={message.content} outgoing={outgoing} />
                    ) : message.message_type === 'image' ? (
                      <button type="button" title="点击预览大图" onClick={openLightbox.bind(null, message.message_key)} className={`block cursor-zoom-in overflow-hidden rounded-2xl border bg-white p-1 text-left shadow-sm ${outgoing ? 'rounded-br-md border-brand-200' : 'rounded-bl-md border-slate-200'}`}>
                        <img src={message.content} alt="聊天图片" className="max-h-80 max-w-full rounded-xl object-contain" />
                      </button>
                    ) : message.message_type === 'video' ? (
                      <video src={message.content} controls preload="metadata" className="max-h-80 max-w-full rounded-2xl bg-black" />
                    ) : message.message_type === 'audio' ? (
                      <AudioMessage messageKey={message.message_key} src={message.content} outgoing={outgoing} initialDuration={message.media_duration} />
                    ) : (
                      renderXianyuText(message.content)
                    )}
                  </MessageBubble>
                );
                })}
              </>}
            </div>
            {error && <div className="flex items-center justify-between gap-3 border-t border-danger-100 bg-danger-50 px-5 py-2 text-xs font-medium text-danger-700"><span>{error}</span>{retryAvailable && <button type="button" className="font-bold underline" onClick={/* 当前回调处理用户交互或异步状态变化。 */ () => void retrySend()}>重试发送</button>}</div>}
            {sendNotice && <div className="border-t border-warning-100 bg-warning-50 px-5 py-2 text-xs font-medium text-warning-800">{sendNotice}</div>}
            <div className="relative z-10 shrink-0 border-t border-slate-200 bg-white p-4 shadow-chat-input">
              <div className="mb-2 flex items-center gap-1">
                <div className="relative">
                  <button type="button" onClick={/* 当前回调处理用户交互或异步状态变化。 */ () => setEmojiOpen(/* 当前回调处理用户交互或异步状态变化。 */ value => !value)} disabled={sending || activeAccount?.runtime_state !== 'online'} className="rounded-lg p-2 text-slate-500 hover:bg-brand-50 hover:text-brand-600 disabled:opacity-40" title="闲鱼表情"><Smile className="h-5 w-5" /></button>
                  {emojiOpen && <div className="absolute bottom-11 left-0 z-30 w-[360px] rounded-2xl border border-slate-200 bg-white p-3 shadow-2xl">
                    <div className="mb-2 text-xs font-bold text-slate-500">全部表情</div>
                    <div className="grid max-h-72 grid-cols-8 gap-1 overflow-y-auto">
                      {xianyuEmojis.map(/* 当前回调处理集合中的单个元素。 */ ([name, file]) => <button key={name} type="button" title={`[${name}]`} onClick={/* 当前回调处理用户交互或异步状态变化。 */ () => { setDraft(/* 当前回调处理用户交互或异步状态变化。 */ value => value + `[${name}]`); setEmojiOpen(false); }} className="flex h-10 w-10 items-center justify-center rounded-lg hover:bg-slate-100"><img src={emojiURL(file)} alt={`[${name}]`} className="h-8 w-8 object-contain" /></button>)}
                    </div>
                  </div>}
                </div>
                <input ref={imageInputRef} type="file" accept="image/*" className="hidden" onChange={/* 当前回调处理用户交互或异步状态变化。 */ event => void handleImage(event.target.files?.[0])} />
                <button type="button" onClick={/* 当前回调处理用户交互或异步状态变化。 */ () => imageInputRef.current?.click()} disabled={sending || activeAccount?.runtime_state !== 'online'} className="rounded-lg p-2 text-slate-500 transition hover:bg-brand-50 hover:text-brand-600 disabled:opacity-40" title="发送图片（最大 10MB）"><ImagePlus className="h-5 w-5" /></button>
                <button type="button" onClick={/* 当前回调打开居中商品选择弹窗并收起表情面板。 */ () => { setEmojiOpen(false); setItemPickerOpen(true); }} disabled={sending || !selectedSession || activeAccount?.runtime_state !== 'online'} className="rounded-lg p-2 text-slate-500 transition hover:bg-brand-50 hover:text-brand-600 focus:bg-brand-50 focus:text-brand-600 focus:outline-none focus:ring-2 focus:ring-brand-100 active:bg-brand-100 disabled:cursor-not-allowed disabled:opacity-40" title="发送宝贝" aria-label="发送宝贝"><PackageSearch className="h-5 w-5" /></button>
                {/* 客服抽屉的诊断与配置都是当前会话的事实，入口放在输入框工具栏而不是页头：没有选中会话时它本就不该存在。 */}
                <button type="button" onClick={/* 当前回调切换右侧客服抽屉。 */ () => setAgentPanelOpen(!agentPanelOpen)} aria-label="AI 客服助手" title="AI 客服助手：诊断当前会话，或维护全局配置与知识" aria-expanded={agentPanelOpen}
                  className={`rounded-lg p-2 transition ${agentPanelOpen ? 'bg-accent-100 text-accent-800' : 'text-slate-500 hover:bg-brand-50 hover:text-brand-600'}`}><Bot className="h-5 w-5" /></button>
                <button type="button" onClick={/* 当前回调依当前渲染状态切换右侧账号快捷回复抽屉，避免页面级外部点击监听与按钮切换相互抵消。 */ () => setQuickReplyPanelOpen(!quickReplyPanelOpen)} className="ml-auto rounded-lg p-2 text-slate-500 transition hover:bg-brand-50 hover:text-brand-600" title={quickReplyPanelOpen ? '收起快捷回复' : '展开快捷回复'} aria-label={quickReplyPanelOpen ? '收起快捷回复' : '展开快捷回复'}>
                  {quickReplyPanelOpen ? <PanelRightClose className="h-5 w-5" /> : <PanelRightOpen className="h-5 w-5" />}
                </button>
              </div>
              <div className="flex items-end gap-3 rounded-2xl border border-slate-200 bg-slate-50 p-2 transition focus-within:border-brand-400 focus-within:ring-2 focus-within:ring-brand-100">
                <textarea value={draft} onChange={/* 当前回调处理用户交互或异步状态变化。 */ event => setDraft(event.target.value)} rows={2} maxLength={2000}
                  onKeyDown={/* 当前回调处理用户交互或异步状态变化。 */ event => { if (event.key === 'Enter' && !event.shiftKey) { event.preventDefault(); void handleSend(); } }}
                  onPaste={/* 当前回调识别剪贴板中的图片并进入预览流程。 */ event => {
                    // files 保存剪贴板提供的文件候选列表。
                    const files = Array.from(event.clipboardData?.files || []);
                    // image 保存候选列表中的首张图片。
                    const image = files.find(/* 当前回调判断剪贴板文件是否为图片。 */ file => file.type.startsWith('image/'));
                    if (image) {
                      event.preventDefault();
                      void handlePastedImages(files);
                    }
                  }}
                  disabled={activeAccount?.runtime_state !== 'online'} placeholder={activeAccount?.runtime_state === 'online' ? '输入消息，Enter 发送，Shift + Enter 换行，Ctrl + V 粘贴图片' : '账号离线，暂时无法发送'}
                  className="max-h-32 min-h-12 flex-1 resize-none bg-transparent px-2 py-2 text-sm leading-6 outline-none disabled:cursor-not-allowed" />
                <button type="button" onClick={/* 当前回调处理用户交互或异步状态变化。 */ () => void handleSend()} disabled={!draft.trim() || sending || activeAccount?.runtime_state !== 'online'} className="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl bg-brand-500 text-white shadow-md shadow-brand-100 transition hover:bg-brand-600 disabled:cursor-not-allowed disabled:bg-slate-300 disabled:shadow-none" aria-label="发送消息">
                  {sending ? <Loader2 className="h-4 w-4 animate-spin" /> : <Send className="h-4 w-4" />}
                </button>
              </div>
            </div>
          </>
        ) : (
          <div className="flex flex-1 flex-col items-center justify-center text-center">
            <MessageCircleMore className="h-12 w-12 text-slate-300" />
            <h3 className="mt-4 font-black text-slate-700">选择一个用户开始聊天</h3>
            <p className="mt-1 text-sm text-slate-400">该账号的新消息会实时出现在左侧列表。</p>
            {/* 无会话时仍需能进入客服助手维护全局配置与事实源。 */}
            <button type="button" onClick={/* 当前回调打开客服助手并落到全局页签。 */ () => { setAgentPanelTab('config'); setAgentPanelOpen(true); }} className="mt-5 flex items-center gap-2 rounded-xl border border-slate-200 bg-white px-4 py-2 text-xs font-bold text-slate-600 shadow-sm transition hover:border-brand-200 hover:text-brand-600">
              <Bot className="h-4 w-4" />AI 客服助手
            </button>
          </div>
        )}
        {accounts.length > 0 && <ChatMetadataFeature activeAccountID={activeAccountID} selectedSession={selectedSession} quickReplyPanelOpen={quickReplyPanelOpen} closeQuickReplyPanel={/* 当前回调收起右侧快捷回复抽屉。 */ () => setQuickReplyPanelOpen(false)} sendQuickReply={handleQuickReply} sending={sending} accountOnline={activeAccount?.runtime_state === 'online'} />}
      </ChatShell>

      {pendingImage && <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/60 p-4" onClick={/* 当前回调点击遮罩取消图片预览。 */ closeImagePreview}>
        <div className="flex max-h-full w-full max-w-2xl flex-col overflow-hidden rounded-2xl bg-white shadow-2xl" onClick={/* 当前回调阻止预览内容点击冒泡到遮罩。 */ event => event.stopPropagation()}>
          <div className="flex shrink-0 items-center justify-between border-b border-slate-200 px-5 py-3">
            <div className="text-sm font-black text-slate-900">发送图片预览</div>
            <button type="button" title="取消" onClick={/* 当前回调关闭图片预览。 */ closeImagePreview} className="rounded-lg p-1.5 text-slate-400 transition hover:bg-slate-100 hover:text-slate-700"><X className="h-5 w-5" /></button>
          </div>
          <div className="flex min-h-0 flex-1 items-center justify-center overflow-hidden bg-slate-100 p-4"><img src={pendingImage.url} alt="待发送图片预览" className="max-h-[55vh] max-w-full rounded-xl object-contain" /></div>
          <div className="flex shrink-0 items-center justify-between gap-3 border-t border-slate-200 px-5 py-3">
            <div className="min-w-0 truncate text-xs text-slate-500">{pendingImage.file.name || '粘贴的图片'} · {(pendingImage.file.size / 1024).toFixed(0)} KB</div>
            <div className="flex shrink-0 items-center gap-2">
              <button type="button" onClick={/* 当前回调取消图片发送。 */ closeImagePreview} className="rounded-xl px-4 py-2 text-sm font-bold text-slate-600 transition hover:bg-slate-100">取消</button>
              <button type="button" onClick={/* 当前回调确认发送预览图片。 */ () => void confirmSendImage()} disabled={sending || activeAccount?.runtime_state !== 'online'} className="flex items-center gap-2 rounded-xl bg-brand-500 px-4 py-2 text-sm font-bold text-white shadow-md shadow-brand-100 transition hover:bg-brand-600 disabled:cursor-not-allowed disabled:opacity-50">{sending ? <Loader2 className="h-4 w-4 animate-spin" /> : <Send className="h-4 w-4" />}发送</button>
            </div>
          </div>
        </div>
      </div>}

      {itemPickerOpen && <ChatItemPickerDialog open accountID={activeAccountID} chatID={activeChatID} onSent={acceptOutgoingMessage} onClose={/* 当前回调关闭当前会话的商品选择弹窗。 */ () => setItemPickerOpen(false)} />}

		{deleteTarget && <DeleteConversationDialog buyerName={deleteTarget.peer_name || `用户 ${deleteTarget.peer_user_id}`} deleting={deletingChatID === deleteTarget.chat_id} error={deleteError} onCancel={/* 当前回调在未提交时关闭会话删除确认框。 */ () => setDeleteTarget(null)} onConfirm={/* 当前回调提交当前确认框中的会话删除。 */ () => void confirmDeleteConversation()} />}

      {agentPanelOpen && (
        <aside className="fixed inset-y-0 right-0 z-40 w-full overflow-y-auto border-l border-slate-200 bg-white shadow-2xl sm:max-w-md" aria-label="AI 客服助手面板">
          <div className="sticky top-0 flex items-center justify-between border-b border-slate-200 bg-white px-4 py-3">
            <div className="min-w-0">
              <div className="truncate text-sm font-black text-slate-900">AI 客服助手</div>
              <div className="truncate text-xs text-slate-500">{agentPanelTab === 'diagnosis' ? (selectedSession ? `当前会话 · ${selectedSession.peer_name || selectedSession.peer_user_id}` : '当前会话 · 请先选择一个会话') : '全局设置 · 对所有账号生效'}</div>
            </div>
            <button type="button" onClick={/* 当前回调关闭客服抽屉。 */ () => setAgentPanelOpen(false)} className="rounded-lg p-1.5 text-slate-400 transition hover:bg-slate-100 hover:text-slate-700" aria-label="关闭客服助手"><X className="h-5 w-5" /></button>
          </div>
          <div className="border-b border-slate-200 px-3 py-2" role="tablist" aria-label="客服助手页签">
            <div className="mb-1 text-[10px] font-bold uppercase tracking-wider text-slate-400">本会话 · 仅影响当前买家</div>
            <div className="flex gap-1" role="presentation">
              <button type="button" role="tab" aria-selected={agentPanelTab === 'diagnosis'} onClick={/* 切换到诊断页签。 */ () => setAgentPanelTab('diagnosis')} disabled={!selectedSession}
                className={`rounded-lg px-3 py-1.5 text-xs font-bold transition disabled:opacity-40 ${agentPanelTab === 'diagnosis' ? 'bg-slate-900 text-white' : 'text-slate-500 hover:bg-slate-100'}`}>诊断</button>
            </div>
            <div className="my-2 border-t border-slate-100" />
            <div className="mb-1 text-[10px] font-bold uppercase tracking-wider text-slate-400">全局 · 对所有账号生效</div>
            <div className="flex flex-wrap gap-1" role="presentation">
              <button type="button" role="tab" aria-selected={agentPanelTab === 'config'} onClick={/* 切换到配置页签。 */ () => setAgentPanelTab('config')} disabled={!customerAgentConfig}
                className={`rounded-lg px-3 py-1.5 text-xs font-bold transition disabled:opacity-40 ${agentPanelTab === 'config' ? 'bg-slate-900 text-white' : 'text-slate-500 hover:bg-slate-100'}`}>配置</button>
              <button type="button" role="tab" aria-selected={agentPanelTab === 'simulate'} onClick={/* 切换到试跑页签。 */ () => setAgentPanelTab('simulate')} disabled={!selectedSession}
                className={`rounded-lg px-3 py-1.5 text-xs font-bold transition disabled:opacity-40 ${agentPanelTab === 'simulate' ? 'bg-slate-900 text-white' : 'text-slate-500 hover:bg-slate-100'}`}>试跑</button>
              <button type="button" role="tab" aria-selected={agentPanelTab === 'product-profiles'} onClick={/* 切换到货品档案页签。 */ () => setAgentPanelTab('product-profiles')} disabled={!productProfilePanel}
                className={`rounded-lg px-3 py-1.5 text-xs font-bold transition disabled:opacity-40 ${agentPanelTab === 'product-profiles' ? 'bg-slate-900 text-white' : 'text-slate-500 hover:bg-slate-100'}`}>货品档案</button>
              <button type="button" role="tab" aria-selected={agentPanelTab === 'knowledge'} onClick={/* 切换到知识库页签。 */ () => setAgentPanelTab('knowledge')} disabled={!knowledgePanel}
                className={`rounded-lg px-3 py-1.5 text-xs font-bold transition disabled:opacity-40 ${agentPanelTab === 'knowledge' ? 'bg-slate-900 text-white' : 'text-slate-500 hover:bg-slate-100'}`}>知识库</button>
            </div>
          </div>
          {agentPanelTab === 'diagnosis' && selectedSession ? (
            <AIDiagnosisPanel accountID={activeAccountID} chatID={activeChatID} aiPausedUntil={selectedSession.ai_paused_until} onPauseChanged={/* 暂停状态写入后刷新会话摘要，让列表徽标同步。 */ () => void reloadSessions(activeAccountID)} />
          ) : agentPanelTab === 'simulate' && selectedSession ? (
            <AISimulatePanel accountID={activeAccountID} chatID={activeChatID} itemID={selectedSession.item_id ?? ''} />
          ) : agentPanelTab === 'diagnosis' || agentPanelTab === 'simulate' ? (
            <div className="p-6 text-center text-xs leading-5 text-slate-400">诊断与试跑依赖当前会话，请先在左侧选择一个会话。</div>
          ) : agentPanelTab === 'config' && customerAgentConfig ? (
            <div className="p-4">{customerAgentConfig}</div>
          ) : agentPanelTab === 'product-profiles' && productProfilePanel ? (
            <div className="p-4">{productProfilePanel}</div>
          ) : agentPanelTab === 'knowledge' && knowledgePanel ? (
            <div className="p-4">{knowledgePanel}</div>
          ) : (
            <div className="p-6 text-center text-xs leading-5 text-slate-400">该页签暂不可用。</div>
          )}
        </aside>
      )}

      <Lightbox open={lightboxIndex >= 0} index={Math.max(lightboxIndex, 0)} close={/* 当前回调关闭图片灯箱。 */ () => setLightboxIndex(-1)} slides={imageSlides} />
    </>
  );
};

export default Chat;
