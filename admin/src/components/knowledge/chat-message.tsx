'use client';

import { RobotOutlined, UserOutlined } from '@ant-design/icons';
import { Avatar, Card, Space, Typography } from 'antd';
import Link from 'next/link';

import type { ChatMessage as ChatMessageView } from '@/types/chat';

import { numberChatCitations, splitCitationText, type ChatCitation } from './citation.helpers';

const { Text } = Typography;

export interface ChatMessageProps {
  message: ChatMessageView;
  citations?: ChatCitation[];
  onCitationClick?: (number: number, citations: ChatCitation[]) => void;
}

export function ChatMessage({ message, citations = [], onCitationClick }: ChatMessageProps) {
  const isUser = message.role === 'user';
  const numberedCitations = numberChatCitations(message.citations ?? citations);
  const validCitationNumbers = new Set(numberedCitations.map((citation) => citation.number));
  const traceHref = message.requestId
    ? `/retrieval-lab/debug?request_id=${encodeURIComponent(message.requestId)}`
    : undefined;

  return (
    <div className={`flex gap-3 ${isUser ? 'justify-end' : 'justify-start'}`}>
      {!isUser ? <Avatar icon={<RobotOutlined />} className="shrink-0 bg-blue-600" /> : null}
      <Card
        size="small"
        className={`max-w-3xl ${isUser ? 'bg-blue-50' : 'bg-white'}`}
        styles={{ body: { padding: 16 } }}
      >
        <div className="whitespace-pre-wrap break-words leading-7">
          {isUser
            ? message.content
            : splitCitationText(message.content).map((segment, index) => {
                if (
                  segment.kind === 'citation' &&
                  validCitationNumbers.has(segment.number) &&
                  onCitationClick
                ) {
                  return (
                    <button
                      key={`${segment.value}-${index}`}
                      type="button"
                      aria-label={`查看引用 ${segment.number}`}
                      className="mx-0.5 cursor-pointer border-0 bg-transparent p-0 font-medium text-blue-600 hover:text-blue-800"
                      onClick={() => onCitationClick(segment.number, numberedCitations)}
                    >
                      {segment.value}
                    </button>
                  );
                }

                return <span key={`${segment.value}-${index}`}>{segment.value}</span>;
              })}
        </div>

        {!isUser && (numberedCitations.length > 0 || traceHref) ? (
          <Space wrap size={12} className="mt-3 border-t border-slate-100 pt-3">
            {numberedCitations.map((citation) => (
              <button
                key={`${citation.document_id}:${citation.chunk_id}`}
                type="button"
                className="cursor-pointer border-0 bg-transparent p-0 text-sm text-blue-600 hover:text-blue-800"
                onClick={() => onCitationClick?.(citation.number, numberedCitations)}
              >
                [{citation.number}] {citation.file_name}
              </button>
            ))}
            {traceHref ? (
              <Link href={traceHref}>
                <Text className="text-blue-600">查看检索过程</Text>
              </Link>
            ) : null}
          </Space>
        ) : null}
      </Card>
      {isUser ? <Avatar icon={<UserOutlined />} className="shrink-0 bg-slate-600" /> : null}
    </div>
  );
}
