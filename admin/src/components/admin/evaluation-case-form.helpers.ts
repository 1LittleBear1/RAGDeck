import type { CitationTarget, CreateEvalCasePayload } from '@/types/kb';

export type CitationTargetFormValue = {
  file_name?: string;
  document_id?: number;
  chunk_id?: string;
};

export type CreateCaseFormValues = {
  case_key: string;
  query: string;
  top_k: number;
  query_type?: string;
  tags_text?: string;
  kb_ids_text?: string;
  relevant_ids_text?: string;
  citation_targets?: CitationTargetFormValue[];
  citation_targets_json?: string;
  collection?: string;
  notes?: string;
};

export function parseStringList(raw?: string): string[] {
  if (!raw) {
    return [];
  }

  return raw
    .split(/[\r\n,]+/)
    .map((item) => item.trim())
    .filter(Boolean);
}

function parseNumericList(raw?: string): number[] {
  return parseStringList(raw).map((item) => {
    const value = Number(item);
    if (!Number.isInteger(value) || value <= 0) {
      throw new Error(`kb_ids 中包含非法值：${item}`);
    }
    return value;
  });
}

function normalizeCitationTarget(target: CitationTargetFormValue): CitationTarget | null {
  const fileName = target.file_name?.trim();
  const chunkId = target.chunk_id?.trim();
  const documentId = target.document_id;
  if (!fileName && !chunkId && documentId === undefined) {
    return null;
  }

  return {
    ...(fileName ? { file_name: fileName } : {}),
    ...(chunkId ? { chunk_id: chunkId } : {}),
    ...(documentId !== undefined ? { document_id: documentId } : {}),
  };
}

function parseCitationTargets(raw?: string): CitationTarget[] {
  if (!raw?.trim()) {
    return [];
  }

  let parsed: unknown;
  try {
    parsed = JSON.parse(raw);
  } catch {
    throw new Error('Citation Targets JSON 解析失败');
  }

  if (!Array.isArray(parsed)) {
    throw new Error('Citation Targets 必须是 JSON 数组');
  }

  return parsed.map((item, index) => {
    if (!item || typeof item !== 'object') {
      throw new Error(`Citation Targets[${index}] 不是对象`);
    }

    const target = item as Record<string, unknown>;
    if (
      target.document_id !== undefined &&
      (!Number.isInteger(Number(target.document_id)) || Number(target.document_id) < 0)
    ) {
      throw new Error(`Citation Targets[${index}].document_id 非法`);
    }
    if (target.chunk_id !== undefined && typeof target.chunk_id !== 'string') {
      throw new Error(`Citation Targets[${index}].chunk_id 必须是字符串`);
    }
    if (target.file_name !== undefined && typeof target.file_name !== 'string') {
      throw new Error(`Citation Targets[${index}].file_name 必须是字符串`);
    }

    return {
      ...(target.document_id !== undefined ? { document_id: Number(target.document_id) } : {}),
      ...(typeof target.chunk_id === 'string' ? { chunk_id: target.chunk_id.trim() } : {}),
      ...(typeof target.file_name === 'string' ? { file_name: target.file_name.trim() } : {}),
    };
  });
}

// 普通业务字段与高级 JSON 最终都收敛到冻结的 CreateEvalCasePayload 契约。
export function buildCreateEvalCasePayload(values: CreateCaseFormValues): CreateEvalCasePayload {
  const businessTargets = (values.citation_targets ?? [])
    .map(normalizeCitationTarget)
    .filter((target): target is CitationTarget => target !== null);

  return {
    case_key: values.case_key.trim(),
    query: values.query.trim(),
    top_k: values.top_k,
    relevant_ids: parseStringList(values.relevant_ids_text),
    citation_targets: [...businessTargets, ...parseCitationTargets(values.citation_targets_json)],
    query_type: values.query_type?.trim() || undefined,
    tags: parseStringList(values.tags_text),
    kb_ids: parseNumericList(values.kb_ids_text),
    collection: values.collection?.trim() || undefined,
    notes: values.notes?.trim() || undefined,
  };
}
