CREATE TABLE rag_chat_session (
  id VARCHAR(64) NOT NULL PRIMARY KEY,
  tenant_id BIGINT UNSIGNED NOT NULL,
  user_id BIGINT UNSIGNED NOT NULL,
  title VARCHAR(120) NOT NULL DEFAULT '新对话',
  kb_ids_json VARCHAR(512) NOT NULL DEFAULT '[]',
  strategy_profile VARCHAR(32) NOT NULL DEFAULT 'standard',
  message_count INT NOT NULL DEFAULT 0,
  last_message_at DATETIME(3) NULL,
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  KEY idx_tenant_user_updated (tenant_id, user_id, updated_at),
  KEY idx_tenant_user_created (tenant_id, user_id, created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE rag_chat_message (
  id VARCHAR(64) NOT NULL PRIMARY KEY,
  session_id VARCHAR(64) NOT NULL,
  tenant_id BIGINT UNSIGNED NOT NULL,
  user_id BIGINT UNSIGNED NOT NULL,
  seq INT NOT NULL,
  role VARCHAR(16) NOT NULL,
  content MEDIUMTEXT NOT NULL,
  status VARCHAR(32) NOT NULL DEFAULT 'grounded',
  request_id VARCHAR(64) NOT NULL DEFAULT '',
  strategy_profile VARCHAR(32) NOT NULL DEFAULT 'standard',
  citations_snapshot_json MEDIUMTEXT NULL,
  steps_snapshot_json MEDIUMTEXT NULL,
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  UNIQUE KEY uk_session_seq (session_id, seq),
  KEY idx_tenant_session_seq (tenant_id, session_id, seq),
  KEY idx_tenant_request (tenant_id, request_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE rag_kb_share (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  tenant_id BIGINT UNSIGNED NOT NULL,
  kb_id BIGINT UNSIGNED NOT NULL,
  created_by BIGINT UNSIGNED NOT NULL DEFAULT 0,
  token VARCHAR(128) NOT NULL,
  token_hash CHAR(64) NOT NULL,
  password_hash VARCHAR(128) NOT NULL DEFAULT '',
  expires_at DATETIME(3) NULL,
  daily_limit INT NOT NULL DEFAULT 50,
  status VARCHAR(16) NOT NULL DEFAULT 'active',
  revoked_at DATETIME(3) NULL,
  last_accessed_at DATETIME(3) NULL,
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  UNIQUE KEY uk_token_hash (token_hash),
  KEY idx_tenant_kb_status_created (tenant_id, kb_id, status, created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
