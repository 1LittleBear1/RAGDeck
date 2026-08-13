CREATE TABLE IF NOT EXISTS kb_release_request (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  tenant_id BIGINT UNSIGNED NOT NULL, release_key VARCHAR(64) NOT NULL,
  dataset_id BIGINT UNSIGNED NOT NULL, dataset_version VARCHAR(64) NOT NULL,
  eval_run_id VARCHAR(64) NOT NULL, baseline_version VARCHAR(128) NOT NULL,
  candidate_version VARCHAR(128) NOT NULL, risk_level VARCHAR(16) NOT NULL,
  offline_gate_passed BOOLEAN NOT NULL DEFAULT FALSE, status VARCHAR(24) NOT NULL,
  created_by BIGINT UNSIGNED NOT NULL, created_at DATETIME(3) NOT NULL, updated_at DATETIME(3) NOT NULL,
  UNIQUE KEY uk_release_tenant_key (tenant_id, release_key), KEY idx_release_tenant_status (tenant_id, status)
);
CREATE TABLE IF NOT EXISTS kb_release_operation (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY, tenant_id BIGINT UNSIGNED NOT NULL,
  release_id BIGINT UNSIGNED NOT NULL, from_status VARCHAR(24), to_status VARCHAR(24) NOT NULL,
  reason VARCHAR(1000) NOT NULL, operator_id BIGINT UNSIGNED NOT NULL, target_version VARCHAR(128),
  created_at DATETIME(3) NOT NULL, KEY idx_release_operation (tenant_id, release_id, created_at)
);
CREATE TABLE IF NOT EXISTS kb_release_observation (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY, tenant_id BIGINT UNSIGNED NOT NULL,
  release_id BIGINT UNSIGNED NOT NULL, sample_size INT NOT NULL, quality_delta DOUBLE NOT NULL DEFAULT 0,
  error_rate_delta DOUBLE NOT NULL DEFAULT 0, p95_latency_delta DOUBLE NOT NULL DEFAULT 0,
  feedback_count INT NOT NULL DEFAULT 0, healthy BOOLEAN NOT NULL, observed_at DATETIME(3) NOT NULL,
  KEY idx_release_observation (tenant_id, release_id, observed_at)
);
