ALTER TABLE kb_document_outline_node
    DROP INDEX idx_kb_ver_summary_status,
    DROP COLUMN summary_updated_at,
    DROP COLUMN summary_error,
    DROP COLUMN section_hash,
    DROP COLUMN summary_status;
