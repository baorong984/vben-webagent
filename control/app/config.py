from __future__ import annotations

import os
from dataclasses import dataclass
from pathlib import Path

REPO_ROOT = Path(__file__).resolve().parents[2]


def load_dotenv() -> None:
    """Parse .env in the repo root or cwd without overriding existing env vars."""
    for candidate in (REPO_ROOT / ".env", Path(".env"), Path("../.env")):
        if not candidate.is_file():
            continue
        try:
            lines = candidate.read_text(encoding="utf-8").splitlines()
        except OSError:
            continue
        for raw in lines:
            line = raw.strip()
            if not line or line.startswith("#"):
                continue
            line = line.removeprefix("export ")
            if "=" not in line:
                continue
            key, val = line.split("=", 1)
            key = key.strip()
            val = val.strip()
            if len(val) >= 2 and val[0] in "\"'" and val[-1] == val[0]:
                val = val[1:-1]
            elif " #" in val:
                val = val.split(" #", 1)[0].strip()
            os.environ.setdefault(key, val)
        break


def _resolve(raw: str) -> Path:
    path = Path(raw).expanduser()
    if path.is_absolute():
        return path
    return (REPO_ROOT / path).resolve()


@dataclass(frozen=True)
class Settings:
    db_driver: str
    db_dsn: str
    db_path: Path
    kb_root: Path
    lab_root: Path | None
    forwarder_base_url: str
    cors_origins: list[str]


def get_settings() -> Settings:
    load_dotenv()
    lab_raw = os.getenv("LAB_ROOT", "").strip()
    cors_raw = os.getenv("CORS_ORIGINS", "http://localhost:5666,http://127.0.0.1:5666")
    driver = os.getenv("CONTROL_DB_DRIVER", "sqlite").strip().lower() or "sqlite"
    return Settings(
        db_driver=driver,
        db_dsn=os.getenv("CONTROL_DSN", "").strip(),
        db_path=_resolve(os.getenv("CONTROL_DB", "data/control.db")),
        kb_root=_resolve(os.getenv("KB_ROOT", "assets/knowledge")),
        lab_root=_resolve(lab_raw) if lab_raw else None,
        forwarder_base_url=os.getenv("FORWARDER_BASE_URL", "http://127.0.0.1:18200").rstrip("/"),
        cors_origins=[o.strip() for o in cors_raw.split(",") if o.strip()],
    )
