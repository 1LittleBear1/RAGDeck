ALTER TABLE kb_document
  ADD COLUMN active_version INT UNSIGNED NOT NULL DEFAULT 0,
  ADD COLUMN latest_version INT UNSIGNED NOT NULL DEFAULT 0,
  ADD INDEX idx_kb_document_kb_filename (kb_id,file_name,deleted);

ALTER TABLE kb_ingest_job
  ADD COLUMN snapshot_version INT UNSIGNED NOT NULL DEFAULT 0,
  ADD COLUMN lease_until DATETIME(3) NULL,
  ADD INDEX idx_kb_ingest_job_status_lease (status,lease_until);

CREATE TABLE kb_document_version (
  id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  tenant_id BIGINT UNSIGNED NOT NULL, kb_id BIGINT UNSIGNED NOT NULL,
  document_id BIGINT UNSIGNED NOT NULL, version INT UNSIGNED NOT NULL, job_id BIGINT UNSIGNED NOT NULL,
  file_name VARCHAR(255) NOT NULL, file_type VARCHAR(50) NOT NULL,
  file_hash VARCHAR(64) NOT NULL, file_size BIGINT NOT NULL, storage_path VARCHAR(500) NOT NULL,
  status VARCHAR(20) NOT NULL, chunk_count INT NOT NULL DEFAULT 0,
  reused_chunk_count INT NOT NULL DEFAULT 0, added_chunk_count INT NOT NULL DEFAULT 0, deleted_chunk_count INT NOT NULL DEFAULT 0,
  error_msg TEXT, activated_at DATETIME(3), created_at DATETIME(3), updated_at DATETIME(3),
  UNIQUE KEY uk_doc_version(document_id,version)
) ENGINE=InnoDB;

CREATE TABLE kb_document_chunk_snapshot (
  id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  tenant_id BIGINT UNSIGNED NOT NULL, kb_id BIGINT UNSIGNED NOT NULL,
  document_id BIGINT UNSIGNED NOT NULL, version INT UNSIGNED NOT NULL, chunk_index INT NOT NULL,
  chunk_id VARCHAR(255) NOT NULL, milvus_id VARCHAR(255) NOT NULL, content_hash VARCHAR(64) NOT NULL, embedding_hash VARCHAR(64) NOT NULL,
  content_type VARCHAR(64), section_path TEXT, page_number INT, token_count INT, content MEDIUMTEXT, created_at DATETIME(3),
  UNIQUE KEY uk_doc_ver_chunk_idx(document_id,version,chunk_index),
  KEY idx_doc_ver_emb_hash(document_id,version,embedding_hash),
  KEY idx_doc_ver_milvus(document_id,milvus_id)
) ENGINE=InnoDB;
