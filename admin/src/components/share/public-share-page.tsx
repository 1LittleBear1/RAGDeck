'use client';

import { useEffect, useMemo, useState } from 'react';
import { DatabaseOutlined, LockOutlined, SendOutlined } from '@ant-design/icons';
import { Alert, Button, Card, Input, Space, Spin, Typography } from 'antd';
import { ChatMessage } from '@/components/knowledge/chat-message';
import { CitationDrawer } from '@/components/knowledge/citation-drawer';
import type { ChatCitation } from '@/components/knowledge/citation.helpers';
import { RefusalCard } from '@/components/knowledge/refusal-card';
import { ThemeStudioPopover } from '@/components/theme/theme-studio-popover';
import { ZenPeekButton } from '@/components/theme/zen-peek-button';
import { PhotoPageBackground } from '@/components/ui/photo-page-background';
import {
  askPublicShareQuestion,
  fetchPublicShareMeta,
  isContractPendingError,
  type PublicShareMeta,
} from '@/services/knowledge-bases/extended-contracts';
import { resolveThemeSurface, useThemeStore } from '@/services/theme/theme-store';
import type { ChatMessage as ChatMessageView } from '@/types/chat';

const { Paragraph, Text, Title } = Typography;
const { TextArea } = Input;

export interface PublicSharePageProps {
  token: string;
}

/**
 * 独立只读访客问答页（/share/[token]）：
 * 免登录即可基于被分享的资料库提问并核对原文出处。
 */
export function PublicSharePage({ token }: PublicSharePageProps) {
  const preferences = useThemeStore((state) => state.preferences);
  const customPhotos = useThemeStore((state) => state.customPhotos);
  const analyzedMetrics = useThemeStore((state) => state.analyzedMetrics);
  const zenPeek = useThemeStore((state) => state.zenPeek);

  const surface = useMemo(
    () =>
      resolveThemeSurface({
        preferences,
        customPhotos,
        analyzedMetrics,
        pageSlot: 'chat',
        isAdvancedMode: false,
      }),
    [analyzedMetrics, customPhotos, preferences]
  );

  const [meta, setMeta] = useState<PublicShareMeta | null>(null);
  const [loadingMeta, setLoadingMeta] = useState(true);
  const [metaError, setMetaError] = useState<string | null>(null);
  const [password, setPassword] = useState('');
  const [query, setQuery] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [messages, setMessages] = useState<ChatMessageView[]>([]);
  const [insufficient, setInsufficient] = useState(false);
  const [askError, setAskError] = useState<string | null>(null);
  const [drawerOpen, setDrawerOpen] = useState(false);
  const [drawerCitations, setDrawerCitations] = useState<ChatCitation[]>([]);
  const [selectedCitationNumber, setSelectedCitationNumber] = useState<number>();

  useEffect(() => {
    let cancelled = false;
    const loadMeta = async () => {
      setLoadingMeta(true);
      setMetaError(null);
      try {
        const result = await fetchPublicShareMeta(token);
        if (!cancelled) {
          setMeta(result);
        }
      } catch (error) {
        if (!cancelled) {
          setMetaError(
            isContractPendingError(error)
              ? '当前后端尚未开启公开分享访客接口（GET /api/public/shares/:token），上线后访客即可直接通过此链接提问。'
              : '分享链接无效或已失效，请联系分享者重新获取。'
          );
        }
      } finally {
        if (!cancelled) {
          setLoadingMeta(false);
        }
      }
    };

    void loadMeta();
    return () => {
      cancelled = true;
    };
  }, [token]);

  const handleAsk = async () => {
    const cleaned = query.trim();
    if (!cleaned || submitting) {
      return;
    }

    setSubmitting(true);
    setAskError(null);
    setInsufficient(false);
    const userMsg: ChatMessageView = {
      id: `guest-u-${Date.now()}`,
      role: 'user',
      content: cleaned,
      status: 'grounded',
      createdAt: Date.now(),
    };
    setMessages((prev) => [...prev, userMsg]);
    setQuery('');

    try {
      const response = await askPublicShareQuestion({
        token,
        query: cleaned,
        password: password || undefined,
      });
      if (response.answer_status === 'insufficient_evidence') {
        setInsufficient(true);
      } else {
        const assistantMsg: ChatMessageView = {
          id: `guest-a-${Date.now()}`,
          role: 'assistant',
          content: response.answer,
          status: 'grounded',
          citations: response.citations,
          createdAt: Date.now(),
        };
        setMessages((prev) => [...prev, assistantMsg]);
      }
    } catch (error) {
      setAskError(
        isContractPendingError(error)
          ? '公开访客问答接口尚未开启（POST /api/public/shares/:token/answer）。'
          : '提问失败，请确认访问密码是否正确或稍后重试。'
      );
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <PhotoPageBackground
      baseGradient={surface.baseGradient}
      blurPx={preferences.blurPx}
      cardOpacity={preferences.cardOpacity}
      focalPoint={preferences.focalPoint}
      glassTone={surface.resolvedTone}
      imageUrl={surface.activePhoto?.url ?? ''}
      testId="public-share-background"
      themeMode={surface.effectiveMode}
      variant="workspace-shell"
      veilOpacity={preferences.veilOpacity}
      zenPeek={zenPeek && surface.isPhotoActive}
    >
      <div className="mx-auto flex min-h-screen max-w-4xl flex-col gap-4 px-4 py-6 sm:px-6">
        <header className="workspace-glass workspace-glass--light flex items-center justify-between gap-3 rounded-2xl px-4 py-3">
          <div className="flex items-center gap-2.5">
            <div className="flex h-9 w-9 items-center justify-center rounded-xl bg-gradient-to-br from-indigo-500 to-blue-600 text-white">
              <DatabaseOutlined aria-hidden />
            </div>
            <div>
              <div className="text-sm font-semibold">
                {meta ? meta.kb_name : 'RAGDeck 只读知识库'}
              </div>
              <Text type="secondary" className="text-xs">
                免登录只读问答 · 回答附带原文出处
              </Text>
            </div>
          </div>

          <Space size={8}>
            <ThemeStudioPopover pageSlot="chat" showAdvancedToggle={false} />
            <ZenPeekButton compact isPhotoActive={surface.isPhotoActive} />
          </Space>
        </header>

        {loadingMeta ? (
          <Card className="workspace-glass workspace-glass--standard py-12 text-center">
            <Spin tip="正在读取分享的资料库…" />
          </Card>
        ) : metaError ? (
          <Card className="workspace-glass workspace-glass--standard">
            <Alert showIcon type="info" message="暂时无法打开此分享链接" description={metaError} />
          </Card>
        ) : (
          <>
            {meta?.kb_description ? (
              <div className="workspace-glass workspace-glass--light rounded-2xl px-4 py-3 text-sm">
                <Paragraph className="mb-0">{meta.kb_description}</Paragraph>
              </div>
            ) : null}

            {meta?.requires_password ? (
              <div className="workspace-glass workspace-glass--light flex items-center gap-3 rounded-2xl px-4 py-3">
                <LockOutlined />
                <Input.Password
                  aria-label="分享访问密码"
                  className="max-w-xs"
                  placeholder="请输入分享者提供的访问密码"
                  value={password}
                  onChange={(event) => setPassword(event.target.value)}
                />
              </div>
            ) : null}

            <div className="workspace-glass workspace-glass--light flex min-h-[360px] flex-1 flex-col gap-4 rounded-2xl p-5">
              {messages.length === 0 ? (
                <div className="my-auto text-center">
                  <Title level={4}>直接向「{meta?.kb_name}」提问</Title>
                  <Text type="secondary">
                    所有回答仅基于这份被分享的资料生成，并会标明原文出处。
                  </Text>
                </div>
              ) : (
                messages.map((item) => (
                  <ChatMessage
                    key={item.id}
                    message={item}
                    citations={item.citations}
                    onCitationClick={(number, list) => {
                      setSelectedCitationNumber(number);
                      setDrawerCitations(list);
                      setDrawerOpen(true);
                    }}
                  />
                ))
              )}

              {insufficient ? <RefusalCard /> : null}
              {askError ? <Alert showIcon type="error" message={askError} /> : null}
            </div>

            <div className="workspace-glass workspace-glass--standard rounded-2xl p-4">
              <Space direction="vertical" size={10} className="w-full">
                <TextArea
                  aria-label="访客提问输入框"
                  variant="borderless"
                  autoSize={{ minRows: 2, maxRows: 6 }}
                  disabled={submitting}
                  placeholder="输入你想了解的问题…（Enter 发送）"
                  value={query}
                  onChange={(event) => setQuery(event.target.value)}
                  onPressEnter={(event) => {
                    if (!event.shiftKey) {
                      event.preventDefault();
                      void handleAsk();
                    }
                  }}
                />
                <div className="flex justify-end">
                  <Button
                    type="primary"
                    icon={<SendOutlined />}
                    loading={submitting}
                    disabled={!query.trim()}
                    onClick={() => void handleAsk()}
                  >
                    提问
                  </Button>
                </div>
              </Space>
            </div>
          </>
        )}

        <CitationDrawer
          open={drawerOpen}
          citations={drawerCitations}
          selectedNumber={selectedCitationNumber}
          onSelectNumber={setSelectedCitationNumber}
          onClose={() => setDrawerOpen(false)}
        />
      </div>
    </PhotoPageBackground>
  );
}
