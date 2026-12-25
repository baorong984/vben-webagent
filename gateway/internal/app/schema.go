package app

// DDL for the gateway platform tables. SQLite is the zero-dependency default for
// local/open-source development; MySQL 8 is the deployment backend.
//
// Timestamps are stored as UTC strings in "YYYY-MM-DD HH:MM:SS" form on both
// drivers; the MySQL DSN is opened with parseTime=false so DATETIME scans into
// string identically.

var sqliteSchema = []string{
	`CREATE TABLE IF NOT EXISTS roles (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		code TEXT NOT NULL UNIQUE,
		name TEXT NOT NULL,
		permissions TEXT NOT NULL DEFAULT '[]'
	)`,
	`CREATE TABLE IF NOT EXISTS departments (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		parent_id INTEGER NOT NULL DEFAULT 0,
		name TEXT NOT NULL,
		code TEXT NOT NULL UNIQUE,
		leader TEXT NOT NULL DEFAULT '',
		phone TEXT NOT NULL DEFAULT '',
		sort INTEGER NOT NULL DEFAULT 0,
		status INTEGER NOT NULL DEFAULT 1,
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS users (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		username TEXT NOT NULL UNIQUE,
		password_hash TEXT NOT NULL,
		real_name TEXT NOT NULL DEFAULT '',
		role_id INTEGER NOT NULL,
		dept_id INTEGER NOT NULL DEFAULT 0,
		status INTEGER NOT NULL DEFAULT 1,
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS menus (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		parent_id INTEGER NOT NULL DEFAULT 0,
		name TEXT NOT NULL UNIQUE,
		title TEXT NOT NULL,
		path TEXT NOT NULL,
		component TEXT NOT NULL DEFAULT '',
		icon TEXT NOT NULL DEFAULT '',
		type TEXT NOT NULL DEFAULT 'menu',
		sort INTEGER NOT NULL DEFAULT 0,
		permission_code TEXT NOT NULL DEFAULT '',
		keep_alive INTEGER NOT NULL DEFAULT 0,
		created_at TEXT NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS dict_types (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		code TEXT NOT NULL UNIQUE,
		name TEXT NOT NULL,
		status INTEGER NOT NULL DEFAULT 1,
		remark TEXT NOT NULL DEFAULT '',
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS dict_items (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		type_id INTEGER NOT NULL,
		label TEXT NOT NULL,
		value TEXT NOT NULL,
		sort INTEGER NOT NULL DEFAULT 0,
		status INTEGER NOT NULL DEFAULT 1,
		remark TEXT NOT NULL DEFAULT '',
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS operation_logs (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		user_id INTEGER NOT NULL DEFAULT 0,
		username TEXT NOT NULL DEFAULT '',
		module TEXT NOT NULL DEFAULT '',
		action TEXT NOT NULL DEFAULT '',
		method TEXT NOT NULL DEFAULT '',
		path TEXT NOT NULL DEFAULT '',
		target TEXT NOT NULL DEFAULT '',
		status_code INTEGER NOT NULL DEFAULT 0,
		duration_ms INTEGER NOT NULL DEFAULT 0,
		ip TEXT NOT NULL DEFAULT '',
		created_at TEXT NOT NULL
	)`,
	`CREATE INDEX IF NOT EXISTS idx_operation_logs_created ON operation_logs(created_at)`,
	`CREATE TABLE IF NOT EXISTS conversations (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		user_id INTEGER NOT NULL,
		title TEXT NOT NULL,
		scene TEXT NOT NULL DEFAULT 'chat',
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL,
		is_deleted INTEGER NOT NULL DEFAULT 0
	)`,
	`CREATE TABLE IF NOT EXISTS chat_records (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		conversation_id INTEGER NOT NULL,
		user_id INTEGER NOT NULL,
		scene TEXT NOT NULL DEFAULT 'chat',
		question TEXT NOT NULL,
		answer TEXT NOT NULL DEFAULT '',
		model TEXT NOT NULL DEFAULT '',
		status TEXT NOT NULL DEFAULT 'ok',
		error_msg TEXT NOT NULL DEFAULT '',
		duration_ms INTEGER NOT NULL DEFAULT 0,
		created_at TEXT NOT NULL,
		is_deleted INTEGER NOT NULL DEFAULT 0
	)`,
	`CREATE INDEX IF NOT EXISTS idx_chat_records_conv ON chat_records(conversation_id, id)`,
	`CREATE INDEX IF NOT EXISTS idx_chat_records_user ON chat_records(user_id, created_at)`,
	`CREATE TABLE IF NOT EXISTS compose_audits (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		conversation_id INTEGER NOT NULL DEFAULT 0,
		user_id INTEGER NOT NULL,
		question TEXT NOT NULL,
		sql_draft TEXT NOT NULL,
		executed_sql TEXT NOT NULL DEFAULT '',
		guard_status TEXT NOT NULL,
		row_count INTEGER NOT NULL DEFAULT 0,
		truncated INTEGER NOT NULL DEFAULT 0,
		error_text TEXT NOT NULL DEFAULT '',
		duration_ms INTEGER NOT NULL DEFAULT 0,
		created_at TEXT NOT NULL
	)`,
}

var mysqlSchema = []string{
	`CREATE TABLE IF NOT EXISTS roles (
		id BIGINT NOT NULL AUTO_INCREMENT,
		code VARCHAR(64) NOT NULL,
		name VARCHAR(128) NOT NULL,
		permissions TEXT NOT NULL,
		PRIMARY KEY (id),
		UNIQUE KEY uk_roles_code (code)
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci`,
	`CREATE TABLE IF NOT EXISTS departments (
		id BIGINT NOT NULL AUTO_INCREMENT,
		parent_id BIGINT NOT NULL DEFAULT 0,
		name VARCHAR(128) NOT NULL,
		code VARCHAR(64) NOT NULL,
		leader VARCHAR(64) NOT NULL DEFAULT '',
		phone VARCHAR(32) NOT NULL DEFAULT '',
		sort INT NOT NULL DEFAULT 0,
		status TINYINT NOT NULL DEFAULT 1,
		created_at DATETIME NOT NULL,
		updated_at DATETIME NOT NULL,
		PRIMARY KEY (id),
		UNIQUE KEY uk_departments_code (code),
		KEY idx_departments_parent (parent_id)
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci`,
	`CREATE TABLE IF NOT EXISTS users (
		id BIGINT NOT NULL AUTO_INCREMENT,
		username VARCHAR(64) NOT NULL,
		password_hash VARCHAR(255) NOT NULL,
		real_name VARCHAR(128) NOT NULL DEFAULT '',
		role_id BIGINT NOT NULL,
		dept_id BIGINT NOT NULL DEFAULT 0,
		status TINYINT NOT NULL DEFAULT 1,
		created_at DATETIME NOT NULL,
		updated_at DATETIME NOT NULL,
		PRIMARY KEY (id),
		UNIQUE KEY uk_users_username (username),
		KEY idx_users_role (role_id),
		KEY idx_users_dept (dept_id)
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci`,
	`CREATE TABLE IF NOT EXISTS menus (
		id BIGINT NOT NULL AUTO_INCREMENT,
		parent_id BIGINT NOT NULL DEFAULT 0,
		name VARCHAR(64) NOT NULL,
		title VARCHAR(128) NOT NULL,
		path VARCHAR(255) NOT NULL,
		component VARCHAR(255) NOT NULL DEFAULT '',
		icon VARCHAR(64) NOT NULL DEFAULT '',
		type VARCHAR(16) NOT NULL DEFAULT 'menu',
		sort INT NOT NULL DEFAULT 0,
		permission_code VARCHAR(128) NOT NULL DEFAULT '',
		keep_alive TINYINT NOT NULL DEFAULT 0,
		created_at DATETIME NOT NULL,
		PRIMARY KEY (id),
		UNIQUE KEY uk_menus_name (name),
		KEY idx_menus_parent (parent_id)
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci`,
	`CREATE TABLE IF NOT EXISTS dict_types (
		id BIGINT NOT NULL AUTO_INCREMENT,
		code VARCHAR(64) NOT NULL,
		name VARCHAR(128) NOT NULL,
		status TINYINT NOT NULL DEFAULT 1,
		remark VARCHAR(512) NOT NULL DEFAULT '',
		created_at DATETIME NOT NULL,
		updated_at DATETIME NOT NULL,
		PRIMARY KEY (id),
		UNIQUE KEY uk_dict_types_code (code)
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci`,
	`CREATE TABLE IF NOT EXISTS dict_items (
		id BIGINT NOT NULL AUTO_INCREMENT,
		type_id BIGINT NOT NULL,
		label VARCHAR(128) NOT NULL,
		value VARCHAR(128) NOT NULL,
		sort INT NOT NULL DEFAULT 0,
		status TINYINT NOT NULL DEFAULT 1,
		remark VARCHAR(512) NOT NULL DEFAULT '',
		created_at DATETIME NOT NULL,
		updated_at DATETIME NOT NULL,
		PRIMARY KEY (id),
		KEY idx_dict_items_type (type_id, sort)
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci`,
	`CREATE TABLE IF NOT EXISTS operation_logs (
		id BIGINT NOT NULL AUTO_INCREMENT,
		user_id BIGINT NOT NULL DEFAULT 0,
		username VARCHAR(64) NOT NULL DEFAULT '',
		module VARCHAR(64) NOT NULL DEFAULT '',
		action VARCHAR(64) NOT NULL DEFAULT '',
		method VARCHAR(16) NOT NULL DEFAULT '',
		path VARCHAR(255) NOT NULL DEFAULT '',
		target VARCHAR(128) NOT NULL DEFAULT '',
		status_code INT NOT NULL DEFAULT 0,
		duration_ms BIGINT NOT NULL DEFAULT 0,
		ip VARCHAR(64) NOT NULL DEFAULT '',
		created_at DATETIME NOT NULL,
		PRIMARY KEY (id),
		KEY idx_operation_logs_created (created_at)
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci`,
	`CREATE TABLE IF NOT EXISTS conversations (
		id BIGINT NOT NULL AUTO_INCREMENT,
		user_id BIGINT NOT NULL,
		title VARCHAR(255) NOT NULL,
		scene VARCHAR(32) NOT NULL DEFAULT 'chat',
		created_at DATETIME NOT NULL,
		updated_at DATETIME NOT NULL,
		is_deleted TINYINT NOT NULL DEFAULT 0,
		PRIMARY KEY (id),
		KEY idx_conversations_user (user_id, is_deleted, updated_at)
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci`,
	`CREATE TABLE IF NOT EXISTS chat_records (
		id BIGINT NOT NULL AUTO_INCREMENT,
		conversation_id BIGINT NOT NULL,
		user_id BIGINT NOT NULL,
		scene VARCHAR(32) NOT NULL DEFAULT 'chat',
		question TEXT NOT NULL,
		answer MEDIUMTEXT NOT NULL,
		model VARCHAR(64) NOT NULL DEFAULT '',
		status VARCHAR(16) NOT NULL DEFAULT 'ok',
		error_msg VARCHAR(512) NOT NULL DEFAULT '',
		duration_ms BIGINT NOT NULL DEFAULT 0,
		created_at DATETIME NOT NULL,
		is_deleted TINYINT NOT NULL DEFAULT 0,
		PRIMARY KEY (id),
		KEY idx_chat_records_conv (conversation_id, id),
		KEY idx_chat_records_user (user_id, created_at)
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci`,
	`CREATE TABLE IF NOT EXISTS compose_audits (
		id BIGINT NOT NULL AUTO_INCREMENT,
		conversation_id BIGINT NOT NULL DEFAULT 0,
		user_id BIGINT NOT NULL,
		question TEXT NOT NULL,
		sql_draft TEXT NOT NULL,
		executed_sql TEXT NOT NULL,
		guard_status VARCHAR(16) NOT NULL,
		row_count BIGINT NOT NULL DEFAULT 0,
		truncated TINYINT NOT NULL DEFAULT 0,
		error_text VARCHAR(512) NOT NULL DEFAULT '',
		duration_ms BIGINT NOT NULL DEFAULT 0,
		created_at DATETIME NOT NULL,
		PRIMARY KEY (id),
		KEY idx_compose_audits_user (user_id, id)
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci`,
}
