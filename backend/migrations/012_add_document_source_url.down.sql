ALTER TABLE kb_document
  DROP INDEX idx_kb_document_kb_source_hash,
  DROP COLUMN source_url_hash,
  DROP COLUMN source_url,
  DROP COLUMN source_type;
