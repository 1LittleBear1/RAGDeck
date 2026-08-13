CREATE TABLE IF NOT EXISTS agent_diagnosis_snapshot (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  tenant_id BIGINT UNSIGNED NOT NULL,
  user_id BIGINT UNSIGNED NOT NULL,
  kb_id BIGINT UNSIGNED NOT NULL,
  request_id VARCHAR(64) NOT NULL,
  question TEXT NOT NULL,
  reliability VARCHAR(32) NOT NULL,
  snapshot_version VARCHAR(32) NOT NULL,
  snapshot_json LONGTEXT NOT NULL,
  created_at DATETIME(3) NOT NULL,
  KEY idx_agent_diagnosis_snapshot_owner (tenant_id, user_id),
  KEY idx_agent_diagnosis_snapshot_kb (kb_id),
  KEY idx_agent_diagnosis_snapshot_request (request_id),
  KEY idx_agent_diagnosis_snapshot_reliability (reliability),
  KEY idx_agent_diagnosis_snapshot_created (created_at)
);
