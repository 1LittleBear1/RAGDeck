'use client';

import { PlusOutlined, ReloadOutlined, SendOutlined, StopOutlined } from '@ant-design/icons';
import { Alert, Button, Card, Empty, Input, Select, Space, Typography } from 'antd';
import { useEffect, useMemo, useState } from 'react';

import { useKnowledgeBaseContext } from '@/components/admin/knowledge-base-provider';
import {
  useAnswerStream,
  type UseAnswerStreamResult,
} from '@/services/knowledge/use-answer-stream';
import type { AnswerRequest } from '@/types/chat';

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

export function ChatPage({ answerStream, initialKnowledgeBaseId }: ChatPageProps) {
  const hookAnswerStream = useAnswerStream();
  const activeAnswerStream = answerStream ?? hookAnswerStream;
  const { bases, selectedBase, setSelectedBaseId, isLoading, isPermissionDenied } =
    useKnowledgeBaseContext();
  const [query, setQuery] = useState('');
  const [selectedKnowledgeBaseIds, setSelectedKnowledgeBaseIds] = useState<number[]>([]);
  const [selectedCitationNumber, setSelectedCitationNumber] = useState<number>();
  const [drawerCitations, setDrawerCitations] = useState<ChatCitation[]>([]);
  const [citationDrawerOpen, setCitationDrawerOpen] = useState(false);
  const isBusy =
    activeAnswerStream.state === 'submitting' || activeAnswerStream.state === 'streaming';
  const numberedCitations = useMemo(
    () => numberChatCitations(activeAnswerStream.citations),
    [activeAnswerStream.citations]
  );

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

  const handleKnowledgeBaseChange = (ids: number[]) => {
    const normalizedIds = ids.slice(0, 10);
    if (
      activeAnswerStream.messages.length > 0 &&
      hasKnowledgeBaseSelectionChanged(selectedKnowledgeBaseIds, normalizedIds)
    ) {
      activeAnswerStream.reset();
      setCitationDrawerOpen(false);
      setSelectedCitationNumber(undefined);
      setDrawerCitations([]);
    }
    setSelectedKnowledgeBaseIds(normalizedIds);
    setSelectedBaseId(normalizedIds[0] ?? null);
  };

  const handleSend = async () => {
    const normalizedQuery = query.trim();
    if (!normalizedQuery || selectedKnowledgeBaseIds.length === 0 || isBusy) {
      return;
    }

    const request: AnswerRequest = {
      query: normalizedQuery,
      kb_ids: selectedKnowledgeBaseIds,
    };
    await activeAnswerStream.send(request);
    setQuery('');
  };

  const handleNewConversation = () => {
    activeAnswerStream.reset();
    setQuery('');
    setCitationDrawerOpen(false);
    setSelectedCitationNumber(undefined);
    setDrawerCitations([]);
  };

  const openCitation = (number: number, citations: ChatCitation[]) => {
    setSelectedCitationNumber(number);
    setDrawerCitations(citations);
    setCitationDrawerOpen(true);
  };

  return (
    <div className="mx-auto flex max-w-5xl flex-col gap-4 pb-6">
      <div className="flex flex-col justify-between gap-3 md:flex-row md:items-start">
        <div>
          <Title level={2} className="mb-1">
            知识问答
          </Title>
          <Paragraph type="secondary" className="mb-0">
            回答只基于已选知识库中的可用证据生成。
          </Paragraph>
        </div>
        <Button icon={<PlusOutlined />} onClick={handleNewConversation} disabled={isBusy}>
          新建对话
        </Button>
      </div>

      <Alert
        className="workspace-chat-notice"
        showIcon
        type="info"
        message="历史仅保留在当前页面会话"
        description="第一版不会持久化对话；刷新或离开页面后，当前消息不会自动恢复。"
      />

      {isPermissionDenied ? <Alert showIcon type="error" message="没有权限读取知识库" /> : null}

      <Card className="workspace-chat-selector">
        <Space direction="vertical" size={8} className="w-full">
          <Text strong>选择知识库</Text>
          <Select<number[]>
            aria-label="选择知识库"
            mode="multiple"
            maxCount={10}
            loading={isLoading}
            disabled={isBusy}
            value={selectedKnowledgeBaseIds}
            options={bases.map((base) => ({ label: base.name, value: base.id }))}
            placeholder="至少选择一个知识库"
            onChange={handleKnowledgeBaseChange}
          />
          <Text type="secondary">切换知识库会自动开启新对话，避免混用不同证据范围。</Text>
        </Space>
      </Card>

      <Card
        className={`workspace-chat-stage ${
          activeAnswerStream.messages.length === 0 ? 'workspace-chat-stage--empty' : ''
        }`}
      >
        {activeAnswerStream.messages.length > 0 ? (
          <Space direction="vertical" size={20} className="w-full">
            {activeAnswerStream.messages.map((message) => (
              <ChatMessage
                key={message.id}
                message={message}
                citations={activeAnswerStream.citations}
                onCitationClick={openCitation}
              />
            ))}
          </Space>
        ) : (
          <Empty
            image={Empty.PRESENTED_IMAGE_SIMPLE}
            description="选择知识库后，提出一个需要证据支持的问题"
          />
        )}

        {activeAnswerStream.state === 'insufficient_evidence' ? (
          <div className="mt-5">
            <RefusalCard onRetry={() => void activeAnswerStream.retry()} />
          </div>
        ) : null}

        {activeAnswerStream.state === 'failed' ? (
          <Alert
            className="mt-5"
            showIcon
            type="error"
            message="本次回答失败"
            description={activeAnswerStream.error?.message ?? '服务暂时不可用，请稍后重试。'}
            action={
              <Button icon={<ReloadOutlined />} onClick={() => void activeAnswerStream.retry()}>
                重试
              </Button>
            }
          />
        ) : null}

        {activeAnswerStream.state === 'stopped' ? (
          <Alert className="mt-5" type="info" showIcon message="已停止本次生成" />
        ) : null}
      </Card>

      <Card className="workspace-chat-composer">
        <Space direction="vertical" size={12} className="w-full">
          <TextArea
            aria-label="问题"
            value={query}
            maxLength={4000}
            autoSize={{ minRows: 3, maxRows: 8 }}
            disabled={isBusy}
            placeholder="请输入问题，最多 4000 个字符"
            onChange={(event) => setQuery(event.target.value)}
            onPressEnter={(event) => {
              if (!event.shiftKey) {
                event.preventDefault();
                void handleSend();
              }
            }}
          />
          <div className="flex items-center justify-between gap-3">
            <Text type="secondary">Enter 发送，Shift + Enter 换行</Text>
            {isBusy ? (
              <Button danger icon={<StopOutlined />} onClick={activeAnswerStream.stop}>
                停止生成
              </Button>
            ) : (
              <Button
                type="primary"
                icon={<SendOutlined />}
                disabled={!query.trim() || selectedKnowledgeBaseIds.length === 0}
                onClick={() => void handleSend()}
              >
                发送
              </Button>
            )}
          </div>
        </Space>
      </Card>

      <CitationDrawer
        open={citationDrawerOpen}
        citations={drawerCitations.length > 0 ? drawerCitations : numberedCitations}
        selectedNumber={selectedCitationNumber}
        onClose={() => setCitationDrawerOpen(false)}
      />
    </div>
  );
}

export function hasKnowledgeBaseSelectionChanged(current: number[], next: number[]): boolean {
  if (current.length !== next.length) {
    return true;
  }
  const currentSet = new Set(current);
  return next.some((id) => !currentSet.has(id));
}
