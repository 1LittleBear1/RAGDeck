'use client';

import {
  DeleteOutlined,
  EditOutlined,
  FolderOpenOutlined,
  MenuFoldOutlined,
  MenuUnfoldOutlined,
  MessageOutlined,
  PaperClipOutlined,
  PlusOutlined,
  ReloadOutlined,
  SendOutlined,
  StopOutlined,
} from '@ant-design/icons';
import {
  Alert,
  Button,
  Drawer,
  Input,
  Modal,
  Select,
  Space,
  Tag,
  Tooltip,
  Typography,
  message as antdMessage,
} from 'antd';
import { useEffect, useMemo, useRef, useState, type DragEvent } from 'react';

import { useKnowledgeBaseContext } from '@/components/admin/knowledge-base-provider';
import { uploadDocument } from '@/services/knowledge-bases/mutations';
import { useChatSessionStore } from '@/services/knowledge/chat-session-store';
import {
  useAnswerStream,
  type UseAnswerStreamResult,
} from '@/services/knowledge/use-answer-stream';
import type { AnswerRequest, ChatSession, StrategyProfile } from '@/types/chat';

import { ChatMessage } from './chat-message';
import { CitationDrawer } from './citation-drawer';
import { numberChatCitations, type ChatCitation } from './citation.helpers';
import { RefusalCard } from './refusal-card';

const { Paragraph, Text, Title } = Typography;
const { TextArea } = Input;

export type ChatPageAnswerStream = UseAnswerStreamResult;

export interface ChatPageProps {
  answerStream?: ChatPageAnswerStream;
  initialKnowledgeBaseId?: number;
}

const STRATEGY_MODE_OPTIONS: Array<{ label: string; value: StrategyProfile; tip: string }> = [
  { label: '标准问答', value: 'standard', tip: '平衡速度与准确度，适合日常提问' },
  { label: '严谨条款', value: 'strict', tip: '严格核对依据，找不到直接拒答' },
  { label: '深度研读', value: 'deep', tip: '适合跨文档对比与复杂综合分析' },
];

const STARTER_QUESTIONS = [
  '帮我总结这份资料里最核心的 3 个要点，并标出出处',
  '对比资料中不同版本或条款之间的主要差异',
  '遇到常见报错或异常时，资料里推荐按什么步骤排查？',
];

/**
 * 沉浸式对话问答工作台：
 * - 左侧可收起会话历史与资料库快捷栏（浏览器本地持久化，刷新不丢失）
 * - 中央对话区支持拖拽文件直接上传入库、三档回答模式切换、可折叠检索步骤条
 * - 右侧平滑滑出原文溯源与扩读抽屉
 */
export function ChatPage({ answerStream, initialKnowledgeBaseId }: ChatPageProps) {
  const hookAnswerStream = useAnswerStream();
  const activeAnswerStream = answerStream ?? hookAnswerStream;
  const { bases, selectedBase, setSelectedBaseId, isLoading, isPermissionDenied } =
    useKnowledgeBaseContext();

  const sessions = useChatSessionStore((state) => state.sessions);
  const activeSessionId = useChatSessionStore((state) => state.activeSessionId);
  const hydrateSessions = useChatSessionStore((state) => state.hydrate);
  const createSession = useChatSessionStore((state) => state.createSession);
  const selectSession = useChatSessionStore((state) => state.selectSession);
  const renameSession = useChatSessionStore((state) => state.renameSession);
  const deleteSession = useChatSessionStore((state) => state.deleteSession);
  const syncActiveSession = useChatSessionStore((state) => state.syncActiveSession);

  const fileInputRef = useRef<HTMLInputElement | null>(null);
  const [sidebarCollapsed, setSidebarCollapsed] = useState(false);
  const [mobileSidebarOpen, setMobileSidebarOpen] = useState(false);
  const [query, setQuery] = useState('');
  const [selectedKnowledgeBaseIds, setSelectedKnowledgeBaseIds] = useState<number[]>([]);
  const [strategyProfile, setStrategyProfile] = useState<StrategyProfile>('standard');
  const [selectedCitationNumber, setSelectedCitationNumber] = useState<number>();
  const [drawerCitations, setDrawerCitations] = useState<ChatCitation[]>([]);
  const [citationDrawerOpen, setCitationDrawerOpen] = useState(false);
  const [draggingFile, setDraggingFile] = useState(false);
  const [uploadingFile, setUploadingFile] = useState(false);
  const [renamingSessionId, setRenamingSessionId] = useState<string | null>(null);
  const [renameValue, setRenameValue] = useState('');

  const [preparing, setPreparing] = useState(false);
  const turnPending = useRef(false);
  const selection = useRef(0);
  const streamRef = useRef(activeAnswerStream);
  streamRef.current = activeAnswerStream;
  const isBusy =
    preparing ||
    activeAnswerStream.state === 'submitting' ||
    activeAnswerStream.state === 'streaming';
  const numberedCitations = useMemo(
    () => numberChatCitations(activeAnswerStream.citations),
    [activeAnswerStream.citations]
  );

  useEffect(() => {
    const version = ++selection.current;
    const restore = (s?: ChatSession | null) => {
      if (s && selection.current === version && !turnPending.current) {
        streamRef.current.hydrateConversation?.(s.messages, s.citations);
        if (s.kbIds.length) setSelectedKnowledgeBaseIds(s.kbIds);
        setStrategyProfile(s.strategyProfile);
      }
    };
    const loaded = hydrateSessions();
    const state = useChatSessionStore.getState();
    restore(state.sessions.find((s) => s.id === state.activeSessionId));
    void loaded.then(async () => {
      if (selection.current !== version || turnPending.current) return;
      const current = useChatSessionStore.getState();
      if (current.source === 'remote') {
        const target = current.activeSessionId
          ? await current.loadDetail(current.activeSessionId)
          : null;
        if (target) restore(target);
        else if (selection.current === version) streamRef.current.reset();
      }
    });
    return () => {
      ++selection.current;
    };
  }, [hydrateSessions]);

  useEffect(() => {
    if (selectedKnowledgeBaseIds.length > 0 || bases.length === 0) {
      return;
    }

    const preferredId =
      initialKnowledgeBaseId && bases.some((base) => base.id === initialKnowledgeBaseId)
        ? initialKnowledgeBaseId
        : (selectedBase?.id ?? bases[0].id);
    setSelectedKnowledgeBaseIds([preferredId]);
  }, [bases, initialKnowledgeBaseId, selectedBase?.id, selectedKnowledgeBaseIds.length]);

  // 每次回答完成后自动将当前对话持久化到本地会话列表。
  useEffect(() => {
    if (
      activeAnswerStream.messages.length > 0 &&
      ['grounded', 'stopped', 'failed', 'insufficient_evidence'].includes(activeAnswerStream.state)
    ) {
      syncActiveSession({
        kbIds: selectedKnowledgeBaseIds,
        strategyProfile,
        messages: activeAnswerStream.messages,
        citations: activeAnswerStream.citations,
      });
    }
  }, [
    activeAnswerStream.citations,
    activeAnswerStream.messages,
    activeAnswerStream.state,
    selectedKnowledgeBaseIds,
    strategyProfile,
    syncActiveSession,
  ]);

  const handleKnowledgeBaseChange = (ids: number[]) => {
    if (isBusy) return;
    ++selection.current;
    const normalizedIds = ids.slice(0, 10);
    if (
      activeAnswerStream.messages.length > 0 &&
      hasKnowledgeBaseSelectionChanged(selectedKnowledgeBaseIds, normalizedIds)
    ) {
      activeAnswerStream.reset();
      createSession(normalizedIds, strategyProfile);
      setCitationDrawerOpen(false);
      setSelectedCitationNumber(undefined);
      setDrawerCitations([]);
    }
    setSelectedKnowledgeBaseIds(normalizedIds);
    setSelectedBaseId(normalizedIds[0] ?? null);
  };

  const sendQuestion = async (rawText: string, overrideProfile?: StrategyProfile) => {
    const normalizedQuery = rawText.trim();
    if (
      !normalizedQuery ||
      selectedKnowledgeBaseIds.length === 0 ||
      isBusy ||
      turnPending.current
    ) {
      return;
    }

    const effectiveProfile = overrideProfile ?? strategyProfile;
    ++selection.current;
    turnPending.current = true;
    setPreparing(true);
    try {
      const store = useChatSessionStore.getState();
      const current =
        store.sessions.find((s) => s.id === store.activeSessionId) ??
        createSession(selectedKnowledgeBaseIds, effectiveProfile);
      const remote = await store.ensureRemote(current);
      if (remote && remote.id !== current.id && current.messages.length) {
        activeAnswerStream.reset();
        antdMessage.info('历史记录已保留在本机，本次提问将保存到新的云端会话');
      }
      const request: AnswerRequest = {
        ...(remote ? { conversation_id: remote.id } : {}),
        query: normalizedQuery,
        kb_ids: selectedKnowledgeBaseIds,
        ...(effectiveProfile !== 'standard' ? { strategy_profile: effectiveProfile } : {}),
      };
      await activeAnswerStream.send(request);
      setQuery('');
    } finally {
      turnPending.current = false;
      setPreparing(false);
    }
  };

  const handleNewConversation = () => {
    ++selection.current;
    activeAnswerStream.reset();
    void useChatSessionStore
      .getState()
      .ensureRemote(createSession(selectedKnowledgeBaseIds, strategyProfile));
    setQuery('');
    setCitationDrawerOpen(false);
    setSelectedCitationNumber(undefined);
    setDrawerCitations([]);
    setMobileSidebarOpen(false);
  };

  const handleSelectSession = async (sessionId: string) => {
    if (isBusy) {
      return;
    }
    const version = ++selection.current;
    const cached = selectSession(sessionId);
    if (cached) {
      setSelectedKnowledgeBaseIds(cached.kbIds);
      setSelectedBaseId(cached.kbIds[0] ?? null);
      setStrategyProfile(cached.strategyProfile);
      activeAnswerStream.hydrateConversation?.(cached.messages, cached.citations);
    }
    const target = await useChatSessionStore.getState().loadDetail(sessionId);
    if (version !== selection.current) return;
    if (!target) {
      activeAnswerStream.reset();
      return;
    }
    setSelectedKnowledgeBaseIds(target.kbIds);
    setSelectedBaseId(target.kbIds[0] ?? null);
    setStrategyProfile(target.strategyProfile);
    activeAnswerStream.hydrateConversation?.(target.messages, target.citations);
    setCitationDrawerOpen(false);
    setMobileSidebarOpen(false);
  };

  const handleUploadFiles = async (files: FileList | null) => {
    const file = files?.[0];
    if (!file) {
      return;
    }

    const targetKbId = selectedKnowledgeBaseIds[0] ?? bases[0]?.id;
    if (!targetKbId) {
      antdMessage.warning('请先创建并选择一个资料库，再上传文件');
      return;
    }

    setUploadingFile(true);
    try {
      await uploadDocument({ kbId: targetKbId, file });
      const targetKbName = bases.find((base) => base.id === targetKbId)?.name ?? '当前资料库';
      antdMessage.success(`「${file.name}」已提交到「${targetKbName}」，正在后台整理段落`);
    } catch {
      antdMessage.error('文件上传失败，请检查文件格式或稍后重试');
    } finally {
      setUploadingFile(false);
      if (fileInputRef.current) {
        fileInputRef.current.value = '';
      }
    }
  };

  const handleDropFile = (event: DragEvent<HTMLDivElement>) => {
    event.preventDefault();
    setDraggingFile(false);
    if (event.dataTransfer.files && event.dataTransfer.files.length > 0) {
      void handleUploadFiles(event.dataTransfer.files);
    }
  };

  const openCitation = (number: number, citations: ChatCitation[]) => {
    setSelectedCitationNumber(number);
    setDrawerCitations(citations);
    setCitationDrawerOpen(true);
  };

  const handleRetryDeep = async () => {
    setStrategyProfile('deep');
    const lastUserMessage = [...activeAnswerStream.messages]
      .reverse()
      .find((item) => item.role === 'user');
    if (lastUserMessage) {
      await sendQuestion(lastUserMessage.content, 'deep');
    } else {
      await activeAnswerStream.retry();
    }
  };

  const retryQuestion = (messageId?: string) => {
    const messages = activeAnswerStream.messages;
    const end = messageId ? messages.findIndex((m) => m.id === messageId) : messages.length;
    const question = messages
      .slice(0, end)
      .reverse()
      .find((m) => m.role === 'user');
    if (question) return sendQuestion(question.content, question.strategyProfile);
    return activeAnswerStream.retry();
  };

  const sidebarContent = (
    <div className="flex h-full flex-col gap-4">
      <Button
        block
        type="primary"
        icon={<PlusOutlined />}
        disabled={isBusy}
        onClick={handleNewConversation}
      >
        新建对话
      </Button>

      {/* 最近对话列表 */}
      <div className="min-h-0 flex-1 space-y-2 overflow-y-auto">
        <div className="px-1 text-xs font-medium opacity-60">最近对话</div>
        {sessions.length === 0 ? (
          <div className="rounded-xl border border-dashed border-slate-300/50 px-3 py-4 text-center text-xs opacity-65">
            你的对话会自动保存在这里，刷新页面也不会丢失
          </div>
        ) : (
          <div className="space-y-1">
            {sessions.map((session) => {
              const isActive = session.id === activeSessionId;
              return (
                <div
                  key={session.id}
                  className={`group flex items-center justify-between gap-1 rounded-xl px-2.5 py-2 text-sm transition-colors ${
                    isActive ? 'bg-blue-500/15 font-medium text-blue-600' : 'hover:bg-slate-500/10'
                  }`}
                >
                  <button
                    type="button"
                    className="flex min-w-0 flex-1 items-center gap-2 border-0 bg-transparent p-0 text-left text-inherit"
                    onClick={() => handleSelectSession(session.id)}
                  >
                    <MessageOutlined className="shrink-0 text-xs opacity-70" aria-hidden />
                    <span className="truncate">{session.title}</span>
                  </button>
                  <span className="flex shrink-0 items-center opacity-0 transition-opacity group-hover:opacity-100">
                    <Button
                      aria-label={`重命名对话 ${session.title}`}
                      icon={<EditOutlined />}
                      size="small"
                      type="text"
                      onClick={(event) => {
                        event.stopPropagation();
                        setRenamingSessionId(session.id);
                        setRenameValue(session.title);
                      }}
                    />
                    <Button
                      aria-label={`删除对话 ${session.title}`}
                      danger
                      icon={<DeleteOutlined />}
                      size="small"
                      type="text"
                      onClick={(event) => {
                        event.stopPropagation();
                        if (isBusy) return;
                        void deleteSession(session.id).then((ok) => {
                          if (!ok) {
                            antdMessage.error('删除失败，请稍后重试');
                            return;
                          }
                          if (isActive) {
                            activeAnswerStream.reset();
                            const id = useChatSessionStore.getState().activeSessionId;
                            if (id) void handleSelectSession(id);
                          }
                        });
                      }}
                    />
                  </span>
                </div>
              );
            })}
          </div>
        )}
      </div>

      {/* 我的资料库快捷列表 */}
      <div className="space-y-2 border-t border-slate-300/40 pt-3">
        <div className="flex items-center justify-between px-1">
          <span className="text-xs font-medium opacity-60">我的资料库</span>
          <Button
            size="small"
            type="link"
            className="h-auto p-0 text-xs"
            icon={<PaperClipOutlined />}
            loading={uploadingFile}
            onClick={() => fileInputRef.current?.click()}
          >
            拖文件入库
          </Button>
        </div>

        <div className="max-h-40 space-y-1 overflow-y-auto">
          {bases.length === 0 ? (
            <Text type="secondary" className="block px-1 text-xs">
              暂无资料库，可前往「我的资料库」创建
            </Text>
          ) : (
            bases.map((base) => {
              const checked = selectedKnowledgeBaseIds.includes(base.id);
              return (
                <button
                  key={base.id}
                  type="button"
                  className={`flex w-full items-center justify-between gap-2 rounded-lg px-2.5 py-1.5 text-left text-xs transition-colors ${
                    checked ? 'bg-blue-500/12 font-medium text-blue-600' : 'hover:bg-slate-500/10'
                  }`}
                  onClick={() => {
                    const nextIds = checked
                      ? selectedKnowledgeBaseIds.filter((id) => id !== base.id)
                      : [...selectedKnowledgeBaseIds, base.id];
                    handleKnowledgeBaseChange(nextIds);
                  }}
                >
                  <span className="flex min-w-0 items-center gap-1.5">
                    <FolderOpenOutlined className="shrink-0 opacity-75" aria-hidden />
                    <span className="truncate">{base.name}</span>
                  </span>
                  {checked ? (
                    <Tag color="blue" className="m-0 text-[10px]">
                      已选
                    </Tag>
                  ) : null}
                </button>
              );
            })
          )}
        </div>
      </div>
    </div>
  );

  return (
    <div
      className="flex min-h-[calc(100vh-116px)] gap-4"
      onDragLeave={(event) => {
        if (event.currentTarget === event.target) {
          setDraggingFile(false);
        }
      }}
      onDragOver={(event) => {
        event.preventDefault();
        setDraggingFile(true);
      }}
      onDrop={handleDropFile}
    >
      {/* 隐藏的本地上传触发框 */}
      <input
        ref={fileInputRef}
        aria-label="直接上传文件到当前资料库"
        className="hidden"
        type="file"
        onChange={(event) => void handleUploadFiles(event.target.files)}
      />

      {/* 桌面左侧可收起会话与资料库栏 */}
      {!sidebarCollapsed ? (
        <aside
          aria-label="对话历史与资料库"
          className="workspace-glass workspace-glass--light hidden w-[256px] shrink-0 flex-col rounded-2xl p-3.5 lg:flex"
        >
          {sidebarContent}
        </aside>
      ) : null}

      {/* 中央沉浸对话区 */}
      <div className="relative flex min-w-0 flex-1 flex-col gap-3">
        {/* 拖拽上传浮层提示 */}
        {draggingFile ? (
          <div className="pointer-events-none absolute inset-0 z-20 flex items-center justify-center rounded-2xl border-2 border-dashed border-blue-500 bg-blue-500/10 backdrop-blur-sm">
            <div className="rounded-xl bg-white/90 px-6 py-4 text-center shadow-lg">
              <div className="text-base font-semibold text-blue-600">松手即可上传到当前资料库</div>
              <Text type="secondary" className="text-xs">
                支持 PDF、Word、Markdown 与 TXT 文档
              </Text>
            </div>
          </div>
        ) : null}

        {/* 精简顶条：收起栏开关 + 资料库多选 */}
        <div className="workspace-glass workspace-glass--light flex flex-wrap items-center justify-between gap-2.5 rounded-2xl px-3.5 py-2.5">
          <div className="flex min-w-0 flex-1 items-center gap-2">
            <Tooltip title={sidebarCollapsed ? '展开对话列表' : '收起对话列表'}>
              <Button
                aria-label={sidebarCollapsed ? '展开对话列表' : '收起对话列表'}
                className="hidden shrink-0 lg:inline-flex"
                icon={sidebarCollapsed ? <MenuUnfoldOutlined /> : <MenuFoldOutlined />}
                size="small"
                type="text"
                onClick={() => setSidebarCollapsed((prev) => !prev)}
              />
            </Tooltip>
            <Button
              aria-label="打开对话列表"
              className="shrink-0 lg:hidden"
              icon={<MessageOutlined />}
              size="small"
              onClick={() => setMobileSidebarOpen(true)}
            >
              对话
            </Button>

            <Select<number[]>
              aria-label="选择知识库"
              className="min-w-[200px] flex-1 sm:max-w-md"
              mode="multiple"
              maxCount={10}
              maxTagCount="responsive"
              loading={isLoading}
              disabled={isBusy}
              value={selectedKnowledgeBaseIds}
              options={bases.map((base) => ({ label: base.name, value: base.id }))}
              placeholder="选择要查阅的资料库（可多选）"
              onChange={handleKnowledgeBaseChange}
            />
          </div>

          <Button
            icon={<PlusOutlined />}
            size="small"
            disabled={isBusy}
            onClick={handleNewConversation}
          >
            新建对话
          </Button>
        </div>

        {isPermissionDenied ? <Alert showIcon type="error" message="没有权限读取资料库" /> : null}

        {/* 对话主舞台 */}
        <div className="workspace-glass workspace-glass--light flex min-h-[380px] flex-1 flex-col rounded-2xl p-4 sm:p-6">
          {activeAnswerStream.messages.length > 0 ? (
            <div className="mx-auto flex w-full max-w-4xl flex-col gap-5">
              {activeAnswerStream.messages.map((item) => (
                <ChatMessage
                  key={item.id}
                  message={item}
                  citations={item.citations ?? activeAnswerStream.citations}
                  onCitationClick={openCitation}
                  onRegenerate={
                    item.role === 'assistant' && !isBusy
                      ? () => void retryQuestion(item.id)
                      : undefined
                  }
                />
              ))}
            </div>
          ) : (
            <div className="my-auto flex flex-col items-center justify-center py-8 text-center">
              <Title level={3} className="!mb-2 !font-semibold">
                选好资料库，直接问任何问题，回答都会标出原文出处
              </Title>
              <Paragraph type="secondary" className="mb-6 max-w-lg text-sm">
                只根据你选中的资料回答，找不到绝不瞎编。也可以直接把文档拖到这个窗口里上传。
              </Paragraph>

              <div className="grid w-full max-w-2xl gap-2.5 sm:grid-cols-3">
                {STARTER_QUESTIONS.map((suggestion) => (
                  <button
                    key={suggestion}
                    type="button"
                    disabled={selectedKnowledgeBaseIds.length === 0 || isBusy}
                    className="rounded-xl border border-slate-300/50 bg-white/55 p-3 text-left text-xs leading-5 transition-all hover:border-blue-400 hover:bg-blue-500/10 disabled:cursor-not-allowed disabled:opacity-50"
                    onClick={() => void sendQuestion(suggestion)}
                  >
                    {suggestion}
                  </button>
                ))}
              </div>
            </div>
          )}

          {activeAnswerStream.state === 'insufficient_evidence' ? (
            <div className="mx-auto mt-5 w-full max-w-4xl">
              <RefusalCard
                onRetry={() => void retryQuestion()}
                onRetryDeep={() => void handleRetryDeep()}
              />
            </div>
          ) : null}

          {activeAnswerStream.state === 'failed' ? (
            <div className="mx-auto mt-5 w-full max-w-4xl">
              <Alert
                showIcon
                type="error"
                message="本次回答失败"
                description={activeAnswerStream.error?.message ?? '服务暂时不可用，请稍后重试。'}
                action={
                  <Button icon={<ReloadOutlined />} onClick={() => void retryQuestion()}>
                    重试
                  </Button>
                }
              />
            </div>
          ) : null}

          {activeAnswerStream.state === 'stopped' ? (
            <div className="mx-auto mt-4 w-full max-w-4xl">
              <Alert type="info" showIcon message="已停止本次生成" />
            </div>
          ) : null}
        </div>

        {/* 底部集成输入区 */}
        <div className="workspace-glass workspace-glass--standard rounded-2xl p-3.5 sm:p-4">
          <div className="mx-auto max-w-4xl space-y-3">
            <TextArea
              aria-label="问题"
              variant="borderless"
              value={query}
              maxLength={4000}
              autoSize={{ minRows: 2, maxRows: 7 }}
              disabled={isBusy}
              placeholder="问任何资料里的问题，或把文档拖进来…（Enter 发送，Shift + Enter 换行）"
              onChange={(event) => setQuery(event.target.value)}
              onPressEnter={(event) => {
                if (!event.shiftKey) {
                  event.preventDefault();
                  void sendQuestion(query);
                }
              }}
            />

            <div className="flex flex-wrap items-center justify-between gap-2 border-t border-slate-300/35 pt-2.5">
              <Space wrap size={8}>
                <Tooltip title="上传文档到当前选中的资料库">
                  <Button
                    aria-label="上传文件到当前资料库"
                    icon={<PaperClipOutlined />}
                    loading={uploadingFile}
                    size="small"
                    disabled={isBusy}
                    onClick={() => fileInputRef.current?.click()}
                  >
                    上传文件
                  </Button>
                </Tooltip>

                <Select<StrategyProfile>
                  aria-label="回答模式"
                  size="small"
                  className="w-[126px]"
                  disabled={isBusy}
                  value={strategyProfile}
                  options={STRATEGY_MODE_OPTIONS.map((item) => ({
                    label: item.label,
                    value: item.value,
                    title: item.tip,
                  }))}
                  onChange={(value) => setStrategyProfile(value)}
                />
              </Space>

              {isBusy ? (
                <Button danger icon={<StopOutlined />} onClick={activeAnswerStream.stop}>
                  停止生成
                </Button>
              ) : (
                <Button
                  type="primary"
                  icon={<SendOutlined />}
                  disabled={!query.trim() || selectedKnowledgeBaseIds.length === 0}
                  onClick={() => void sendQuestion(query)}
                >
                  发送
                </Button>
              )}
            </div>
          </div>
        </div>
      </div>

      {/* 移动端会话抽屉 */}
      <Drawer
        destroyOnHidden
        open={mobileSidebarOpen}
        placement="left"
        title="对话与资料库"
        width={280}
        onClose={() => setMobileSidebarOpen(false)}
      >
        {sidebarContent}
      </Drawer>

      {/* 重命名会话弹窗 */}
      <Modal
        title="重命名对话"
        open={Boolean(renamingSessionId)}
        okText="保存"
        cancelText="取消"
        onCancel={() => setRenamingSessionId(null)}
        onOk={() => {
          if (renamingSessionId) {
            void renameSession(renamingSessionId, renameValue).then((ok) => {
              if (!ok) antdMessage.error('重命名失败，请稍后重试');
            });
          }
          setRenamingSessionId(null);
        }}
      >
        <Input
          aria-label="新对话名称"
          maxLength={40}
          value={renameValue}
          onChange={(event) => setRenameValue(event.target.value)}
        />
      </Modal>

      {/* 右侧原文溯源与扩读抽屉 */}
      <CitationDrawer
        open={citationDrawerOpen}
        citations={drawerCitations.length > 0 ? drawerCitations : numberedCitations}
        selectedNumber={selectedCitationNumber}
        onSelectNumber={setSelectedCitationNumber}
        onClose={() => setCitationDrawerOpen(false)}
      />
    </div>
  );
}

/** 判断所选资料库集合是否实质变化（忽略顺序差异）。 */
export function hasKnowledgeBaseSelectionChanged(current: number[], next: number[]): boolean {
  if (current.length !== next.length) {
    return true;
  }
  const currentSet = new Set(current);
  return next.some((id) => !currentSet.has(id));
}
