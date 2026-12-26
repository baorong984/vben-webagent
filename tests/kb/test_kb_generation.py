from __future__ import annotations

import json
import re
import sys
from pathlib import Path

import pytest

REPO_ROOT = Path(__file__).resolve().parents[2]
if str(REPO_ROOT) not in sys.path:
    sys.path.insert(0, str(REPO_ROOT))

from scripts.kb import generate_all
from scripts.kb.common import (
    BACKEND_KB_DIR,
    DATA_POLICY_PATH,
    DEPLOY_SQL_DIR,
    FRONTEND_KB_DIR,
    OFFLINE_DEMO_PATH,
    RECOMMEND_PATH,
    read_json,
)
from scripts.kb.generate_frontend_kb import load_source_modules, validate_frontend_modules
from scripts.kb.validate_kb import (
    gateway_menu_paths,
    validate_committed_assets,
    validate_sources,
)

FIXED_VERSION = "0.3.0"
FIXED_TIME = "2026-12-23T18:30:00.000Z"


@pytest.fixture()
def clean_kb_env(monkeypatch):
    monkeypatch.delenv("KB_VERSION", raising=False)
    monkeypatch.delenv("KB_GENERATED_AT", raising=False)


def test_kb_sources_and_assets_are_valid(clean_kb_env):
    assert validate_sources() == []
    assert validate_committed_assets() == []


def test_generate_check_passes_on_committed_assets(clean_kb_env, capsys):
    assert generate_all.main(["--check"]) == 0
    out = capsys.readouterr().out
    assert "KB 资产一致" in out


def test_generation_is_deterministic_and_complete():
    first = generate_all.build_all(FIXED_VERSION, FIXED_TIME)
    second = generate_all.build_all(FIXED_VERSION, FIXED_TIME)
    assert first == second
    rels = {p.relative_to(REPO_ROOT).as_posix() for p in first}
    assert len(rels) == 31
    assert {
        "assets/knowledge/frontend-kb/metadata.json",
        "assets/knowledge/backend-kb/metadata.json",
        "assets/knowledge/backend-kb/tools/data_tool_catalog.json",
        "assets/knowledge/recommend/questions.json",
        "assets/runtime/data-policy.json",
        "assets/runtime/data-tools.json",
        "assets/runtime/offline-demo.json",
        "deploy/mysql/generated/02_demo_business_schema.sql",
        "deploy/mysql/generated/03_demo_business_seed.sql",
        "assets/knowledge/frontend-kb/modules/customers.json",
        "assets/knowledge/frontend-kb/modules/tickets.json",
        "assets/knowledge/frontend-kb/modules/orders.json",
        "assets/knowledge/frontend-kb/modules/approvals.json",
        "assets/knowledge/frontend-kb/modules/mcp.json",
        "assets/knowledge/frontend-kb/modules/system-notices.json",
        "assets/knowledge/frontend-kb/modules/system-settings.json",
        "assets/knowledge/frontend-kb/modules/assistant-playground.json",
        "assets/knowledge/backend-kb/modules/demo_ticket.json",
    } <= rels
    frontend_meta = json.loads(first[FRONTEND_KB_DIR / "metadata.json"])
    assert frontend_meta["version"] == FIXED_VERSION
    assert frontend_meta["generatedAt"] == FIXED_TIME
    assert frontend_meta["totalModules"] == 21


def test_frontend_kb_matches_routes_views_and_unique_workflows():
    meta = read_json(FRONTEND_KB_DIR / "metadata.json")
    menu_paths = gateway_menu_paths()
    assert "/assistant" in menu_paths
    assert "/orders" in menu_paths
    assert "/approvals" in menu_paths
    assert "/mcp" in menu_paths
    assert meta["totalModules"] == len(meta["modules"]) == 21
    workflow_ids: set[str] = set()
    for entry in meta["modules"]:
        doc = read_json(FRONTEND_KB_DIR / "modules" / f"{entry['name']}.json")
        assert doc["routePath"] in menu_paths
        assert doc["metadata"]["title"]
        assert doc["operations"] and len(doc["operations"]) == len(doc["actions"])
        assert doc["workflows"], entry["name"]
        for wf in doc["workflows"]:
            assert wf["id"] not in workflow_ids
            workflow_ids.add(wf["id"])
            assert wf["steps"], wf["id"]
            assert any(step["type"] == "navigate" for step in wf["steps"]), wf["id"]
    assert len(workflow_ids) == 82


def test_frontend_write_workflows_declare_permissions_and_form_ids():
    meta = read_json(FRONTEND_KB_DIR / "metadata.json")
    write_count = 0
    for entry in meta["modules"]:
        doc = read_json(FRONTEND_KB_DIR / "modules" / f"{entry['name']}.json")
        for wf in doc["workflows"]:
            if wf["crud"] != "query":
                write_count += 1
                assert wf.get("permission"), f"{wf['id']} 缺少 permission"
                assert re.fullmatch(r"[a-z][a-z0-9:_-]*", wf["permission"]), wf["permission"]
            for step in wf["steps"]:
                if step["type"] == "form_fill":
                    form = (step.get("params") or {}).get("form")
                    assert isinstance(form, str) and form, f"{wf['id']} form_fill 缺少 form"
    assert write_count == 32
    customers = read_json(FRONTEND_KB_DIR / "modules" / "customers.json")
    by_id = {wf["id"]: wf for wf in customers["workflows"]}
    assert by_id["customers__create"]["permission"] == "biz:customer:manage"
    assert any(
        step["type"] == "form_fill" and step["params"].get("field") == "region"
        for step in by_id["customers__create"]["steps"]
    )


def test_backend_kb_matches_structured_schema():
    meta = read_json(BACKEND_KB_DIR / "metadata.json")
    schema = read_json(REPO_ROOT / "db" / "schema" / "demo_tables.json")
    assert meta["dialect"] == "mysql"
    assert meta["totalModules"] == 1
    assert meta["totalTables"] == 3
    doc = read_json(BACKEND_KB_DIR / "modules" / "demo_ticket.json")
    kb_tables = {table["name"]: table for table in doc["tables"]}
    assert set(kb_tables) == {"demo_customers", "demo_tickets", "demo_orders"}
    for source_table in schema["tables"]:
        kb_table = kb_tables[source_table["name"]]
        assert kb_table["comment"] == source_table["comment"]
        assert kb_table["primary_key"] == source_table["primary_key"]
        assert [c["name"] for c in kb_table["columns"]] == [c["name"] for c in source_table["columns"]]
        for kb_col, src_col in zip(kb_table["columns"], source_table["columns"]):
            assert kb_col["type"] == src_col["type"].upper()
            assert kb_col["comment"] == src_col["comment"]
            assert kb_col["nullable"] == src_col["nullable"]
    assert meta["join_edges"] == [
        {
            "from_table": "demo_tickets",
            "from_column": "customer_id",
            "to_table": "demo_customers",
            "to_column": "id",
            "cardinality": "N:1",
        },
        {
            "from_table": "demo_orders",
            "from_column": "customer_id",
            "to_table": "demo_customers",
            "to_column": "id",
            "cardinality": "N:1",
        },
    ]


def test_recommend_questions_are_valid():
    rec = read_json(RECOMMEND_PATH)
    items = {item["id"]: item for item in rec["items"]}
    assert "demo-query" in items and items["demo-query"]["demoOnly"] is True
    assert "customers__query" in items
    assert "tickets__query" in items
    assert "tickets__create" in items
    assert "orders__query" in items
    assert "approvals__query" in items
    assert "ticket-status-stats" in items
    assert "order-region-stats" in items
    assert "open_assistant_playground" not in items
    assert len(items) == len(rec["items"]) == 8


def test_generated_sql_has_ddl_and_deterministic_seed():
    ddl = (DEPLOY_SQL_DIR / "02_demo_business_schema.sql").read_text(encoding="utf-8")
    seed = (DEPLOY_SQL_DIR / "03_demo_business_seed.sql").read_text(encoding="utf-8")
    assert "CREATE TABLE IF NOT EXISTS `demo_tickets`" in ddl
    assert "CREATE TABLE IF NOT EXISTS `demo_orders`" in ddl
    assert "COMMENT '工单状态：open / processing / resolved / closed'" in ddl
    assert "ENGINE=InnoDB DEFAULT CHARSET=utf8mb4" in ddl
    assert "USE webagent_demo;" in ddl and "USE webagent_demo;" in seed
    assert len(re.findall(r"^  \(", seed, re.M)) == 44  # 8 customers + 24 tickets + 12 orders
    assert seed.count("INSERT IGNORE INTO `demo_customers`") == 1
    assert seed.count("INSERT IGNORE INTO `demo_tickets`") == 1
    assert seed.count("INSERT IGNORE INTO `demo_orders`") == 1


def test_frontend_source_validation_rejects_duplicate_workflow_id():
    modules = load_source_modules()[:1]
    broken = json.loads(json.dumps(modules))
    broken[0]["workflows"].append(dict(broken[0]["workflows"][0]))
    issues = validate_frontend_modules(broken)
    assert any("workflow id 重复" in item for item in issues)


def test_check_detects_drift():
    files = generate_all.build_all(FIXED_VERSION, FIXED_TIME)
    assert generate_all.check_files(files) == []
    target = FRONTEND_KB_DIR / "modules" / "dashboard.json"
    modified = dict(files)
    modified[target] = files[target] + "\n"
    problems = generate_all.check_files(modified)
    assert any(problem.startswith("drift:") and "dashboard.json" in problem for problem in problems)
    dropped = {k: v for k, v in files.items() if k != target}
    problems = generate_all.check_files(dropped)
    assert any(problem.startswith("stale:") and "dashboard.json" in problem for problem in problems)


def test_runtime_assets_are_derived_from_business_sources():
    schema = read_json(REPO_ROOT / "db" / "schema" / "demo_tables.json")
    seed = read_json(REPO_ROOT / "db" / "schema" / "demo_seed.json")
    modules = read_json(REPO_ROOT / "kb-src" / "backend" / "modules.json")
    policy = read_json(DATA_POLICY_PATH)
    expected_allowed: list[str] = []
    for module in modules["modules"]:
        for name in module["fact_tables"]:
            if name not in expected_allowed:
                expected_allowed.append(name)
    expected_mask: list[str] = []
    for table in schema["tables"]:
        for column in table["columns"]:
            if column.get("mask") is True and column["name"] not in expected_mask:
                expected_mask.append(column["name"])
    assert policy["dataQuery"]["allowedTables"] == expected_allowed
    assert policy["dataQuery"]["maskColumns"] == expected_mask

    offline = read_json(OFFLINE_DEMO_PATH)
    assert {t["name"] for t in offline["tables"]} == {t["name"] for t in schema["tables"]}
    assert {name: len(rows) for name, rows in offline["rows"].items()} == {
        name: len(rows) for name, rows in seed["tables"].items() if rows
    }
    demo = offline["demoQuery"]
    assert set(demo["tables"]) <= set(expected_allowed)
    assert demo["sql"] and demo["columns"] and demo["title"]


GENERIC_LAYER_FILES = [
    "gateway/internal/config/config.go",
    "gateway/internal/dataquery/executor.go",
    "gateway/internal/dataquery/guard.go",
    "gateway/internal/dataquery/offline_demo.go",
    "gateway/internal/app/assistant.go",
    "gateway/internal/app/conversations.go",
    "gateway/internal/app/auth.go",
    "gateway/internal/app/secure.go",
    "web/src/agent/workflowExecutor.js",
    "web/src/agent/catalog.js",
    "web/src/agent/runtime.js",
    "web/src/agent/toolRegistry.js",
    "web/src/store/assistant.ts",
    "web/src/components/AssistantDock.vue",
    "web/src/components/DataResultCard.vue",
    "web/src/api/assistant.ts",
    "web/src/views/assistant/index.vue",
    "scripts/deploy_vm_env.py",
]
GENERIC_LAYER_GLOBS = [
    "control/app/**/*.py",
    "scripts/kb/*.py",
    "scripts/kb/*.mjs",
    "scripts/db/*.py",
]
BUSINESS_TERM_RE = re.compile(
    r"工单|客户|巡检|华东|华北|华南|西南|维修|咨询|"
    r"demo_tickets|demo_customers|contact_phone|"
    r"\b(?:ticket|customer|tickets|customers)\b",
    re.IGNORECASE,
)


def test_generic_runtime_and_generators_have_no_business_hardcoding():
    offenders: list[str] = []
    paths = [REPO_ROOT / rel for rel in GENERIC_LAYER_FILES]
    for pattern in GENERIC_LAYER_GLOBS:
        paths.extend(sorted(REPO_ROOT.glob(pattern)))
    for path in paths:
        if not path.is_file():
            offenders.append(f"missing generic layer file: {path.relative_to(REPO_ROOT)}")
            continue
        for lineno, line in enumerate(path.read_text(encoding="utf-8").splitlines(), 1):
            match = BUSINESS_TERM_RE.search(line)
            if match:
                offenders.append(f"{path.relative_to(REPO_ROOT)}:{lineno}: {match.group(0)}")
    assert offenders == []
