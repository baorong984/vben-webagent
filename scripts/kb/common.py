"""Shared paths and helpers for the deterministic KB pipeline."""

from __future__ import annotations

import json
import os
from datetime import datetime, timezone
from pathlib import Path
from typing import Any

REPO_ROOT = Path(__file__).resolve().parents[2]

ASSETS_DIR = REPO_ROOT / "assets" / "knowledge"
FRONTEND_KB_DIR = ASSETS_DIR / "frontend-kb"
BACKEND_KB_DIR = ASSETS_DIR / "backend-kb"
RECOMMEND_PATH = ASSETS_DIR / "recommend" / "questions.json"
RUNTIME_ASSETS_DIR = REPO_ROOT / "assets" / "runtime"
DATA_POLICY_PATH = RUNTIME_ASSETS_DIR / "data-policy.json"
OFFLINE_DEMO_PATH = RUNTIME_ASSETS_DIR / "offline-demo.json"
DATA_TOOLS_RUNTIME_PATH = RUNTIME_ASSETS_DIR / "data-tools.json"
BACKEND_TOOL_CATALOG_PATH = BACKEND_KB_DIR / "tools" / "data_tool_catalog.json"

DEPLOY_SQL_DIR = REPO_ROOT / "deploy" / "mysql" / "generated"

FRONTEND_REGISTRY_JS = REPO_ROOT / "web" / "src" / "agent" / "registry.js"
FRONTEND_VIEWS_DIR = REPO_ROOT / "web" / "src" / "views"
KB_SRC_BACKEND = REPO_ROOT / "kb-src" / "backend" / "modules.json"
KB_SRC_BACKEND_TOOLS = REPO_ROOT / "kb-src" / "backend" / "tools.json"
KB_SRC_RECOMMEND = REPO_ROOT / "kb-src" / "recommend.json"
KB_SRC_OFFLINE_DEMO = REPO_ROOT / "kb-src" / "offline_demo.json"
DEMO_SCHEMA_PATH = REPO_ROOT / "db" / "schema" / "demo_tables.json"
DEMO_SEED_PATH = REPO_ROOT / "db" / "schema" / "demo_seed.json"

DEFAULT_VERSION = "0.1.0"


def read_json(path: Path) -> Any:
    return json.loads(path.read_text(encoding="utf-8"))


def dump_json(obj: Any) -> str:
    return json.dumps(obj, ensure_ascii=False, indent=2) + "\n"


def now_iso() -> str:
    return datetime.now(timezone.utc).strftime("%Y-%m-%dT%H:%M:%S.000Z")


def stamp_version_and_time(kind_dir: Path) -> tuple[str, str]:
    """Resolve KB version/generatedAt from env or existing metadata (stable for --check)."""
    meta_path = kind_dir / "metadata.json"
    meta: dict[str, Any] = {}
    if meta_path.is_file():
        try:
            meta = read_json(meta_path)
        except (OSError, ValueError):
            meta = {}
    version = os.getenv("KB_VERSION", "").strip() or str(meta.get("version") or DEFAULT_VERSION)
    generated_at = os.getenv("KB_GENERATED_AT", "").strip() or str(meta.get("generatedAt") or "")
    if not generated_at:
        generated_at = now_iso()
    return version, generated_at


def rel(path: Path) -> str:
    return path.relative_to(REPO_ROOT).as_posix()
