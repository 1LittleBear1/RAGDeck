import { ChatPage } from '@/components/knowledge/chat-page';

interface ChatRoutePageProps {
  searchParams?: {
    kb_id?: string | string[];
  };
}

export default function ChatRoutePage({ searchParams }: ChatRoutePageProps) {
  const initialKnowledgeBaseId = parseKnowledgeBaseID(searchParams?.kb_id);
  return <ChatPage initialKnowledgeBaseId={initialKnowledgeBaseId} />;
}

function parseKnowledgeBaseID(value?: string | string[]): number | undefined {
  const rawValue = Array.isArray(value) ? value[0] : value;
  if (!rawValue) {
    return undefined;
  }
  const parsed = Number(rawValue);
  return Number.isSafeInteger(parsed) && parsed > 0 ? parsed : undefined;
}
