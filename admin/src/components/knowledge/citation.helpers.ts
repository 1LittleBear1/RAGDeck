import type { Citation } from '@/types/chat';

export type ChatCitation = Citation;

export interface NumberedChatCitation extends ChatCitation {
  number: number;
}

export type CitationTextSegment =
  { kind: 'text'; value: string } | { kind: 'citation'; value: string; number: number };

export function getCitationIdentity(citation: ChatCitation): string {
  return `${citation.document_id}:${citation.chunk_id}`;
}

export function numberChatCitations(citations: ChatCitation[]): NumberedChatCitation[] {
  const seen = new Set<string>();
  const result: NumberedChatCitation[] = [];

  for (const citation of citations) {
    const identity = getCitationIdentity(citation);
    if (seen.has(identity)) {
      continue;
    }

    seen.add(identity);
    result.push({ ...citation, number: result.length + 1 });
  }

  return result;
}

export function splitCitationText(text: string): CitationTextSegment[] {
  const segments: CitationTextSegment[] = [];
  const citationPattern = /\[(\d+)\]/g;
  let cursor = 0;
  let match = citationPattern.exec(text);

  while (match) {
    const index = match.index;
    if (index > cursor) {
      segments.push({ kind: 'text', value: text.slice(cursor, index) });
    }

    const rawNumber = match[1];
    const number = Number(rawNumber);
    segments.push({ kind: 'citation', value: match[0], number });
    cursor = index + match[0].length;
    match = citationPattern.exec(text);
  }

  if (cursor < text.length) {
    segments.push({ kind: 'text', value: text.slice(cursor) });
  }

  return segments;
}
