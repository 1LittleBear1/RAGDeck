'use client';

import { useEffect, useState } from 'react';
import {
  ArrowDownOutlined,
  ArrowUpOutlined,
  BookOutlined,
  FileTextOutlined,
} from '@ant-design/icons';
import {
  Alert,
  Button,
  Descriptions,
  Drawer,
  Empty,
  Grid,
  Space,
  Spin,
  Tag,
  Typography,
} from 'antd';
import {
  fetchDocumentChunkWindow,
  fetchDocumentOutline,
  isContractPendingError,
  type DocumentChunkWindowItem,
  type DocumentOutlineNode,
} from '@/services/knowledge-bases/extended-contracts';

import { numberChatCitations, type ChatCitation } from './citation.helpers';

const { Paragraph, Text } = Typography;

export type CitationDrawerPlacement = 'bottom' | 'right';

/** 桌面端右侧滑出，移动端底部滑出。 */
export function getCitationDrawerPlacement(isDesktop: boolean): CitationDrawerPlacement {
  return isDesktop ? 'right' : 'bottom';
}

export interface CitationDrawerProps {
  snapshotOnly?: boolean;
  open: boolean;
  citations: ChatCitation[];
  selectedNumber?: number;
  onSelectNumber?: (number: number) => void;
  onClose: () => void;
}

function renderOutlineNodes(nodes: DocumentOutlineNode[], depth = 0): React.ReactNode {
  return (
    <ul className={depth === 0 ? 'space-y-1.5 pl-0 list-none' : 'mt-1 space-y-1 pl-4 list-none'}>
      {nodes.map((node) => (
        <li key={node.id} className="text-sm">
          <div className="flex items-center justify-between gap-2 rounded-md px-2 py-1 hover:bg-slate-500/10">
            <span className="truncate">{node.title}</span>
            {node.page_number ? (
              <Text type="secondary" className="shrink-0 text-xs">
                第 {node.page_number} 页
              </Text>
            ) : null}
          </div>
          {node.children && node.children.length > 0
            ? renderOutlineNodes(node.children, depth + 1)
            : null}
        </li>
      ))}
    </ul>
  );
}

/**
 * 右侧原文溯源与扩读抽屉：
 * 展示命中证据片段，支持在多条来源间快速切换，并提供「读上一段 / 读下一段 / 查看文档目录」扩展能力。
 */
export function CitationDrawer({
  snapshotOnly = false,
  open,
  citations,
  selectedNumber,
  onSelectNumber,
  onClose,
}: CitationDrawerProps) {
  const screens = Grid.useBreakpoint();
  const placement = getCitationDrawerPlacement(Boolean(screens.md));
  const numberedCitations = numberChatCitations(citations);
  const [internalNumber, setInternalNumber] = useState<number | undefined>(selectedNumber);

  const activeNumber = selectedNumber ?? internalNumber ?? numberedCitations[0]?.number;
  const selectedCitation = activeNumber
    ? numberedCitations.find((citation) => citation.number === activeNumber)
    : numberedCitations[0];

  const [beforeDepth, setBeforeDepth] = useState(0);
  const [afterDepth, setAfterDepth] = useState(0);
  const [windowChunks, setWindowChunks] = useState<DocumentChunkWindowItem[]>([]);
  const [loadingWindow, setLoadingWindow] = useState(false);
  const [windowNotice, setWindowNotice] = useState<string | null>(null);

  const [outlineOpen, setOutlineOpen] = useState(false);
  const [outlineNodes, setOutlineNodes] = useState<DocumentOutlineNode[]>([]);
  const [loadingOutline, setLoadingOutline] = useState(false);
  const [outlineNotice, setOutlineNotice] = useState<string | null>(null);

  useEffect(() => {
    setInternalNumber(selectedNumber);
  }, [selectedNumber]);

  // 切换不同引用时重置扩读和目录状态。
  useEffect(() => {
    setBeforeDepth(0);
    setAfterDepth(0);
    setWindowChunks([]);
    setWindowNotice(null);
    setOutlineOpen(false);
    setOutlineNodes([]);
    setOutlineNotice(null);
  }, [selectedCitation?.document_id, selectedCitation?.chunk_id]);

  const handleSelectCitation = (num: number) => {
    setInternalNumber(num);
    onSelectNumber?.(num);
  };

  const loadContextWindow = async (direction: 'prev' | 'next') => {
    if (!selectedCitation || loadingWindow) {
      return;
    }

    const nextBefore = direction === 'prev' ? beforeDepth + 1 : beforeDepth;
    const nextAfter = direction === 'next' ? afterDepth + 1 : afterDepth;
    setLoadingWindow(true);
    setWindowNotice(null);
    try {
      const response = await fetchDocumentChunkWindow({
        docId: selectedCitation.document_id,
        chunkIndex: selectedCitation.chunk_index,
        before: nextBefore,
        after: nextAfter,
      });
      setBeforeDepth(nextBefore);
      setAfterDepth(nextAfter);
      setWindowChunks(response.chunks ?? []);
      if (!response.chunks || response.chunks.length === 0) {
        setWindowNotice('没有更多相邻段落了。');
      }
    } catch (error) {
      if (isContractPendingError(error)) {
        setWindowNotice('后端段落扩读接口尚未开启，待接口上线后即可直接查看相邻上下文。');
      } else {
        setWindowNotice('加载相邻段落失败，请稍后重试。');
      }
    } finally {
      setLoadingWindow(false);
    }
  };

  const handleToggleOutline = async () => {
    if (!selectedCitation) {
      return;
    }
    if (outlineOpen) {
      setOutlineOpen(false);
      return;
    }

    setOutlineOpen(true);
    if (outlineNodes.length > 0 || outlineNotice) {
      return;
    }

    setLoadingOutline(true);
    try {
      const response = await fetchDocumentOutline(selectedCitation.document_id);
      setOutlineNodes(response.sections ?? []);
      if (!response.sections || response.sections.length === 0) {
        setOutlineNotice('该文档暂未解析出章节目录。');
      }
    } catch (error) {
      if (isContractPendingError(error)) {
        setOutlineNotice('后端文档目录接口尚未开启，待接口上线后将展示章节大纲树。');
      } else {
        setOutlineNotice('读取文档目录失败，请稍后重试。');
      }
    } finally {
      setLoadingOutline(false);
    }
  };

  const prevChunks = selectedCitation
    ? windowChunks.filter((item) => item.chunk_index < selectedCitation.chunk_index)
    : [];
  const nextChunks = selectedCitation
    ? windowChunks.filter((item) => item.chunk_index > selectedCitation.chunk_index)
    : [];

  return (
    <Drawer
      destroyOnHidden
      open={open}
      onClose={onClose}
      title={selectedCitation ? `引用 [${selectedCitation.number}]` : '回答引用'}
      placement={placement}
      width={placement === 'right' ? 560 : undefined}
      height={placement === 'bottom' ? '82vh' : undefined}
    >
      {selectedCitation ? (
        <Space direction="vertical" size={18} className="w-full">
          {/* 多条来源快速切换 */}
          {numberedCitations.length > 1 ? (
            <div className="flex flex-wrap gap-1.5" aria-label="切换引用来源">
              {numberedCitations.map((citation) => {
                const isSelected = citation.number === selectedCitation.number;
                return (
                  <Button
                    key={`${citation.document_id}:${citation.chunk_id}`}
                    size="small"
                    type={isSelected ? 'primary' : 'default'}
                    onClick={() => handleSelectCitation(citation.number)}
                  >
                    [{citation.number}] {citation.file_name}
                  </Button>
                );
              })}
            </div>
          ) : null}

          <Descriptions bordered column={1} size="small" title="来源信息">
            <Descriptions.Item label="文件名">
              <Space size={6}>
                <FileTextOutlined aria-hidden />
                <span>{selectedCitation.file_name}</span>
              </Space>
            </Descriptions.Item>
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

          {/* 访客仅查看分享回答附带的引用原文。 */}
          {!snapshotOnly && (
            <Space wrap size={8}>
              <Button
                icon={<ArrowUpOutlined />}
                loading={loadingWindow}
                size="small"
                onClick={() => void loadContextWindow('prev')}
              >
                读上一段
              </Button>
              <Button
                icon={<ArrowDownOutlined />}
                loading={loadingWindow}
                size="small"
                onClick={() => void loadContextWindow('next')}
              >
                读下一段
              </Button>
              <Button
                icon={<BookOutlined />}
                loading={loadingOutline}
                size="small"
                type={outlineOpen ? 'primary' : 'default'}
                onClick={() => void handleToggleOutline()}
              >
                查看文档目录
              </Button>
            </Space>
          )}

          {windowNotice ? <Alert showIcon type="info" message={windowNotice} /> : null}

          {outlineOpen ? (
            <div className="rounded-xl border border-slate-200/70 p-3">
              <div className="mb-2 text-xs font-semibold">文档章节目录</div>
              {loadingOutline ? (
                <div className="py-4 text-center">
                  <Spin size="small" />
                </div>
              ) : outlineNotice ? (
                <Text type="secondary" className="text-xs">
                  {outlineNotice}
                </Text>
              ) : (
                renderOutlineNodes(outlineNodes)
              )}
            </div>
          ) : null}

          {/* 前序扩读内容 */}
          {prevChunks.map((chunk) => (
            <div
              key={chunk.chunk_id}
              className="rounded-xl border border-dashed border-slate-300/80 p-3 text-sm opacity-85"
            >
              <Text type="secondary" className="mb-1 block text-xs">
                上一段（#{chunk.chunk_index}）
              </Text>
              <div className="whitespace-pre-wrap break-words leading-6">{chunk.content}</div>
            </div>
          ))}

          {/* 命中的高亮证据片段 */}
          <div>
            <Tag color="blue">证据片段</Tag>
            <Paragraph className="mt-3 whitespace-pre-wrap break-words rounded-xl border border-blue-200/70 bg-blue-500/5 p-4 leading-7">
              {selectedCitation.content}
            </Paragraph>
            <Text type="secondary" className="text-xs">
              此处仅展示本次回答返回的证据片段，不代表完整文档内容。
            </Text>
          </div>

          {/* 后续扩读内容 */}
          {nextChunks.map((chunk) => (
            <div
              key={chunk.chunk_id}
              className="rounded-xl border border-dashed border-slate-300/80 p-3 text-sm opacity-85"
            >
              <Text type="secondary" className="mb-1 block text-xs">
                下一段（#{chunk.chunk_index}）
              </Text>
              <div className="whitespace-pre-wrap break-words leading-6">{chunk.content}</div>
            </div>
          ))}
        </Space>
      ) : (
        <Empty description="当前回答没有可展示的引用" />
      )}
    </Drawer>
  );
}
