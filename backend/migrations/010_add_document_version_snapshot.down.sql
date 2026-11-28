DROP TABLE kb_document_chunk_snapshot;
DROP TABLE kb_document_version;
ALTER TABLE kb_ingest_job DROP INDEX idx_kb_ingest_job_status_lease, DROP COLUMN lease_until, DROP COLUMN snapshot_version;
ALTER TABLE kb_document DROP INDEX idx_kb_document_kb_filename, DROP COLUMN latest_version, DROP COLUMN active_version;
