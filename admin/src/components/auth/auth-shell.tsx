'use client';

import {
  ApiOutlined,
  DatabaseOutlined,
  FileSearchOutlined,
  MessageOutlined,
  SafetyCertificateOutlined,
} from '@ant-design/icons';
import { Layout, Space, Tag, Typography } from 'antd';
import { PhotoPageBackground } from '@/components/ui/photo-page-background';

const { Content } = Layout;
const { Paragraph, Text, Title } = Typography;

export function AuthShell({
  title,
  description,
  backgroundImageUrl,
  children,
}: {
  title: string;
  description: string;
  backgroundImageUrl?: string;
  children: React.ReactNode;
}) {
  const content = (
    <Content className="flex items-center justify-center px-4 py-6 sm:px-6 sm:py-10">
      <div className="auth-scene auth-scene--subject-safe grid w-full gap-6 md:grid-cols-[minmax(0,1fr)_minmax(380px,0.86fr)] lg:gap-8">
        <section
          aria-labelledby="ragdeck-brand-title"
          className="auth-brand-panel rounded-[24px] border border-slate-200/80 bg-white/70 p-6 shadow-[0_28px_100px_rgba(15,23,42,0.10)] backdrop-blur sm:p-8 lg:rounded-[32px] lg:p-10"
        >
          <Space direction="vertical" size={20} className="w-full">
            <div className="flex items-center gap-3">
              <div className="flex h-12 w-12 shrink-0 items-center justify-center rounded-2xl bg-sky-600 text-2xl text-white shadow-lg shadow-sky-200 sm:h-14 sm:w-14">
                <SafetyCertificateOutlined aria-hidden />
              </div>
              <div>
                <Text className="text-lg font-semibold tracking-tight text-slate-950">RAGDeck</Text>
                <div className="text-sm text-slate-500">知识资产工作台 · RetrievalOps</div>
              </div>
            </div>

            <div>
              <Title
                id="ragdeck-brand-title"
                level={1}
                className="!mb-3 !mt-1 !text-3xl sm:!text-4xl"
              >
                让企业知识从资料变成可信答案
              </Title>
              <Paragraph className="mb-0 max-w-xl text-base leading-7 text-slate-600">
                RAGDeck 把知识资产管理与 RetrievalOps
                放在同一条工作流中：建设知识库、提交资料入库、基于证据问答并核对引用，再把受控检索能力接入
                Agent。
              </Paragraph>
            </div>

            <div aria-label="登录后可用能力" className="grid gap-3 sm:grid-cols-2">
              <div className="rounded-2xl border border-sky-100 bg-sky-50/80 p-4">
                <DatabaseOutlined className="text-lg text-sky-600" aria-hidden />
                <Text className="ml-2 text-sm font-semibold text-slate-900">建库与入库</Text>
                <Paragraph className="mb-0 mt-2 text-sm leading-6 text-slate-600">
                  创建知识库、上传资料并跟踪解析和索引处理状态。
                </Paragraph>
              </div>
              <div className="rounded-2xl border border-emerald-100 bg-emerald-50/80 p-4">
                <MessageOutlined className="text-lg text-emerald-600" aria-hidden />
                <Text className="ml-2 text-sm font-semibold text-slate-900">问答与引用</Text>
                <Paragraph className="mb-0 mt-2 text-sm leading-6 text-slate-600">
                  基于已授权知识证据生成回答，并查看引用片段和检索 Trace。
                </Paragraph>
              </div>
              <div className="rounded-2xl border border-violet-100 bg-violet-50/80 p-4">
                <ApiOutlined className="text-lg text-violet-600" aria-hidden />
                <Text className="ml-2 text-sm font-semibold text-slate-900">Agent 接入</Text>
                <Paragraph className="mb-0 mt-2 text-sm leading-6 text-slate-600">
                  按知识库范围创建 API Key，生成配置并执行真实连通测试。
                </Paragraph>
              </div>
              <div className="rounded-2xl border border-amber-100 bg-amber-50/80 p-4">
                <FileSearchOutlined className="text-lg text-amber-600" aria-hidden />
                <Text className="ml-2 text-sm font-semibold text-slate-900">高级 RetrievalOps</Text>
                <Paragraph className="mb-0 mt-2 text-sm leading-6 text-slate-600">
                  保留检索调试、离线评测、质量观测、策略和治理能力。
                </Paragraph>
              </div>
            </div>

            <div className="flex flex-wrap gap-2" aria-label="产品能力标签">
              <Tag color="blue">知识资产</Tag>
              <Tag color="cyan">证据检索</Tag>
              <Tag color="green">引用可追溯</Tag>
              <Tag color="purple">Agent 接入</Tag>
            </div>
          </Space>
        </section>

        <section
          aria-labelledby="auth-form-title"
          className="auth-form-panel self-center rounded-[24px] border border-white/80 bg-white/92 p-6 shadow-[0_28px_100px_rgba(15,23,42,0.14)] backdrop-blur sm:p-8 lg:rounded-[32px] lg:p-10"
        >
          <div className="mb-7 sm:mb-8">
            <Title level={2} style={{ marginBottom: 8 }}>
              <span id="auth-form-title">{title}</span>
            </Title>
            <Paragraph type="secondary" style={{ marginBottom: 0 }}>
              {description}
            </Paragraph>
          </div>
          {children}
        </section>
      </div>
    </Content>
  );

  return (
    <Layout className="min-h-screen bg-[radial-gradient(circle_at_top,_rgba(14,165,233,0.12),_transparent_30%),linear-gradient(135deg,_#f8fbff_0%,_#eef5ff_48%,_#f4f7fb_100%)]">
      {backgroundImageUrl ? (
        <PhotoPageBackground
          cardOpacity={0.9}
          imageUrl={backgroundImageUrl}
          testId="login-photo-background"
          variant="auth"
          veilOpacity={0.18}
        >
          {content}
        </PhotoPageBackground>
      ) : (
        content
      )}
    </Layout>
  );
}
