import { IntegrationWizard } from '@/components/integrations/integration-wizard';

interface IntegrationsRoutePageProps {
  searchParams?: {
    kb_id?: string | string[];
  };
}

function parseKnowledgeBaseID(value?: string | string[]): number | undefined {
  const raw = Array.isArray(value) ? value[0] : value;
  if (!raw) {
    return undefined;
  }
  const parsed = Number(raw);
  return Number.isSafeInteger(parsed) && parsed > 0 ? parsed : undefined;
}

/** 连接外部 AI 页面入口（支持通过 ?kb_id= 预选资料库）。 */
export default function IntegrationsRoutePage({ searchParams }: IntegrationsRoutePageProps) {
  return <IntegrationWizard initialKnowledgeBaseId={parseKnowledgeBaseID(searchParams?.kb_id)} />;
}
