'use client';

import { Descriptions, Drawer, Empty, Grid, Space, Tag, Typography } from 'antd';

import { numberChatCitations, type ChatCitation } from './citation.helpers';

const { Paragraph, Text } = Typography;

export type CitationDrawerPlacement = 'bottom' | 'right';

export function getCitationDrawerPlacement(isDesktop: boolean): CitationDrawerPlacement {
  return isDesktop ? 'right' : 'bottom';
}

export interface CitationDrawerProps {
  open: boolean;
  citations: ChatCitation[];
  selectedNumber?: number;
  onClose: () => void;
}

export function CitationDrawer({ open, citations, selectedNumber, onClose }: CitationDrawerProps) {
  const screens = Grid.useBreakpoint();
  const placement = getCitationDrawerPlacement(Boolean(screens.md));
  const numberedCitations = numberChatCitations(citations);
  const selectedCitation = selectedNumber
    ? numberedCitations.find((citation) => citation.number === selectedNumber)
    : numberedCitations[0];

  return (
    <Drawer
      destroyOnHidden
      open={open}
      onClose={onClose}
      title={selectedCitation ? `引用 [${selectedCitation.number}]` : '回答引用'}
      placement={placement}
      width={placement === 'right' ? 560 : undefined}
      height={placement === 'bottom' ? '80vh' : undefined}
    >
      {selectedCitation ? (
        <Space direction="vertical" size={20} className="w-full">
          <Descriptions bordered column={1} size="small" title="来源信息">
            <Descriptions.Item label="文件名">{selectedCitation.file_name}</Descriptions.Item>
            <Descriptions.Item label="知识库 ID">{selectedCitation.kb_id}</Descriptions.Item>
            <Descriptions.Item label="文档 ID">{selectedCitation.document_id}</Descriptions.Item>
            <Descriptions.Item label="Chunk ID">{selectedCitation.chunk_id}</Descriptions.Item>
            {selectedCitation.page_number ? (
              <Descriptions.Item label="页码">{selectedCitation.page_number}</Descriptions.Item>
            ) : null}
            {selectedCitation.section_title ? (
              <Descriptions.Item label="章节">{selectedCitation.section_title}</Descriptions.Item>
            ) : null}
          </Descriptions>

          <div>
            <Tag color="blue">证据片段</Tag>
            <Paragraph className="mt-3 whitespace-pre-wrap break-words rounded-lg bg-slate-50 p-4">
              {selectedCitation.content}
            </Paragraph>
            <Text type="secondary">此处仅展示本次回答返回的证据片段，不代表完整文档内容。</Text>
          </div>
        </Space>
      ) : (
        <Empty description="当前回答没有可展示的引用" />
      )}
    </Drawer>
  );
}
