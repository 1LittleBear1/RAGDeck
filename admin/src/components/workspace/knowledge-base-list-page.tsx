'use client';

import { PlusOutlined, SearchOutlined } from '@ant-design/icons';
import { Button, Input, Select, Space, Typography } from 'antd';
import { useMemo, useState } from 'react';

import { PageState } from '@/components/ui/page-state';
import type { ActionableError, PageStatus } from '@/types/workspace';

import { KnowledgeBaseCard } from './knowledge-base-card';
import {
  filterAndSortKnowledgeBases,
  isKnowledgeBaseAvailability,
  knowledgeBaseAvailabilityOptions,
  type KnowledgeBaseAvailabilityFilter,
  type WorkspaceKnowledgeBaseItem,
} from './knowledge-base.helpers';

const { Paragraph, Title } = Typography;

export interface KnowledgeBaseListPageProps {
  status: PageStatus;
  items: readonly WorkspaceKnowledgeBaseItem[];
  chatAvailable: boolean;
  error?: ActionableError;
  deletingKnowledgeBaseId?: number;
  canCreate?: boolean;
  canDelete?: boolean;
  onRetry?: () => void;
  onCreate?: () => void;
  onPrimaryAction?: (knowledgeBaseId: number) => void;
  onOpen?: (knowledgeBaseId: number) => void;
  onShare?: (knowledgeBaseId: number) => void;
  onDelete?: (knowledgeBaseId: number) => void;
}

/** 「我的资料库」列表页，支持名称搜索、状态筛选、直达提问、分享与接入外部 AI。 */
export function KnowledgeBaseListPage({
  status,
  items,
  chatAvailable,
  error,
  deletingKnowledgeBaseId,
  canCreate = true,
  canDelete = true,
  onRetry,
  onCreate,
  onPrimaryAction,
  onOpen,
  onShare,
  onDelete,
}: KnowledgeBaseListPageProps) {
  const [search, setSearch] = useState('');
  const [availability, setAvailability] = useState<KnowledgeBaseAvailabilityFilter>('all');
  const visibleItems = useMemo(
    () => filterAndSortKnowledgeBases(items, search, availability),
    [availability, items, search]
  );
  const hasFilters = search.trim().length > 0 || availability !== 'all';

  const createButton = (
    <Button
      aria-label="创建知识库"
      disabled={!canCreate}
      icon={<PlusOutlined />}
      onClick={onCreate}
      title={canCreate ? undefined : '当前角色无权创建资料库'}
      type="primary"
    >
      新建资料库
    </Button>
  );

  const content =
    items.length === 0 ? (
      <PageState
        action={createButton}
        description="新建资料库后，拖入文档或粘贴网页链接即可开始问答。"
        status="empty"
        title="还没有知识库"
      />
    ) : visibleItems.length === 0 ? (
      <PageState
        action={
          <Button
            onClick={() => {
              setSearch('');
              setAvailability('all');
            }}
          >
            清除筛选
          </Button>
        }
        description="换个关键词或状态条件试试。"
        status="empty"
        title="没有匹配的资料库"
      />
    ) : (
      <div className="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
        {visibleItems.map((item) => (
          <KnowledgeBaseCard
            canDelete={canDelete}
            chatAvailable={chatAvailable}
            deleting={deletingKnowledgeBaseId === item.knowledgeBase.id}
            item={item}
            key={item.knowledgeBase.id}
            onDelete={onDelete}
            onOpen={onOpen}
            onPrimaryAction={onPrimaryAction}
            onShare={onShare}
          />
        ))}
      </div>
    );

  return (
    <main className="mx-auto w-full max-w-7xl space-y-5">
      <header className="workspace-glass workspace-glass--light flex flex-wrap items-center justify-between gap-4 rounded-2xl px-5 py-4">
        <div>
          <Title className="!mb-1" level={3}>
            我的资料库
          </Title>
          <Paragraph type="secondary" className="!mb-0 text-sm">
            集中整理你的文档和网页资料，随时用来对话问答、分享给朋友或接入外部 AI。
          </Paragraph>
        </div>
        {createButton}
      </header>

      {items.length > 0 ? (
        <Space className="w-full" direction="vertical" size={8}>
          <div className="flex flex-col gap-3 sm:flex-row">
            <Input
              allowClear
              aria-label="按名称搜索知识库"
              className="sm:max-w-sm"
              onChange={(event) => setSearch(event.target.value)}
              placeholder="搜索资料库名称"
              prefix={<SearchOutlined />}
              value={search}
            />
            <Select
              aria-label="按可用状态筛选知识库"
              className="w-full sm:w-44"
              onChange={(value: string) => {
                if (isKnowledgeBaseAvailability(value)) {
                  setAvailability(value);
                }
              }}
              options={[...knowledgeBaseAvailabilityOptions]}
              value={availability}
            />
          </div>
          <Paragraph type="secondary" className="!mb-0 text-xs">
            {hasFilters
              ? `共找到 ${visibleItems.length} 个资料库`
              : `共 ${items.length} 个资料库，按最近更新时间排序`}
          </Paragraph>
        </Space>
      ) : null}

      <PageState
        error={error}
        loadingRows={9}
        onErrorAction={onRetry}
        status={status === 'empty' ? 'initial' : status}
        title={status === 'loading' ? '正在加载知识库' : undefined}
      >
        {content}
      </PageState>
    </main>
  );
}
