#!/usr/bin/env python3
"""Zero-dependency stdio -> Streamable HTTP bridge for WebAgent Console MCP Server.

Allows stdio-only MCP clients (such as Claude Desktop or local CLI hosts) to connect
to the RBAC-governed WebAgent Console MCP endpoint (`POST /api/mcp`).

Environment variables:
  WEBAGENT_MCP_URL    Gateway MCP endpoint (default: http://127.0.0.1:8080/api/mcp)
  WEBAGENT_MCP_TOKEN  Required Bearer token (wamcp_... personal token or user JWT)
"""
from __future__ import annotations

import json
import os
import sys
import urllib.error
import urllib.request


def forward(endpoint: str, token: str, line: str) -> str | None:
    req = urllib.request.Request(
        endpoint,
        data=line.encode("utf-8"),
        method="POST",
        headers={
            "Content-Type": "application/json",
            "Accept": "application/json",
            "Authorization": f"Bearer {token}",
        },
    )
    try:
        with urllib.request.urlopen(req, timeout=30) as resp:
            if resp.status == 202:
                return None
            body = resp.read().decode("utf-8").strip()
            return body or None
    except urllib.error.HTTPError as exc:
        body = exc.read().decode("utf-8", errors="replace").strip()
        if body.startswith("{"):
            return body
        return json.dumps(
            {
                "jsonrpc": "2.0",
                "id": None,
                "error": {"code": -32000, "message": f"HTTP {exc.code}: {body[:300]}"},
            },
            ensure_ascii=False,
        )
    except Exception as exc:  # noqa: BLE001
        return json.dumps(
            {
                "jsonrpc": "2.0",
                "id": None,
                "error": {"code": -32000, "message": f"bridge connection error: {exc}"},
            },
            ensure_ascii=False,
        )


def main() -> int:
    endpoint = os.getenv("WEBAGENT_MCP_URL", "http://127.0.0.1:8080/api/mcp").strip()
    token = os.getenv("WEBAGENT_MCP_TOKEN", "").strip()
    if not token:
        sys.stderr.write("WEBAGENT_MCP_TOKEN is required (generate one in Console -> 智能中心 -> MCP 服务)\n")
        return 1
    for raw_line in sys.stdin:
        line = raw_line.strip()
        if not line:
            continue
        reply = forward(endpoint, token, line)
        if reply:
            sys.stdout.write(reply + "\n")
            sys.stdout.flush()
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
