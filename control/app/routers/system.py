from __future__ import annotations

from typing import Any

from fastapi import APIRouter

from ..config import get_settings
from .kb import build_status
from .models import check_forwarder

router = APIRouter(prefix="/admin-api/system", tags=["system"])


@router.get("/status")
async def system_status() -> dict[str, Any]:
    settings = get_settings()
    kb = build_status()
    forwarder = await check_forwarder()
    lab_dir = settings.lab_root
    return {
        "status": "ok",
        "service": "webagent-control-plane",
        "version": "0.3.0",
        "kb": {
            "ok": kb["ok"],
            "issues": len(kb["issues"]),
            "frontend_version": kb["frontend"].get("version"),
            "backend_version": kb["backend"].get("version"),
        },
        "forwarder": forwarder,
        "lab": {"root_configured": bool(lab_dir and lab_dir.is_dir())},
    }
