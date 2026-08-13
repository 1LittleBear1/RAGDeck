CREATE TABLE IF NOT EXISTS rag_model_provider (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  tenant_id BIGINT UNSIGNED NOT NULL,
  user_id BIGINT UNSIGNED NOT NULL,
  name VARCHAR(128) NOT NULL,
  provider VARCHAR(64) NOT NULL,
  base_url VARCHAR(512) NOT NULL,
  credential_ciphertext TEXT NOT NULL,
  key_mask VARCHAR(32) NOT NULL DEFAULT '',
  status VARCHAR(16) NOT NULL DEFAULT 'active',
  created_at DATETIME(3) NOT NULL,
  updated_at DATETIME(3) NOT NULL,
  KEY idx_model_provider_owner (tenant_id, user_id, status),
  UNIQUE KEY uk_model_provider_name (tenant_id, user_id, name)
);

CREATE TABLE IF NOT EXISTS rag_user_model (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  tenant_id BIGINT UNSIGNED NOT NULL,
  user_id BIGINT UNSIGNED NOT NULL,
  provider_id BIGINT UNSIGNED NOT NULL,
  type VARCHAR(24) NOT NULL,
  display_name VARCHAR(128) NOT NULL,
  model_id VARCHAR(255) NOT NULL,
  parameters_json TEXT NOT NULL,
  status VARCHAR(16) NOT NULL DEFAULT 'active',
  test_status VARCHAR(24) NOT NULL DEFAULT 'untested',
  last_tested_at DATETIME(3) NULL,
  created_at DATETIME(3) NOT NULL,
  updated_at DATETIME(3) NOT NULL,
  KEY idx_user_model_owner_type (tenant_id, user_id, type, status),
  KEY idx_user_model_provider (provider_id),
  UNIQUE KEY uk_user_model_name (tenant_id, user_id, type, display_name),
  CONSTRAINT fk_user_model_provider FOREIGN KEY (provider_id) REFERENCES rag_model_provider(id)
);

CREATE TABLE IF NOT EXISTS rag_model_binding (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  tenant_id BIGINT UNSIGNED NOT NULL,
  user_id BIGINT UNSIGNED NOT NULL,
  scene VARCHAR(64) NOT NULL,
  primary_model_id BIGINT UNSIGNED NOT NULL,
  fallback_model_id BIGINT UNSIGNED NULL,
  settings_json TEXT NOT NULL,
  created_at DATETIME(3) NOT NULL,
  updated_at DATETIME(3) NOT NULL,
  UNIQUE KEY uk_model_binding_scene (tenant_id, user_id, scene),
  KEY idx_binding_primary (primary_model_id),
  KEY idx_binding_fallback (fallback_model_id),
  CONSTRAINT fk_binding_primary_model FOREIGN KEY (primary_model_id) REFERENCES rag_user_model(id),
  CONSTRAINT fk_binding_fallback_model FOREIGN KEY (fallback_model_id) REFERENCES rag_user_model(id)
);
