ALTER TABLE kb_eval_dataset ADD COLUMN purpose VARCHAR(32) NOT NULL DEFAULT 'regression';
CREATE INDEX idx_kb_eval_dataset_purpose ON kb_eval_dataset (tenant_id, purpose);
CREATE TABLE IF NOT EXISTS kb_eval_judge_result (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY, tenant_id BIGINT UNSIGNED NOT NULL,
  run_id VARCHAR(64) NOT NULL, case_id VARCHAR(128) NOT NULL, judge_version VARCHAR(128) NOT NULL,
  golden_dataset_id BIGINT UNSIGNED NOT NULL, golden_dataset_version INT NOT NULL,
  score DOUBLE NOT NULL DEFAULT 0, reason VARCHAR(2000), status VARCHAR(24) NOT NULL,
  fallback_metrics TEXT, manual_review_required BOOLEAN NOT NULL DEFAULT FALSE,
  error_message VARCHAR(1000), created_at DATETIME(3) NOT NULL,
  UNIQUE KEY uk_judge_result_scope (tenant_id, run_id, case_id, judge_version),
  KEY idx_judge_golden (tenant_id, golden_dataset_id, golden_dataset_version)
);
