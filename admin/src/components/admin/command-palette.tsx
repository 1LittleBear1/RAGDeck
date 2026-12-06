'use client';

import { useEffect, useMemo, useState } from 'react';
import {
  ApiOutlined,
  BgColorsOutlined,
  DatabaseOutlined,
  ExperimentOutlined,
  EyeOutlined,
  FolderOpenOutlined,
  MessageOutlined,
  SearchOutlined,
  SettingOutlined,
  SwapOutlined,
} from '@ant-design/icons';
import { Empty, Input, Modal, Tag, Typography } from 'antd';
import type { KnowledgeBase } from '@/types/kb';
import type { ProductMode } from '@/services/workspace/mode-store';
import type { ThemeMode } from '@/types/theme';

const { Text } = Typography;

type CommandEntry = {
  id: string;
  group: '常用页面' | '我的资料库' | '主题与快捷操作' | '专业控制台';
  title: string;
  subtitle?: string;
  keywords: string;
  icon: React.ReactNode;
  action: () => void;
};

export interface CommandPaletteProps {
  open: boolean;
  onClose: () => void;
  bases: KnowledgeBase[];
  currentMode: ProductMode;
  isPhotoActive: boolean;
  onNavigate: (href: string, targetMode?: ProductMode) => void;
  onSwitchMode: (mode: ProductMode) => void;
  onSelectThemeMode: (mode: ThemeMode) => void;
  onToggleZenPeek: () => void;
}

/**
 * 全局快捷搜索与命令面板（快捷键 Cmd/Ctrl + K）：
 * 替代冗杂的顶栏下拉框，支持秒跳页面、直达资料库与一键切换主题。
 */
export function CommandPalette({
  open,
  onClose,
  bases,
  currentMode,
  isPhotoActive,
  onNavigate,
  onSwitchMode,
  onSelectThemeMode,
  onToggleZenPeek,
}: CommandPaletteProps) {
  const [query, setQuery] = useState('');

  useEffect(() => {
    if (!open) {
      setQuery('');
    }
  }, [open]);

  const entries = useMemo<CommandEntry[]>(() => {
    const corePages: CommandEntry[] = [
      {
        id: 'nav-chat',
        group: '常用页面',
        title: '对话问答',
        subtitle: '基于已选资料库直接提问并核对原文出处',
        keywords: 'chat 问答 对话 提问',
        icon: <MessageOutlined />,
        action: () => onNavigate('/chat', 'workspace'),
      },
      {
        id: 'nav-kb',
        group: '常用页面',
        title: '我的资料库',
        subtitle: '管理文档资料、查看解析状态',
        keywords: 'kb library 资料库 知识库 上传 文档',
        icon: <FolderOpenOutlined />,
        action: () => onNavigate('/knowledge-bases', 'workspace'),
      },
      {
        id: 'nav-connect',
        group: '常用页面',
        title: '连接外部 AI',
        subtitle: '生成 MCP 与 API 配置，接入 Cursor / Claude',
        keywords: 'mcp api cursor claude 连接 外部 接入',
        icon: <ApiOutlined />,
        action: () => onNavigate('/integrations', 'workspace'),
      },
      {
        id: 'nav-settings',
        group: '常用页面',
        title: '模型与偏好',
        subtitle: '配置对话模型、资料理解模型与排序模型',
        keywords: 'model settings 模型 偏好 密钥 key',
        icon: <SettingOutlined />,
        action: () => onNavigate('/model-settings', 'workspace'),
      },
    ];

    const kbEntries: CommandEntry[] = bases.slice(0, 8).map((base) => ({
      id: `kb-${base.id}`,
      group: '我的资料库',
      title: base.name,
      subtitle: base.description || '打开资料库详情',
      keywords: `资料库 知识库 ${base.name} ${base.description ?? ''}`,
      icon: <DatabaseOutlined />,
      action: () => onNavigate(`/knowledge-bases/${base.id}`, 'workspace'),
    }));

    const quickActions: CommandEntry[] = [
      {
        id: 'action-switch-mode',
        group: '主题与快捷操作',
        title: currentMode === 'workspace' ? '切换到专业控制台' : '切回日常使用模式',
        subtitle:
          currentMode === 'workspace'
            ? '进入检索实验室、链路追踪与系统排障'
            : '回到简洁的四个日常核心入口',
        keywords: 'mode 模式 切换 专业 日常 控制台',
        icon: <SwapOutlined />,
        action: () => onSwitchMode(currentMode === 'workspace' ? 'advanced' : 'workspace'),
      },
      {
        id: 'theme-photo',
        group: '主题与快捷操作',
        title: '切换主题：个人写真',
        subtitle: '全屏柔焦铺底与自动明暗玻璃态',
        keywords: 'theme photo 写真 主题 背景',
        icon: <BgColorsOutlined />,
        action: () => onSelectThemeMode('photo'),
      },
      {
        id: 'theme-light',
        group: '主题与快捷操作',
        title: '切换主题：纯净白（学习模式）',
        subtitle: '极简纯白画布，专注长文阅读',
        keywords: 'theme light 纯净白 学习 极简 亮色',
        icon: <BgColorsOutlined />,
        action: () => onSelectThemeMode('light'),
      },
      {
        id: 'theme-dark',
        group: '主题与快捷操作',
        title: '切换主题：极客暗夜',
        subtitle: '深石板灰底色，夜间护眼',
        keywords: 'theme dark 暗夜 深色 夜间',
        icon: <BgColorsOutlined />,
        action: () => onSelectThemeMode('dark'),
      },
      {
        id: 'theme-aurora',
        group: '主题与快捷操作',
        title: '切换主题：柔光渐变',
        subtitle: '低饱和弥散光晕渐变',
        keywords: 'theme aurora 柔光 渐变',
        icon: <BgColorsOutlined />,
        action: () => onSelectThemeMode('aurora'),
      },
      ...(isPhotoActive
        ? [
            {
              id: 'action-zen-peek',
              group: '主题与快捷操作' as const,
              title: '开启赏图模式（Alt+H）',
              subtitle: '隐藏前景卡片，清晰欣赏原图',
              keywords: 'zen peek 赏图 原图 隐藏',
              icon: <EyeOutlined />,
              action: onToggleZenPeek,
            },
          ]
        : []),
    ];

    const advancedPages: CommandEntry[] = [
      {
        id: 'adv-retrieval',
        group: '专业控制台',
        title: '检索实验室',
        subtitle: '对比不同召回策略与重排分数',
        keywords: 'retrieval lab 检索 实验室 调优',
        icon: <ExperimentOutlined />,
        action: () => onNavigate('/retrieval-lab', 'advanced'),
      },
      {
        id: 'adv-trace',
        group: '专业控制台',
        title: '检索链路日志',
        subtitle: '排查没搜到或排序靠后的原因',
        keywords: 'trace log 链路 日志 追踪 诊断',
        icon: <ExperimentOutlined />,
        action: () => onNavigate('/trace-logs/retrieval', 'advanced'),
      },
      {
        id: 'adv-vector',
        group: '专业控制台',
        title: '入库队列与向量索引',
        subtitle: '查看向量库与入库任务队列状态',
        keywords: 'vector milvus 队列 索引 向量',
        icon: <DatabaseOutlined />,
        action: () => onNavigate('/vector-ops', 'advanced'),
      },
    ];

    return [...corePages, ...kbEntries, ...quickActions, ...advancedPages];
  }, [
    bases,
    currentMode,
    isPhotoActive,
    onNavigate,
    onSelectThemeMode,
    onSwitchMode,
    onToggleZenPeek,
  ]);

  const filtered = useMemo(() => {
    const keyword = query.trim().toLowerCase();
    if (!keyword) {
      return entries;
    }
    return entries.filter(
      (item) =>
        item.title.toLowerCase().includes(keyword) ||
        (item.subtitle?.toLowerCase().includes(keyword) ?? false) ||
        item.keywords.toLowerCase().includes(keyword)
    );
  }, [entries, query]);

  const grouped = useMemo(() => {
    const map = new Map<CommandEntry['group'], CommandEntry[]>();
    for (const entry of filtered) {
      const list = map.get(entry.group) ?? [];
      list.push(entry);
      map.set(entry.group, list);
    }
    return Array.from(map.entries());
  }, [filtered]);

  return (
    <Modal
      aria-label="快捷搜索与命令"
      closable={false}
      destroyOnClose
      footer={null}
      open={open}
      styles={{ body: { padding: 14 } }}
      width={560}
      onCancel={onClose}
    >
      <div className="space-y-3">
        <Input
          autoFocus
          allowClear
          aria-label="搜索页面、资料库或快捷操作"
          placeholder="搜索页面、资料库、主题或操作…"
          prefix={<SearchOutlined className="opacity-60" />}
          size="large"
          value={query}
          onChange={(event) => setQuery(event.target.value)}
        />

        <div className="max-h-[380px] space-y-3 overflow-y-auto pr-1">
          {grouped.length === 0 ? (
            <Empty description="没有找到匹配的页面或操作" image={Empty.PRESENTED_IMAGE_SIMPLE} />
          ) : (
            grouped.map(([groupName, groupItems]) => (
              <div key={groupName} className="space-y-1">
                <div className="px-2 text-xs font-medium opacity-60">{groupName}</div>
                {groupItems.map((item) => (
                  <button
                    key={item.id}
                    type="button"
                    className="flex w-full items-center justify-between gap-3 rounded-xl px-3 py-2.5 text-left transition-colors hover:bg-blue-500/10"
                    onClick={() => {
                      onClose();
                      item.action();
                    }}
                  >
                    <span className="flex min-w-0 items-center gap-3">
                      <span className="text-base opacity-80">{item.icon}</span>
                      <span className="min-w-0">
                        <span className="block truncate text-sm font-medium">{item.title}</span>
                        {item.subtitle ? (
                          <Text type="secondary" className="block truncate text-xs">
                            {item.subtitle}
                          </Text>
                        ) : null}
                      </span>
                    </span>
                    <Tag className="m-0 shrink-0 text-[11px]">{groupName}</Tag>
                  </button>
                ))}
              </div>
            ))
          )}
        </div>
      </div>
    </Modal>
  );
}
