ALTER TABLE kb_document_outline_node
    ADD COLUMN summary_status VARCHAR(16) NOT NULL DEFAULT 'pending',
    ADD COLUMN section_hash VARCHAR(64) NOT NULL DEFAULT '',
    ADD COLUMN summary_error VARCHAR(255) NOT NULL DEFAULT '',
    ADD COLUMN summary_updated_at DATETIME(3) NULL,
    ADD KEY idx_kb_ver_summary_status (kb_id, document_id, version, summary_status);
