from __future__ import annotations

import sqlite3
from contextlib import contextmanager
from datetime import datetime, timezone
from typing import Iterator
from urllib.parse import unquote, urlparse

from .config import get_settings


def utcnow() -> str:
    return datetime.now(timezone.utc).strftime("%Y-%m-%d %H:%M:%S")


def placeholder() -> str:
    """SQL placeholder for the active driver (? for sqlite, %s for mysql)."""
    return "%s" if get_settings().db_driver == "mysql" else "?"


def _mysql_params(dsn: str) -> dict:
    parsed = urlparse(dsn)
    if parsed.scheme not in ("mysql", "mysql+pymysql"):
        raise RuntimeError("CONTROL_DSN 必须是 mysql://user:password@host:port/database 形式")
    database = parsed.path.lstrip("/")
    if not parsed.hostname or not database:
        raise RuntimeError("CONTROL_DSN 缺少主机或数据库名")
    return {
        "host": parsed.hostname,
        "port": parsed.port or 3306,
        "user": unquote(parsed.username or ""),
        "password": unquote(parsed.password or ""),
        "database": database,
        "charset": "utf8mb4",
        "connect_timeout": 5,
        "cursorclass": __import__("pymysql").cursors.DictCursor,
        "autocommit": True,
    }


class MySQLConnection:
    """Thin adapter giving PyMySQL connections the sqlite3-style execute() helper."""

    def __init__(self, conn):
        self._conn = conn

    def execute(self, sql: str, params: tuple = ()):
        cur = self._conn.cursor()
        cur.execute(sql, params)
        return cur

    def close(self) -> None:
        self._conn.close()


def connect():
    settings = get_settings()
    if settings.db_driver == "mysql":
        if not settings.db_dsn:
            raise RuntimeError("CONTROL_DB_DRIVER=mysql 时必须配置 CONTROL_DSN")
        import pymysql

        return MySQLConnection(pymysql.connect(**_mysql_params(settings.db_dsn)))
    if settings.db_driver != "sqlite":
        raise RuntimeError(f"不支持的 CONTROL_DB_DRIVER: {settings.db_driver}")
    db_path = settings.db_path
    db_path.parent.mkdir(parents=True, exist_ok=True)
    conn = sqlite3.connect(db_path)
    conn.row_factory = sqlite3.Row
    return conn


@contextmanager
def db() -> Iterator[object]:
    conn = connect()
    is_sqlite = isinstance(conn, sqlite3.Connection)
    try:
        yield conn
        if is_sqlite:
            conn.commit()
    except Exception:
        if is_sqlite:
            conn.rollback()
        raise
    finally:
        conn.close()


def init_db() -> None:
    settings = get_settings()
    with db() as conn:
        if settings.db_driver == "mysql":
            conn.execute(
                """
                CREATE TABLE IF NOT EXISTS model_profile (
                    id BIGINT NOT NULL AUTO_INCREMENT,
                    name VARCHAR(64) NOT NULL,
                    base_url VARCHAR(512) NOT NULL,
                    model VARCHAR(128) NOT NULL,
                    api_key VARCHAR(512) NOT NULL DEFAULT '',
                    active TINYINT NOT NULL DEFAULT 0,
                    updated_at DATETIME NOT NULL,
                    PRIMARY KEY (id),
                    UNIQUE KEY uk_model_profile_name (name)
                ) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci
                """
            )
        else:
            conn.execute(
                """
                CREATE TABLE IF NOT EXISTS model_profile (
                    id INTEGER PRIMARY KEY AUTOINCREMENT,
                    name TEXT NOT NULL UNIQUE,
                    base_url TEXT NOT NULL,
                    model TEXT NOT NULL,
                    api_key TEXT NOT NULL DEFAULT '',
                    active INTEGER NOT NULL DEFAULT 0,
                    updated_at TEXT NOT NULL
                )
                """
            )
        row = conn.execute("SELECT COUNT(*) AS c FROM model_profile").fetchone()
        count = row["c"] if isinstance(row, dict) else row[0]
        if count == 0:
            p = placeholder()
            conn.execute(
                f"INSERT INTO model_profile(name, base_url, model, api_key, active, updated_at) VALUES({p},{p},{p},{p},{p},{p})",
                ("default", "http://127.0.0.1:18200/v1", "remote-model", "", 1, utcnow()),
            )
