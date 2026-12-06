'use client';

import { useState } from 'react';
import {
  BookOutlined,
  CheckCircleOutlined,
  CopyOutlined,
  DownOutlined,
  LoadingOutlined,
  ReloadOutlined,
  RightOutlined,
  RobotOutlined,
  UserOutlined,
} from '@ant-design/icons';
import {
  Avatar,
  Button,
  Card,
  Space,
  Tag,
  Tooltip,
  Typography,
  message as antdMessage,
} from 'antd';
import Link from 'next/link';

import type { ChatMessage as ChatMessageView } from '@/types/chat';

import { numberChatCitations, splitCitationText, type ChatCitation } from './citation.helpers';

const { Text } = Typography;

export interface ChatMessageProps {
  message: ChatMessageView;
  citations?: ChatCitation[];
  onCitationClick?: (number: number, citations: ChatCitation[]) => void;
  onRegenerate?: () => void;
}

/**
 * 单条对话气泡组件：
 * - 支持可折叠的思考与检索步骤条（完成后自动收起，不占版面）
 * - 行内引用角标 [1][2] 支持悬停摘要与点击打开右侧溯源抽屉
 * - 底部提供复制、重新回答与来源快捷栏
 */
export function ChatMessage({
  message,
  citations = [],
  onCitationClick,
  onRegenerate,
}: ChatMessageProps) {
  const isUser = message.role === 'user';
  const isStreaming = message.status === 'streaming';
  const [stepsExpanded, setStepsExpanded] = useState(false);

  const numberedCitations = numberChatCitations(message.citations ?? citations);
  const citationByNumber = new Map(
    numberedCitations.map((citation) => [citation.number, citation])
  );
  const distinctDocCount = new Set(numberedCitations.map((item) => item.document_id)).size;
  const steps = message.steps ?? [];

  const traceHref = message.requestId
    ? `/retrieval-lab/debug?request_id=${encodeURIComponent(message.requestId)}`
    : undefined;

  const handleCopy = async () => {
    try {
      await navigator.clipboard.writeText(message.content);
      antdMessage.success('已复制回答内容');
    } catch {
      antdMessage.warning('当前浏览器不支持自动复制');
    }
  };

  const showProcessBar =
    !isUser && (isStreaming || steps.length > 0 || numberedCitations.length > 0);
  const processSummaryText = isStreaming
    ? steps.length > 0
      ? steps[steps.length - 1].title
      : '正在查阅资料库并整理依据…'
    : numberedCitations.length > 0
      ? `已查阅 ${distinctDocCount} 份文档 · ${numberedCitations.length} 处依据`
      : `已完成 ${steps.length} 步检索分析`;

  return (
    <div className={`flex gap-3 ${isUser ? 'justify-end' : 'justify-start'}`}>
      {!isUser ? (
        <Avatar
          icon={<RobotOutlined />}
          className="mt-1 shrink-0 bg-gradient-to-br from-indigo-500 to-blue-600"
        />
      ) : null}

      <Card
        size="small"
        className={`max-w-3xl rounded-2xl ${
          isUser ? 'border-blue-400/30 bg-blue-500/12' : 'workspace-glass workspace-glass--standard'
        }`}
        styles={{ body: { padding: '14px 16px' } }}
      >
        {/* 可折叠思考与检索过程条 */}
        {showProcessBar ? (
          <div className="mb-3">
            <button
              type="button"
              className="inline-flex items-center gap-1.5 rounded-lg border border-slate-300/50 bg-slate-500/5 px-2.5 py-1 text-xs transition-colors hover:bg-slate-500/10"
              onClick={() => setStepsExpanded((prev) => !prev)}
            >
              {isStreaming ? (
                <LoadingOutlined className="text-blue-500" aria-hidden />
              ) : (
                <CheckCircleOutlined className="text-emerald-500" aria-hidden />
              )}
              <span>{processSummaryText}</span>
              {stepsExpanded ? <DownOutlined aria-hidden /> : <RightOutlined aria-hidden />}
            </button>

            {stepsExpanded ? (
              <div className="mt-2 space-y-1.5 rounded-xl border border-slate-300/40 bg-slate-500/5 p-3 text-xs">
                {steps.length > 0 ? (
                  steps.map((step) => (
                    <div key={step.id} className="flex items-start justify-between gap-2">
                      <div>
                        <Text strong className="text-xs">
                          {step.title}
                        </Text>
                        {step.detail ? (
                          <Text type="secondary" className="block text-xs">
                            {step.detail}
                          </Text>
                        ) : null}
                      </div>
                      {step.durationMs !== undefined ? (
                        <Tag className="m-0 text-[11px]">{step.durationMs}ms</Tag>
                      ) : null}
                    </div>
                  ))
                ) : (
                  <Text type="secondary" className="text-xs">
                    {numberedCitations.length > 0
                      ? `本次共命中 ${distinctDocCount} 份文档中的 ${numberedCitations.length} 条可靠证据，点击下方来源或角标可核对上下文。`
                      : '正在从已选资料库中检索相关内容…'}
                  </Text>
                )}
              </div>
            ) : null}
          </div>
        ) : null}

        {/* 正文与行内引用角标 */}
        <div className="whitespace-pre-wrap break-words text-[15px] leading-7">
          {isUser
            ? message.content
            : splitCitationText(message.content).map((segment, index) => {
                if (segment.kind === 'citation' && onCitationClick) {
                  const matched = citationByNumber.get(segment.number);
                  if (matched) {
                    const preview =
                      matched.content.length > 80
                        ? `${matched.content.slice(0, 80)}…`
                        : matched.content;
                    return (
                      <Tooltip
                        key={`${segment.value}-${index}`}
                        title={
                          <div className="max-w-xs space-y-1">
                            <div className="font-medium">{matched.file_name}</div>
                            <div className="text-xs opacity-90">{preview}</div>
                          </div>
                        }
                      >
                        <button
                          type="button"
                          aria-label={`查看引用 ${segment.number}`}
                          className="mx-0.5 inline-flex cursor-pointer items-center rounded bg-blue-500/15 px-1.5 py-0.5 text-xs font-semibold text-blue-600 transition-colors hover:bg-blue-500/25"
                          onClick={() => onCitationClick(segment.number, numberedCitations)}
                        >
                          {segment.value}
                        </button>
                      </Tooltip>
                    );
                  }
                }

                return <span key={`${segment.value}-${index}`}>{segment.value}</span>;
              })}
        </div>

        {/* 助手消息底部操作栏与来源列表 */}
        {!isUser && !isStreaming ? (
          <div className="mt-3 space-y-2 border-t border-slate-300/35 pt-2.5">
            {numberedCitations.length > 0 ? (
              <div className="flex flex-wrap gap-1.5">
                {numberedCitations.map((citation) => (
                  <button
                    key={`${citation.document_id}:${citation.chunk_id}`}
                    type="button"
                    className="inline-flex cursor-pointer items-center gap-1 rounded-full border border-blue-400/30 bg-blue-500/10 px-2.5 py-0.5 text-xs text-blue-600 transition-colors hover:bg-blue-500/20"
                    onClick={() => onCitationClick?.(citation.number, numberedCitations)}
                  >
                    <span>[{citation.number}]</span>
                    <span className="max-w-[180px] truncate">{citation.file_name}</span>
                  </button>
                ))}
              </div>
            ) : null}

            <Space wrap size={4}>
              <Button
                icon={<CopyOutlined />}
                size="small"
                type="text"
                onClick={() => void handleCopy()}
              >
                复制
              </Button>
              {onRegenerate ? (
                <Button icon={<ReloadOutlined />} size="small" type="text" onClick={onRegenerate}>
                  重新回答
                </Button>
              ) : null}
              {numberedCitations.length > 0 && onCitationClick ? (
                <Button
                  icon={<BookOutlined />}
                  size="small"
                  type="text"
                  onClick={() => onCitationClick(numberedCitations[0].number, numberedCitations)}
                >
                  查看 {numberedCitations.length} 条来源
                </Button>
              ) : null}
              {traceHref ? (
                <Link href={traceHref}>
                  <Button size="small" type="link">
                    查看检索过程
                  </Button>
                </Link>
              ) : null}
            </Space>
          </div>
        ) : null}
      </Card>

      {isUser ? <Avatar icon={<UserOutlined />} className="mt-1 shrink-0 bg-slate-600" /> : null}
    </div>
  );
}
