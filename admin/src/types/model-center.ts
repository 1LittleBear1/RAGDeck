export type ModelType = 'llm' | 'embedding' | 'rerank';

export interface ModelProviderConnection {
  id: number;
  name: string;
  provider: string;
  base_url: string;
  key_mask: string;
  status: string;
}

export interface UserModelItem {
  id: number;
  provider_id: number;
  type: ModelType;
  display_name: string;
  model_id: string;
  parameters: Record<string, unknown>;
  status: string;
  test_status: string;
  provider?: ModelProviderConnection;
}

export interface ModelBinding {
  id: number;
  scene:
    | 'knowledge_answer'
    | 'query_rewrite'
    | 'pi_agent_diagnosis'
    | 'knowledge_embedding'
    | 'knowledge_rerank';
  primary_model_id: number;
  fallback_model_id?: number | null;
}
