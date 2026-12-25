#!/usr/bin/env python3
"""Dependency-free OpenAI-compatible mock model for local full-stack testing.

Usage:
  python tests/e2e/mock_openai.py            # listens on 127.0.0.1:18090
  MOCK_LLM_PORT=18091 python tests/e2e/mock_openai.py

Endpoints:
  GET  /healthz
  GET  /v1/models
  POST /v1/chat/completions   (stream=true and stream=false)

Responses are deterministic and contain no real data. It understands the system
prompts emitted by the lab runtime for workflow matching, read-only SQL drafting
and generic chat; anything else gets a plain mock answer. It never logs requests,
headers or credentials.
"""
from __future__ import annotations

import json
import os
import re
import sys
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from typing import Any

HOST = os.getenv("MOCK_LLM_HOST", "127.0.0.1")
PORT = int(os.getenv("MOCK_LLM_PORT", "18090"))
MODEL = os.getenv("MOCK_LLM_MODEL", os.getenv("MODEL_NAME", "mock-model"))
WORKFLOW_ID_RE = re.compile(r"\b([a-z][a-z0-9_]*__[A-Za-z0-9_]+)\b")


def _system_text(body: dict[str, Any]) -> str:
    return "\n".join(
        str(message.get("content", ""))
        for message in body.get("messages") or []
        if isinstance(message, dict) and message.get("role") == "system"
    )


def _last_user_text(body: dict[str, Any]) -> str:
    for message in reversed(body.get("messages") or []):
        if isinstance(message, dict) and message.get("role") == "user":
            return str(message.get("content", ""))
    return ""


def _workflow_selection(system: str, question: str) -> str:
    ids = set(WORKFLOW_ID_RE.findall(system))
    if "customers__query" in ids and ("客户" in question or "customer" in question.lower()):
        return json.dumps({"workflow_id": "customers__query", "params": {}}, ensure_ascii=False)
    if "tickets__query" in ids and ("工单" in question or "ticket" in question.lower()):
        return json.dumps({"workflow_id": "tickets__query", "params": {}}, ensure_ascii=False)
    return json.dumps({"unsupported": True, "intent": "闲聊", "message": "mock model: no matching workflow"}, ensure_ascii=False)


def _sql_draft() -> str:
    return json.dumps(
        {
            "sql": (
                "SELECT status, COUNT(*) AS ticket_count FROM demo_tickets "
                "GROUP BY status ORDER BY ticket_count DESC LIMIT 200"
            ),
            "columns": [
                {"name": "status", "label": "工单状态：open / processing / resolved / closed"},
                {"name": "ticket_count", "label": "工单数量"},
            ],
            "display_mode": "table",
        },
        ensure_ascii=False,
    )


def model_content(body: dict[str, Any]) -> str:
    system = _system_text(body)
    question = _last_user_text(body)
    if "MySQL 方言" in system and "SELECT" in system:
        return _sql_draft()
    if "chart_spec" in system:
        return json.dumps({"summary": "本地 mock 模型生成的图表解读。", "chart_spec": None}, ensure_ascii=False)
    if "workflow_id" in system and WORKFLOW_ID_RE.search(system):
        return _workflow_selection(system, question)
    return "这是来自本地 mock 模型的回答。"


class Handler(BaseHTTPRequestHandler):
    server_version = "MockOpenAI/0.1"

    def log_message(self, format: str, *args: Any) -> None:  # noqa: A002 - quiet access log
        return

    def _send_json(self, status: int, payload: dict[str, Any]) -> None:
        raw = json.dumps(payload, ensure_ascii=False).encode("utf-8")
        self.send_response(status)
        self.send_header("Content-Type", "application/json; charset=utf-8")
        self.send_header("Content-Length", str(len(raw)))
        self.end_headers()
        self.wfile.write(raw)

    def do_GET(self) -> None:  # noqa: N802
        if self.path == "/healthz":
            self._send_json(200, {"status": "ok", "service": "mock-openai", "model": MODEL})
            return
        if self.path == "/v1/models":
            self._send_json(
                200,
                {"object": "list", "data": [{"id": MODEL, "object": "model", "created": 0, "owned_by": "mock"}]},
            )
            return
        self._send_json(404, {"error": {"message": "not found", "type": "invalid_request_error"}})

    def do_POST(self) -> None:  # noqa: N802
        if self.path.rstrip("/") != "/v1/chat/completions":
            self._send_json(404, {"error": {"message": "not found", "type": "invalid_request_error"}})
            return
        try:
            length = int(self.headers.get("content-length") or 0)
            body = json.loads(self.rfile.read(length) or b"{}")
        except (ValueError, json.JSONDecodeError):
            self._send_json(400, {"error": {"message": "invalid json", "type": "invalid_request_error"}})
            return
        if not isinstance(body, dict):
            self._send_json(400, {"error": {"message": "body must be an object", "type": "invalid_request_error"}})
            return
        content = model_content(body)
        model = str(body.get("model") or MODEL)
        if body.get("stream"):
            self.send_response(200)
            self.send_header("Content-Type", "text/event-stream; charset=utf-8")
            self.send_header("Cache-Control", "no-cache")
            self.end_headers()
            midpoint = max(1, len(content) // 2)
            for chunk in (content[:midpoint], content[midpoint:]):
                if not chunk:
                    continue
                frame = {
                    "id": "mock-stream",
                    "object": "chat.completion.chunk",
                    "model": model,
                    "choices": [{"index": 0, "delta": {"content": chunk}, "finish_reason": None}],
                }
                self.wfile.write(f"data: {json.dumps(frame, ensure_ascii=False)}\n\n".encode("utf-8"))
                self.wfile.flush()
            self.wfile.write(b"data: [DONE]\n\n")
            self.wfile.flush()
            return
        self._send_json(
            200,
            {
                "id": "mock-completion",
                "object": "chat.completion",
                "model": model,
                "choices": [
                    {"index": 0, "message": {"role": "assistant", "content": content}, "finish_reason": "stop"}
                ],
            },
        )


def main() -> int:
    server = ThreadingHTTPServer((HOST, PORT), Handler)
    print(f"[mock-openai] listening on http://{HOST}:{PORT}/v1 model={MODEL}", flush=True)
    try:
        server.serve_forever()
    except KeyboardInterrupt:
        pass
    finally:
        server.server_close()
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
