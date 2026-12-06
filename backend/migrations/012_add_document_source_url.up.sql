ALTER TABLE kb_document
  ADD COLUMN source_type VARCHAR(32) NOT NULL DEFAULT 'upload',
  ADD COLUMN source_url VARCHAR(2048) NOT NULL DEFAULT '',
  ADD COLUMN source_url_hash CHAR(64) NOT NULL DEFAULT '',
  ADD INDEX idx_kb_document_kb_source_hash (kb_id, source_url_hash, deleted);
