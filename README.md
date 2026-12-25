# WebAgent Console

开源的 WebAgent 管理后台：面向 **WebAgent 运行期（webagent-lab 统一流）** 的全栈控制台。

- **前端**：Vue 3 + Vite + TypeScript + Pinia + Vue Router + ant-design-vue + ECharts（独立实现，未复用任何第三方后台模板源码）
- **Go 运行时网关**（`:8080`）：JWT/RBAC、后端驱动菜单、统一流 SSE 中继与心跳、问数通用只读守卫 + 审计、会话与问答持久化、离线演示模式
- **FastAPI 控制面**（`:8081`）：双知识库（前端工作流 KB / 后端库 KB）、工作流资产、工具目录、契约文档、模型档位、评测与 Trace
- **前端智能助手**：全局悬浮助手（智导 / 智操 / 智问）+ 本地工作流执行器 + 页面运行时，把 lab 的工作流选择落到真实后台页面操作
- **运行期复用**：`webagent-lab`（lab，`:8010`）+ 模型转发器（`:18200`），浏览器零密钥、不直连 lab

MIT License · Copyright (c) 2026 WebAgent Console Contributors，见 [LICENSE](LICENSE) 与 [NOTICE](NOTICE)。

---

## 1. 架构总览

```text
┌──────────────────────────── 浏览器（零密钥） ────────────────────────────┐
│  web/  (Vite :5666 dev / 构建产物由网关托管)                              │
│  ant-design-vue + Pinia + 动态路由（后端驱动菜单） + 悬浮助手 + SSE 调试  │
└───────────────┬──────────────────────────────┬──────────────────────────┘
                │ /api/*  (JWT)                │ /admin-api/*
                ▼                              ▼
┌──────────────────────────────┐   ┌────────────────────────────────────┐
│ gateway/  Go 运行时网关 :8080 │   │ control/  FastAPI 控制面 :8081      │
│ · 登录 / RBAC / 菜单权限      │   │ · 双知识库浏览与校验                │
│ · /api/assistant/stream      │   │ · 工作流资产 / 工具目录 / 契约      │
│   → lab 中继 + 心跳 + 留痕    │   │ · 模型档位登记 + 转发器探活         │
│ · data_query 就地执行         │   │ · 评测结果 / Trace 浏览（LAB_ROOT） │
│   （通用只读守卫 + 审计）     │   └────────────────────────────────────┘
│ · 会话 / 记录 / 系统管理      │
│ · 离线演示模式（未配置 lab）  │
│ · /admin-api/* 反向代理       │
└───────────────┬──────────────┘
                │ Bearer AGENT_API_KEY（服务端持有）
                ▼
┌─────────────────────────────────────────────────────────────────────────┐
│  webagent-lab (:8010)  →  forwarder (:18200) → 上游模型                │
│  POST /v1/assistant/stream   chat / workflow / data_query 统一流 SSE    │
│  POST /v1/data/visualize     图表 spec + 接地解读合成（fail-safe）      │
│  POST /v1/asr/transcribe     语音识别（网关 /api/asr 中继）             │
└─────────────────────────────────────────────────────────────────────────┘
```

### 统一流契约对齐（assistant-stream 1.4.0-core）

- 前端 → 网关：`{conversation_id, question, context:{current_path,current_title,page_context}}`（严格解码，未知字段 422）
- 网关 → lab：核心契约入参 `{question, history, context}`（Console 应用不接受 `data_context` 等应用专属字段，未知字段 422）
  - `authorized_paths` 由网关按当前账号 RBAC 菜单**强制覆写**（空集序列化为 `[]`），前端无法伪造
  - `history` 由网关取会话最近 10 轮 `status='ok'` 记录在服务端组装（单条截断 2000 字），前端不传历史
- 网关 → 前端 SSE 帧：`meta` / `status` / `delta` / `workflow`（纯 selection）/ `data_result` / `ui_action`（剥离 history_text）/ `error` / `done`
- 仅 lab→网关、**永不透传前端**的帧：`data_query`（网关同时兼容拦截 `tool_call`）；`history_text` 只用于旁路落库（4 种前缀）
- 问数链路：lab 只出 SQL 草案 → 网关零信任复核 → 通用只读守卫执行 → 可选调用 `/v1/data/visualize` 合成 `chart_spec`/`summary`（失败 fail-safe 置 `null`）→ `data_result`（NULL 归一为空串，列形状强校验，`LIMIT+1` 截断探测）

### 前端执行链（智导 / 智操 / 智问）

- **悬浮助手**：`AssistantDock.vue` + `store/assistant.ts` 挂在主布局上，任意后台页右下角可打开；发送时自动附带 `current_path` / `current_title` / `page_context`（由当前页面运行时读取语义快照，禁传内部 ID）。
- **智导**：`workflow` selection 到达后，按 `workflow_id` 从**本地代码注册表**解析步骤（不执行模型给出的路径或选择器）；查询类工作流自动执行 跳转 → 填筛选 → 点击查询，并展示逐步时间线。
- **智操**：`create / update / delete` 工作流必须先在卡片中确认（展示参数、步骤、风险提示）；点击「确认执行」才调用页面运行时写库，支持取消与中止；未确认前不会产生任何写入。
- **智问**：`chat` 流式回答携带页面上下文；`data_query` 结果复用 `DataResultCard`（图表/表格/解读/导出），`ui_action` 的 `switch_view` / `export_card` 作用于最近一次结果卡片。
- **安全闸门（三重）**：步骤定义只来自本地注册表 → 导航路径必须在当前账号已授权菜单内 → 写工作流必须声明 `permission` 且当前账号 `auth.can` 命中；网关 RBAC 与后端接口再校验一次。模型参数按本地 `params_schema` 做必填/枚举/类型/日期校验并丢弃未知字段，`cleared_params` 以显式空值传递用于清空筛选。
- **页面动作运行时**：16 个页面通过 `useAgentRuntime(moduleId, { getContext, runStep })` 暴露状态快照与语义动作；未命中步骤回退到通用 DOM 操作（点击/确认弹窗/简单表单），运行时卸载时按引用身份注销，避免旧页面闭包被复用。

## 2. 功能地图

**全局悬浮智能助手（任意后台页面可用，需 `assistant:view`）**

| 能力 | 入口 | 说明 |
| --- | --- | --- |
| 智导 | 助手对话框 / 推荐问题 | 自然语言导航与筛选：打开页面、按条件筛选、查看详情；步骤时间线实时展示，查询类自动执行 |
| 智操 | 助手对话框 | 新增/修改/删除客户、工单、用户、角色、部门、字典等；先出「待确认」卡片，确认后才执行，支持取消/中止/权限拦截 |
| 智问 | 助手对话框 | 结合当前页面上下文问答；`data_query` 结果在面板内出图表/表格卡片，支持切换视图与导出指令 |

**后台业务（主轴，通用后台功能）**

| 菜单 | 路由 | 能力 |
| --- | --- | --- |
| 概览 | `/dashboard` | 业务概览：客户总数、工单总数/进行中/总金额、近 7 天工单趋势、工单状态分布、最近工单；附带智能助手使用统计与服务状态 |
| 客户管理 | `/customers` | 客户列表（关键字/区域筛选）、新增/编辑/删除、关联工单数（存在工单时禁止删除） |
| 工单管理 | `/tickets` | 工单列表（关键字、状态、分类、优先级筛选）、新建/编辑/删除，关联客户、金额与创建日期 |
| 系统管理 → 用户管理 | `/system/users` | 用户 CRUD（bcrypt）、角色与部门分配、状态与重置密码 |
| 系统管理 → 角色权限 | `/system/roles` | 角色 CRUD 与分组权限勾选（admin 固定 `*`，删除受内置/在用保护） |
| 系统管理 → 菜单管理 | `/system/menus` | 后端驱动菜单树 CRUD（类型/路由/组件/权限码/排序，循环与子级保护） |
| 系统管理 → 部门管理 | `/system/departments` | 部门树 CRUD（编码/负责人/状态/用户数，下级与在用保护） |
| 系统管理 → 字典管理 | `/system/dicts` | 字典类型与字典项两级维护（工单状态/优先级/分类、客户区域预置） |
| 系统管理 → 操作日志 | `/system/logs` | 增删改操作审计（时间/用户/模块/动作/路径/状态码/耗时/IP，关键字/模块/方法筛选） |

**智能中心（支撑能力，二级菜单；助手调试台仅管理员可见）**

| 菜单 | 路由 | 能力 |
| --- | --- | --- |
| 会话与记录 | `/conversations` | 会话管理（查看/删除/批量删除）、问答记录检索、问数审计（SQL 草案/实际执行 SQL/守卫状态/行数/截断） |
| 知识库 | `/kb` | 前端工作流 KB（16 模块 / 64 工作流）+ 后端数据库 KB + 校验状态 |
| 工作流管理 | `/workflows` | 前端工作流 KB 只读浏览：模块分组、统计图、筛选、步骤、`params_schema` 与写工作流权限码 |
| 工具与契约 | `/tools` | 工具详情；4 份契约文档（优先 `LAB_ROOT/contract`，否则内置快照） |
| 模型与转发 | `/models` | 模型档位登记（API Key 只写不读）、启用切换、转发器 `/healthz` 探活 |
| 评测与追踪 | `/evals` | 接入外部 `LAB_ROOT` 后浏览其 `evals/results/*.json` 结果对比与 `logs/runs/*.jsonl` Trace；本仓库与 webagent-lab 均不内置评测资产 |
| 助手调试台 | `/assistant` | 统一流在线调试、SSE 帧可视化、原始帧时间线、上下文构造、历史会话（`assistant:debug`，管理员） |

按钮级权限通过 `v-permission` 与网关服务端二次校验共同保证；`/admin-api/*` 反代同样要求有效 JWT。
所有增删改接口自动写入操作日志（不保存请求体）。

## 3. 快速开始

环境要求：Go ≥ 1.26.5（对齐 `gateway/go.mod`）、Node ≥ 20.19、Python ≥ 3.11（开发用 3.14）。
全栈联调还需要同级的开源 lab 仓库（`webagent-lab`，见 [docs/FULL-STACK.md](docs/FULL-STACK.md)）或 Docker Compose。

```bash
cp .env.example .env
# 可选：修改 JWT_SECRET；接入 lab 时填写 LAB_BASE_URL / AGENT_API_KEY / LAB_ROOT
```

### 方式 A：一键启动（推荐）

```bash
# 准备控制面虚拟环境（首次）
python3 -m venv control/.venv
control/.venv/bin/pip install -r control/requirements-dev.txt

# 准备前端依赖（首次）
(cd web && npm install)

# 启动三件套：网关 :8080、控制面 :8081、Vite :5666
./scripts/dev.sh
```

> 在不支持符号链接的共享目录/文件系统上，请用 `npm install --no-bin-links`；
> `web/package.json` 的脚本已直接通过 `node node_modules/...` 调用二进制，无需 `.bin`。
> 也可用环境变量 `PYTHON_BIN` / `GO_BIN` 指定解释器与 Go 可执行文件。

打开 <http://127.0.0.1:5666>，使用演示账号登录：

| 账号 | 密码 | 角色 | 说明 |
| --- | --- | --- | --- |
| `admin` | `admin123` | 管理员（`*`） | 全部菜单与操作 |
| `operator` | `operator123` | 运维观察员 | 后台业务与智能中心只读浏览；不可管理业务/系统、无会话删除、无助手调试台 |

> 首次启动网关会自动建库并打印种子账号提示；JWT 密钥、账号密码请在正式部署前修改。

### 方式 C：全栈启动（前端 + 后端 + lab，推荐用于联调）

仓库自带全栈编排，同时启动 **lab app (:8010) + lab forwarder (:18200) + Go 网关 (:8080) + 控制面 (:8081) + 前端**。

**C1. Docker Compose（MySQL + 四个服务）**

```bash
cp .env.full.example .env.full
# 编辑 .env.full：设置 JWT_SECRET、AGENT_API_KEY、FORWARDER_API_KEY、数据库密码、
# LAB_ROOT（webagent-lab 检出目录的绝对路径）以及模型端点
docker compose -f deploy/docker-compose.full.yml --env-file .env.full up -d --build
curl -fsS http://127.0.0.1:8080/api/healthz
docker compose -f deploy/docker-compose.full.yml --env-file .env.full down
```

**C2. 本地脚本（SQLite 零依赖，不构建容器）**

```bash
cp .env.full.example .env.full
# 编辑 .env.full：设置密钥与 LAB_ROOT；准备 lab 依赖：
#   cd "$LAB_ROOT" && python3 -m venv .venv && .venv/bin/pip install -r app/requirements.txt
./scripts/dev-full.sh
```

打开 <http://127.0.0.1:5666>。如果暂时没有真实模型，可先用本地 OpenAI 兼容 mock 启动 forwarder 上游：

```bash
python tests/e2e/mock_openai.py          # 默认监听 127.0.0.1:18090/v1
# 并在 .env.full 中设置 OPENAI_BASE_URL=http://127.0.0.1:18090/v1
```

部署完成后的 API/链路冒烟：`BASE_URL=http://127.0.0.1:8080 python tests/e2e/smoke_deployed.py`。
完整环境变量、端口与 model endpoint 说明见 [docs/FULL-STACK.md](docs/FULL-STACK.md)。

### 方式 B：分别启动

```bash
# 1) 网关（在仓库根目录执行，保证相对路径 data/ web/dist 生效）
(cd gateway && go build -o ../data/webagent-gateway ./cmd/gateway) && ./data/webagent-gateway

# 2) 控制面
control/.venv/bin/python -m uvicorn app.main:app --app-dir control --host 127.0.0.1 --port 8081

# 3) 前端开发服务器（/api → 网关 :8080，/admin-api → 网关 :8080 → 控制面 :8081）
cd web && npm run dev
```

### 生产构建（单端口托管）

```bash
(cd web && npm run build)          # 产出 web/dist
# 网关启动时检测 WEB_DIST_PATH（默认 web/dist），未命中 /api 与 /admin-api 的 GET 请求回退到 index.html
# /admin-api/* 由网关反向代理至 CONTROL_BASE_URL（默认 http://127.0.0.1:8081）
```

## 4. 两种运行模式

### 4.1 离线演示模式（默认，`LAB_BASE_URL` 为空）

无需 lab 与模型即可完整体验：

- 任意问题 → 网关流式输出离线演示说明（同样落会话与问答记录）
- 发送 **「演示问数」** → 走完整的 `data_query` 守卫链路：草案、表结构与种子数据均来自生成产物 `assets/runtime/offline-demo.json` → 白名单/只读/列/ LIMIT 探测/脱敏列 → 查询内置 SQLite 演示库（`data/demo.db`）→ `data_result` 表格 + 问数审计
- 服务状态面板显示「离线演示模式」

### 4.2 接入 lab（`LAB_BASE_URL=http://127.0.0.1:8010`）

在 `.env` 中设置：

```dotenv
LAB_BASE_URL=http://127.0.0.1:8010
AGENT_API_KEY=<lab 的 AGENT_API_KEY，仅服务端持有>
LAB_ROOT=/path/to/webagent-lab   # 可选：启用评测/Trace/实时契约
```

网关会把 `POST /api/assistant/stream` 中继到 `LAB_BASE_URL/v1/assistant/stream`。问数（`data_query`）要在你的数据源上闭环，还需要：

1. 让 lab 的 `config/webagent.yaml` 将 `backend_kb_dir` 指向你的后端 KB（本仓库提供示例：`assets/knowledge/backend-kb`），并让 lab 的模型/转发器可用；
2. 在网关配置与后端 KB 一致的数据源与白名单（见 §5）。

> 内置示例资产描述的是演示业务表 `demo_tickets` / `demo_customers`；接入真实业务时替换 `assets/knowledge/` 或通过 `KB_ROOT` 指向自己的知识库目录。

## 5. 通用只读 SQL 守卫（网关内置）

`gateway/internal/dataquery` 对 lab 产出的 SQL 草案实行**零信任**复核：

| 环节 | 规则 |
| --- | --- |
| 语句形态 | 仅允许单条 `SELECT` / `WITH … SELECT`；拒绝多语句、写关键字（INSERT/UPDATE/DELETE/DROP/ALTER/CREATE/TRUNCATE/GRANT/REPLACE INTO/INTO OUTFILE/PRAGMA/ATTACH/CALL 等）、MySQL 可执行注释 `/*!` |
| 表白名单 | 解析 `FROM`/`JOIN`/逗号连接（含子查询、派生表、CTE；`EXTRACT(… FROM …)` 等函数语法不误判），真实表必须在 `DATA_QUERY_ALLOWED_TABLES` 内；并且必须已被 `data_query.tables` 声明（table_set 校验） |
| 列策略 | `DATA_QUERY_DENY_COLUMNS` 命中即拒绝；`DATA_QUERY_MASK_COLUMNS` 命中的列在结果中自动脱敏（如 `138****8000`） |
| 行数上限 | 无 `LIMIT` 时自动追加 `LIMIT maxRows+1` 探测截断；已有 `LIMIT` 必须是数字字面量且 ≤ `maxRows+1`，否则拒绝；实际返回超过 `maxRows` 标记 `truncated` 并截断 |
| 结果形状 | 实际列数/列名必须与 `data_query.columns[].name` 一致，否则拒绝 |
| 执行 | 独立超时（默认 10s）、只读连接；NULL 归一为空串，单元格仅 string/number；每次执行写 `compose_audits`（SQL 草案、实际执行 SQL、守卫状态、行数、截断、耗时） |
| 隐私 | 问数结果行只发前端与（≤50 行脱敏样本）可视化合成，不写入网关数据库、不打印日志 |

配置项（`.env.example`）：

```dotenv
DATA_QUERY_DRIVER=sqlite            # sqlite（默认演示库）| mysql
DATA_QUERY_DSN=data/demo.db         # 或 MySQL DSN：user:pass@tcp(127.0.0.1:3306)/dbname?parseTime=true
# 未设置时从生成产物 assets/runtime/data-policy.json 读取允许表与脱敏列；环境变量可覆盖
# DATA_POLICY_PATH=assets/runtime/data-policy.json
# DATA_QUERY_OFFLINE_DEMO_PATH=assets/runtime/offline-demo.json
# DATA_QUERY_ALLOWED_TABLES=<逗号分隔表名>
# DATA_QUERY_DENY_COLUMNS=password,secret,token,id_card
# DATA_QUERY_MASK_COLUMNS=<逗号分隔脱敏列名>
DATA_QUERY_MAX_ROWS=1000
DATA_QUERY_TIMEOUT_SECONDS=10
```

## 6. 配置项

| 变量 | 默认 | 说明 |
| --- | --- | --- |
| `GATEWAY_ADDR` | `:8080` | 网关监听地址 |
| `GATEWAY_DB_DRIVER` | `sqlite` | 平台库驱动：`sqlite`（零依赖）或 `mysql`（部署） |
| `GATEWAY_DB` / `GATEWAY_DSN` | `data/gateway.db` / 空 | SQLite 路径 / MySQL DSN（driver=mysql 必填） |
| `JWT_SECRET` | 开发默认值（启动告警） | **共享部署必须修改** |
| `DEMO_QUERY_ENABLED` | `false` | 接入 lab 时仍允许「演示问数」走本地守卫（便于无模型环境验收） |
| `RECOMMEND_QUESTIONS_PATH` | `assets/knowledge/recommend/questions.json` | 生成器产出的推荐问题资产 |
| `DATA_POLICY_PATH` | `assets/runtime/data-policy.json` | 生成的白名单/脱敏列策略资产（env 未显式设置时使用） |
| `DATA_QUERY_OFFLINE_DEMO_PATH` | `assets/runtime/offline-demo.json` | 生成的离线演示表结构、种子行与演示问数草案 |
| `CONTROL_BASE_URL` | `http://127.0.0.1:8081` | 网关反代 `/admin-api/*` 的目标 |
| `LAB_BASE_URL` | 空（离线演示） | lab 地址，如 `http://127.0.0.1:8010` |
| `AGENT_API_KEY` | 空 | 网关调 lab 的 Bearer 密钥（`/v1/assistant/stream`、`/v1/data/visualize`、`/v1/asr/transcribe`） |
| `LAB_TIMEOUT_SECONDS` | `180` | 单轮统一流上游超时 |
| `WEB_DIST_PATH` | `web/dist` | 前端构建产物目录（存在则由网关托管） |
| `CONTROL_PORT` / `CONTROL_DB` | `8081` / `data/control.db` | 控制面端口与 SQLite 库（模型档位） |
| `CONTROL_DB_DRIVER` / `CONTROL_DSN` | `sqlite` / 空 | 控制面库驱动与 MySQL DSN（`mysql://user:pass@host:port/db`） |
| `KB_ROOT` | `assets/knowledge` | 知识库资产根目录（`frontend-kb/`、`backend-kb/`） |
| `LAB_ROOT` | 空 | webagent-lab 检出目录；配置后启用评测、Trace 与实时契约 |
| `FORWARDER_BASE_URL` | `http://127.0.0.1:18200` | 控制面探活转发器 `/healthz` 的地址 |

**安全约定**：浏览器只与网关通信并携带登录 JWT；`AGENT_API_KEY`、`FORWARDER_API_KEY`、模型密钥只存在于服务端环境变量或本地被忽略的配置文件中。仓库内不含任何真实凭据；`.env`、`data/`、`logs/`、`*.db` 均已在 `.gitignore` 中。

## 7. 仓储结构

```text
.
├── LICENSE / NOTICE / README.md / .env.example
├── assets/
│   ├── knowledge/frontend-kb/       # 生成产物：前端工作流 KB（16 模块 / 64 工作流）
│   ├── knowledge/backend-kb/        # 生成产物：后端库 KB（demo_ticket）+ 工具目录
│   ├── knowledge/recommend/         # 生成产物：推荐问题 questions.json
│   ├── runtime/                     # 生成产物：data-policy.json（守卫策略）与 offline-demo.json（离线演示数据）
│   └── contracts/                   # lab 契约 JSON Schema 快照（assistant-stream 1.4.0-core 等 4 份）
├── kb-src/backend/modules.json      # 后端 KB 模块配置（表来自 db/schema 源）
├── kb-src/recommend.json            # 推荐问题补充条目（演示问数、业务问数示例）
├── kb-src/offline_demo.json         # 离线演示问数草案（SQL/列/标题）
├── db/schema/demo_tables.json       # 演示业务表结构（DDL/后端 KB 事实源，mask 标记脱敏列）
├── db/schema/demo_seed.json         # 确定性演示种子行（MySQL 种子与离线 SQLite 共同事实源）
├── deploy/                          # docker-compose.{full,vm}.yml、Dockerfile.{gateway,control}、MySQL 初始化脚本
├── docs/                            # FULL-STACK.md 全栈启动与 VM-DEPLOYMENT.md 部署说明
├── tests/                           # 测试、E2E 冒烟、可选 mock OpenAI 服务与人工验证清单
├── gateway/                         # Go 运行时网关
│   ├── cmd/gateway/main.go
│   └── internal/
│       ├── app/                     # 鉴权/菜单/SSE 中继/业务 CRUD/系统管理/操作日志/反代/静态托管
│       ├── config/                  # 环境变量 + .env 加载
│       ├── schema.go                # 平台表 DDL（SQLite / MySQL 双驱动）
│       └── dataquery/               # 通用只读守卫、执行器、资产驱动的离线演示加载器与单测
├── control/                         # FastAPI 控制面（KB/契约/模型档位/评测/Trace）
├── web/                             # Vue 3 管理台（ant-design-vue）
│   ├── src/
│   │   ├── agent/                   # 模块注册表（KB 事实源）、toolRegistry、页面运行时与 workflowExecutor
│   │   ├── components/AssistantDock.vue # 全局悬浮助手（智导/智操/智问）
│   │   ├── store/assistant.ts       # 助手会话、帧处理、工作流计划/确认/执行状态
│   │   ├── api/, components/, layouts/, router/, utils/, views/
│   │   └── views/{dashboard,customers,tickets,system/*,assistant,conversations,workflows,kb,tools,models,evals}
│   └── tests/                       # workflowExecutor 纯 JS 单测（node --test）
├── scripts/
│   ├── dev.sh / dev-full.sh / deploy-vm.sh / test-all.sh
│   ├── deploy_vm_env.py
│   ├── kb/                          # generate_all.py（--check 门禁）+ read_frontend_registry.mjs
│   └── db/{init_demo_mysql,verify_demo_mysql}.py
└── tests/{kb/,e2e/,WINDOWS-VALIDATION-CHECKLIST.md}
```

## 8. 开发与测试

```bash
# Go 守卫/执行器单测 + 编译
(cd gateway && go test ./... && go build ./...)

# 控制面测试
control/.venv/bin/python -m pytest control/tests -q

# 前端执行器/注册表单测（Node 20+ 内置 node:test，无额外依赖）
node --test web/tests/*.test.mjs

# 前端类型检查与生产构建
(cd web && npm run type-check && npm run build)
```

## 9. 第三方参考与声明

- 后台架构设计（侧边栏布局、后端驱动菜单、动态路由、Access 权限、请求封装）受 [vue-vben-admin](https://github.com/vbenjs/vue-vben-admin)（MIT）启发，**本项目为独立全新实现，未直接复制或引入其源码**，版权与许可证见 [LICENSE](LICENSE) / [NOTICE](NOTICE)。
- 统一流契约与运行期行为对齐配套仓库 `webagent-lab` 的 `contract/assistant-stream.schema.json` 等契约；`assets/contracts/` 为便于独立运行的快照，配置 `LAB_ROOT` 后控制面优先读取 lab 实时文件。
- 示例知识库、工具目录与演示数据均为虚构演示内容，不含任何真实业务数据。
- 全栈联调所用 lab 为独立仓库 `webagent-lab`，与 Console 侧无业务硬编码约束一致。

## 10. Roadmap（后续版本）

- 工作流审核节点配置与全局加载时长
- 语音输入（网关 `/api/asr` 已就绪，前端长按录音待接入）
- 悬浮助手多会话历史加载与跨页对话恢复
- 多用户并发压测与更细粒度的部门数据权限


## 11. MySQL 部署（VM）

- 平台库与控制面均支持 MySQL 8（默认 SQLite 便于零依赖试跑）。
- `deploy/docker-compose.vm.yml` 启动独立 `webagent-mysql`（`127.0.0.1:3307`，卷 `webagent_console_mysql_data`），
  包含 `webagent_console`（平台表 + 模型档位）与 `webagent_demo`（演示业务库）。
- `python scripts/kb/generate_all.py` 由 `db/schema/demo_tables.json` 同时生成演示库 DDL/种子与后端 KB，
  避免数据库与 KB 漂移；`deploy/mysql/generated/*.sql` 由 `scripts/db/init_demo_mysql.py` 幂等应用。
- 一键部署脚本 `scripts/deploy-vm.sh`：生成 VM 本地凭据文件、启动 MySQL、校验 KB、构建网关与前端（VM 本地暂存目录）、
  启动 systemd 用户服务 `webagent-gateway` / `webagent-control`。详见 [docs/VM-DEPLOYMENT.md](docs/VM-DEPLOYMENT.md)。

## 12. 知识库生成管线

```bash
python scripts/kb/generate_all.py            # 重新生成 24 个产物（前后端 KB、推荐问题、演示库 SQL、运行时策略/离线演示资产）
python scripts/kb/generate_all.py --check    # CI 门禁：产物与事实源逐字节一致
```

- 前端：**代码即事实源** —— `web/src/agent/modules/*.js` 由各页面导入并 `registerModule(...)` 注册，`web/src/agent/registry.js` 汇总；生成器经 `read_frontend_registry.mjs` 读取（需 Node）→ `assets/knowledge/frontend-kb`（16 模块 / 64 工作流，校验路由存在于网关菜单种子、视图文件存在并调用 registerModule、workflow id 唯一、步骤 selector / form id 能在视图源码中找到、每个非查询工作流必须声明 `permission`）。
- 后端：`db/schema/demo_tables.json` + `db/schema/demo_seed.json` + `kb-src/backend/modules.json` + `kb-src/offline_demo.json` → `assets/knowledge/backend-kb` + `deploy/mysql/generated/*.sql` + `assets/runtime/{data-policy,offline-demo}.json`。
- 推荐问题：由带 `featured` 标记的工作流 + `kb-src/recommend.json` 补充条目派生到 `assets/knowledge/recommend/questions.json`，网关按 RBAC 与运行模式过滤。
- 产物与 lab 的 loader（`workflow_kb` / `backend_kb`）以及 `apps/console` 应用档案兼容；工作流 `params_schema` 与写权限码随 KB 一起被模型匹配、前端执行器共同消费；禁止手改生成产物。

## 13. 测试体系

```bash
scripts/test-all.sh                                  # KB 门禁 + JS 执行器 6 项 + Python 18 项 + Go 测试（app 集成测试含业务/系统 CRUD）
SMOKE_DEPLOYED=1 scripts/test-all.sh                 # 追加已部署环境冒烟（tests/e2e/smoke_deployed.py）
(cd "${LAB_ROOT:-../webagent-lab}" && .venv/bin/python -m agent.apps --check)   # 或容器内执行
```

- Go：`gateway/internal/dataquery`（守卫/执行器）+ `gateway/internal/app`（鉴权/RBAC/演示流/问数审计/mock lab 中继/失败分支）。
- Node：`web/tests/workflowExecutor.test.mjs` 覆盖占位符解析、参数校验/清空、运行时优先与 DOM 回退、未授权导航拦截、中止、权限码完整性与 16/64 注册表不变量。
- Python：`control/tests`（控制面 API）+ `tests/kb`（KB 确定性生成、写权限、步骤表单 id 与结构校验、生成资产派生一致性、通用链路零业务硬编码守卫）。
- E2E：`tests/e2e/smoke_deployed.py` 可对任意已部署网关运行（兼容模型可用/不可用两种分支）；Step 3 另外用**确定性 mock 运行时**在临时网关 + 真实浏览器中验证了悬浮助手全链路（智导筛选、智操客户/工单/用户/角色/部门确认执行、清空筛选、权限拦截、智问图表与视图切换、补问/不支持、知识库/工具工作流），不依赖付费模型。

## 14. 接入 lab（无业务硬编码）

- lab 仓库只保留 `apps/console` 与一个通用 `apps/demo` 示例；`apps/console` 使用核心契约与零业务提示词片段，KB 资产由 Console 侧生成并挂载。
- `apps/console/app.yaml` 提供独立 `CONSOLE_API_KEY`、零提示词片段（使用通用提示词）、核心契约
  `agent/contracts/assistant-stream.core.json`（仅 `question/history/context`），KB 指针由
  `CONSOLE_WORKFLOW_KB_DIR` / `CONSOLE_BACKEND_KB_DIR` 指定（容器默认 `/console/assets/knowledge/...`）。
- 网关以 `AGENT_API_KEY=<CONSOLE_API_KEY>` 调用 lab；`authorized_paths` 仍由网关按 RBAC 菜单覆写注入。
- 统一流的 `data_query` 与 `/v1/data/visualize` 均按当前应用 profile 的 `backend_kb_dir` 加载后端 KB；
  `demo-query` / `ticket-status-stats` 推荐问题来自 `kb-src/recommend.json` 与生成资产。
- 通用链路零业务硬编码：lab 骨架、网关中继/守卫/配置/离线演示加载器、控制面、前端助手运行时与组件、
  KB 生成器与部署脚本均不含业务表/列/页面名；业务内容只存在于业务页面/模块描述、`web/src/views`、
  `gateway/internal/app/{business,dashboard}.go`、`db/schema/*.json`、`kb-src/*.json` 与生成产物。
  `tests/kb/test_kb_generation.py::test_generic_runtime_and_generators_have_no_business_hardcoding` 自动扫描通用层防止回归。

## 15. 浏览器端人工验证

部署或全栈启动完成后，浏览器打开 `http://127.0.0.1:8080`（本地 `dev-full.sh` 默认打开 `http://127.0.0.1:5666`）。
逐项验证步骤、预期结果与问题回报模板见 [tests/WINDOWS-VALIDATION-CHECKLIST.md](tests/WINDOWS-VALIDATION-CHECKLIST.md)。
