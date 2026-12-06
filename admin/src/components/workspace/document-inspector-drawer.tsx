'use client';

import { useEffect, useState } from 'react';
import { BookOutlined, FileTextOutlined, LeftOutlined, RightOutlined } from '@ant-design/icons';
import { Alert, Button, Drawer, Empty, Space, Spin, Tabs, Tag, Typography } from 'antd';
import {
  fetchDocumentChunkWindow,
  fetchDocumentOutline,
  isContractPendingError,
  type DocumentChunkWindowItem,
  type DocumentOutlineNode,
} from '@/services/knowledge-bases/extended-contracts';
import type { KBDocument } from '@/types/kb';

const { Paragraph, Text } = Typography;

export interface DocumentInspectorDrawerProps {
  open: boolean;
  document: KBDocument | null;
  onClose: () => void;
}

function renderOutlineTree(nodes: DocumentOutlineNode[], depth = 0): React.ReactNode {
  return (
    <ul className={depth === 0 ? 'list-none space-y-1.5 pl-0' : 'mt-1 list-none space-y-1 pl-4'}>
      {nodes.map((node) => (
        <li key={node.id} className="text-sm">
          <div className="flex items-center justify-between gap-2 rounded-lg px-2.5 py-1.5 hover:bg-slate-500/10">
            <span className="truncate font-medium">{node.title}</span>
            <Space size={6}>
              {node.page_number ? (
                <Tag className="m-0 text-[11px]">第 {node.page_number} 页</Tag>
              ) : null}
              {node.chunk_index !== undefined ? (
                <Text type="secondary" className="text-xs">
                  段 #{node.chunk_index + 1}
                </Text>
              ) : null}
            </Space>
          </div>
          {node.children && node.children.length > 0
            ? renderOutlineTree(node.children, depth + 1)
            : null}
        </li>
      ))}
    </ul>
  );
}

/**
 * 文档透视抽屉：
 * 点击资料库中的任一文档后从右侧滑出，支持查看文档章节目录树与整理后的段落预览。
 */
export function DocumentInspectorDrawer({ open, document, onClose }: DocumentInspectorDrawerProps) {
  const [outlineLoading, setOutlineLoading] = useState(false);
  const [outlineNodes, setOutlineNodes] = useState<DocumentOutlineNode[]>([]);
  const [outlineNotice, setOutlineNotice] = useState<string | null>(null);

  const [chunksLoading, setChunksLoading] = useState(false);
  const [chunks, setChunks] = useState<DocumentChunkWindowItem[]>([]);
  const [chunksNotice, setChunksNotice] = useState<string | null>(null);
  const [chunkOffset, setChunkOffset] = useState(0);

  useEffect(() => {
    if (!open || !document) {
      return;
    }

    let cancelled = false;
    setChunkOffset(0);
    setOutlineNotice(null);
    setChunksNotice(null);

    const loadOutline = async () => {
      setOutlineLoading(true);
      try {
        const res = await fetchDocumentOutline(document.id);
        if (!cancelled) {
          setOutlineNodes(res.sections ?? []);
          if (!res.sections || res.sections.length === 0) {
            setOutlineNotice('当前文档暂无可展示的章节目录。');
          }
        }
      } catch (error) {
        if (!cancelled) {
          setOutlineNodes([]);
          setOutlineNotice(
            isContractPendingError(error)
              ? '后端文档目录接口尚未开启（GET /api/admin/kb/docs/:id/outline），上线后将自动展示章节树。'
              : '加载文档目录失败，请稍后重试。'
          );
        }
      } finally {
        if (!cancelled) {
          setOutlineLoading(false);
        }
      }
    };

    void loadOutline();

    return () => {
      cancelled = true;
    };
  }, [document, open]);

  useEffect(() => {
    if (!open || !document) {
      return;
    }

    let cancelled = false;
    const loadChunks = async () => {
      setChunksLoading(true);
      setChunksNotice(null);
      try {
        const res = await fetchDocumentChunkWindow({
          docId: document.id,
          chunkIndex: chunkOffset,
          before: 0,
          after: 4,
        });
        if (!cancelled) {
          setChunks(res.chunks ?? []);
          if (!res.chunks || res.chunks.length === 0) {
            setChunksNotice('当前范围内没有可预览的段落内容。');
          }
        }
      } catch (error) {
        if (!cancelled) {
          setChunks([]);
          setChunksNotice(
            isContractPendingError(error)
              ? '后端段落预览接口尚未开启（GET /api/admin/kb/docs/:id/chunks/window），上线后将自动展示切分段落。'
              : '加载段落内容失败，请稍后重试。'
          );
        }
      } finally {
        if (!cancelled) {
          setChunksLoading(false);
        }
      }
    };

    void loadChunks();

    return () => {
      cancelled = true;
    };
  }, [chunkOffset, document, open]);

  return (
    <Drawer
      destroyOnHidden
      open={open}
      placement="right"
      title={document ? `文档透视 · ${document.file_name}` : '文档透视'}
      width={560}
      onClose={onClose}
    >
      {document ? (
        <Space direction="vertical" size={16} className="w-full">
          <div className="flex flex-wrap items-center gap-2 text-xs">
            <Tag color="blue">{document.file_type.toUpperCase()}</Tag>
            <Tag>段落数：{document.chunk_count}</Tag>
            <Text type="secondary">文档 #{document.id}</Text>
          </div>

          <Tabs
            items={[
              {
                key: 'outline',
                label: (
                  <Space size={6}>
                    <BookOutlined />
                    <span>章节目录</span>
                  </Space>
                ),
                children: outlineLoading ? (
                  <div className="py-10 text-center">
                    <Spin tip="正在读取文档目录…" />
                  </div>
                ) : outlineNotice ? (
                  <Alert showIcon type="info" message={outlineNotice} />
                ) : outlineNodes.length > 0 ? (
                  renderOutlineTree(outlineNodes)
                ) : (
                  <Empty description="暂无章节目录" image={Empty.PRESENTED_IMAGE_SIMPLE} />
                ),
              },
              {
                key: 'chunks',
                label: (
                  <Space size={6}>
                    <FileTextOutlined />
                    <span>段落预览</span>
                  </Space>
                ),
                children: (
                  <Space direction="vertical" size={12} className="w-full">
                    {chunksLoading ? (
                      <div className="py-10 text-center">
                        <Spin tip="正在加载整理后的段落…" />
                      </div>
                    ) : chunksNotice ? (
                      <Alert showIcon type="info" message={chunksNotice} />
                    ) : (
                      <>
                        {chunks.map((chunk) => (
                          <div
                            key={chunk.chunk_id}
                            className="rounded-xl border border-slate-200/70 p-3.5"
                          >
                            <div className="mb-1.5 flex items-center justify-between gap-2 text-xs">
                              <Tag color="geekblue" className="m-0">
                                段落 #{chunk.chunk_index + 1}
                              </Tag>
                              {chunk.section_title ? (
                                <Text type="secondary" className="truncate">
                                  {chunk.section_title}
                                </Text>
                              ) : null}
                            </div>
                            <Paragraph className="mb-0 whitespace-pre-wrap break-words text-sm leading-6">
                              {chunk.content}
                            </Paragraph>
                          </div>
                        ))}

                        <div className="flex items-center justify-between pt-1">
                          <Button
                            disabled={chunkOffset === 0}
                            icon={<LeftOutlined />}
                            size="small"
                            onClick={() => setChunkOffset((prev) => Math.max(0, prev - 5))}
                          >
                            上一组段落
                          </Button>
                          <Button
                            disabled={chunks.length < 5}
                            icon={<RightOutlined />}
                            size="small"
                            onClick={() => setChunkOffset((prev) => prev + 5)}
                          >
                            下一组段落
                          </Button>
                        </div>
                      </>
                    )}
                  </Space>
                ),
              },
            ]}
          />
        </Space>
      ) : null}
    </Drawer>
  );
}
