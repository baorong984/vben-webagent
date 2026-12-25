# 全栈启动与部署（前端 + 后端 + lab）

本仓库负责前端、Go 网关和控制面；智能能力由独立开源仓库 **webagent-lab**（Console-only 开源分支）
提供 lab app（`:8010`）与模型转发器 forwarder（`:18200`）。本文覆盖两种全栈方式：

1. **Docker Compose（推荐部署）**：MySQL + gateway（含前端构建）+ control + lab-app + lab-forwarder。
2. **本地脚本 `scripts/dev-full.sh`（推荐开发）**：SQLite 零依赖，网关/控制面/Vite 全进程启动，同时拉起 lab app + forwarder。

## 1. 前置条件

- 本仓库检出目录，以及同级的 `webagent-lab` 开源分支检出目录（目录名可自定义，通过 `LAB_ROOT` 指定）。
- Docker Compose 方式：Docker Engine + Compose v2。
- 本地脚本方式：Go ≥ 1.26.5、Node ≥ 20.19、Python ≥ 3.11；lab 仓库有可用的 Python 环境（`.venv`）。

```bash
# lab 依赖（本地方式首次执行一次）
cd /path/to/webagent-lab
python3 -m venv .venv
.venv/bin/pip install -r app/requirements.txt
```

## 2. 环境文件

```bash
cp .env.full.example .env.full
chmod 600 .env.full
```

`.env.full` 关键项（不要提交到仓库）：

| 变量 | 说明 |
| --- | --- |
| `LAB_ROOT` | `webagent-lab` 开源分支的**绝对路径** |
| `JWT_SECRET` | 网关 JWT 签名密钥（长随机串） |
| `AGENT_API_KEY` | 网关调用 lab 的 Bearer 密钥；lab 侧以 `CONSOLE_API_KEY` 接收同一值 |
| `FORWARDER_API_KEY` | lab app 调用 forwarder 的 Bearer 密钥 |
| `LLM_PROFILE` | 模型档位：`local` / `gateway` / `remote27b` |
| `OPENAI_BASE_URL` / `MODEL_NAME` / `API_KEY` | `LLM_PROFILE=local` 时的上游模型三件套 |
| `GATEWAY_*` / `REMOTE27B_*` | 选择 `gateway` / `remote27b` 档位时填写对应三件套 |
| `WEBAGENT_HTTP_PORT` | 宿主机映射端口，默认 `8080` |
| `WEBAGENT_MYSQL_PORT` | MySQL 宿主机映射端口，默认 `3307`（仅 Compose） |
| `MYSQL_*` | Compose MySQL 凭据与库名（`webagent_console` + 自动创建/种子 `webagent_demo`） |

`LLM_PROFILE` 与转发器严格按请求 `model` 匹配，模型名不能为空且档位间不可重名。

## 3. Docker Compose 全栈

```bash
docker compose -f deploy/docker-compose.full.yml --env-file .env.full up -d --build
docker compose -f deploy/docker-compose.full.yml --env-file .env.full ps
curl -fsS http://127.0.0.1:8080/api/healthz
```

服务拓扑：

```text
宿主机 :${WEBAGENT_HTTP_PORT:-8080}
   └── gateway (Go, :8080) ── 托管前端构建 + /api + /admin-api
         ├── control (:8081) ── 读 /app/assets/knowledge；MySQL webagent_console
         ├── lab-app (:8010) ── 挂载 /console/assets/knowledge/{frontend,backend}-kb
         │      └── lab-forwarder (:18200) ── 上游 OpenAI 兼容模型
         └── mysql (:3306) ── webagent_console（平台）+ webagent_demo（演示业务）
```

- 首次启动 MySQL 会按 `deploy/mysql/init/01-databases.sh` 与 `deploy/mysql/generated/02,03*.sql`
  自动建库并写入 8 客户 / 24 工单的演示数据。
- lab 镜像由 `LAB_ROOT` 下的 `Dockerfile` 构建；Console 的 KB 资产只读挂载到 `/console/assets`。
- 模型运行在宿主机时，Compose 内可用 `host.docker.internal` 访问；`.env.full` 示例使用
  `OPENAI_BASE_URL=http://host.docker.internal:18140/v1`。
- 停止：`docker compose -f deploy/docker-compose.full.yml --env-file .env.full down`（加 `-v` 会清空数据库卷）。

## 4. 本地脚本全栈（零 Docker 依赖）

```bash
./scripts/dev-full.sh
```

脚本会：

1. 读取 `.env.full`（默认 SQLite 数据库 `data/gateway-full.db` / `data/control-full.db` /
   `data/demo-full.db`）；
2. 把本仓库的 KB 目录通过 `CONSOLE_WORKFLOW_KB_DIR` / `CONSOLE_BACKEND_KB_DIR` 传给 lab；
3. 启动 lab forwarder (:18200) → lab app (:8010) → Go 网关 (:8080) → 控制面 (:8081) → Vite (:5666)；
4. 退出时停止以上子进程；日志写在 `logs/{lab-app,lab-forwarder,gateway,control,web-dev}.log`。

打开 <http://127.0.0.1:5666> 登录（`admin / admin123`、`operator / operator123`）。
端口被占用时可在 `.env.full` 或命令行调整 `GATEWAY_ADDR`、`CONTROL_PORT`、`LAB_APP_PORT`、
`FORWARDER_PORT`、`VITE_PORT`、`WEBAGENT_HTTP_PORT`。

## 5. 没有真实模型时的本地 mock

`tests/e2e/mock_openai.py` 提供一个零依赖的 OpenAI 兼容 mock 服务，用于联调 chat / workflow /
data_query / visualize 链路：

```bash
cp .env.full.example .env.full
# 编辑 .env.full：设置密钥与 LAB_ROOT，并设置：
#   LLM_PROFILE=local
#   OPENAI_BASE_URL=http://127.0.0.1:18090/v1
#   MODEL_NAME=mock-model
#   API_KEY=EMPTY
python tests/e2e/mock_openai.py
./scripts/dev-full.sh
```

mock 规则：普通对话返回固定流式文本；工作流匹配按候选返回 `customers__query` / `tickets__query`；
问数返回 `demo_tickets` 的确定性 SQL 草案；未知输出不伪造业务数据。仅用于本地开发与冒烟。

## 6. 部署后验证

```bash
scripts/test-all.sh                                   # KB 门禁 + 前端/后端/网关单测
BASE_URL=http://127.0.0.1:8080 python tests/e2e/smoke_deployed.py
```

`smoke_deployed.py` 校验：网关健康、前端托管、登录与 RBAC、菜单/推荐问题、业务 CRUD、
本地演示问数（守卫 + 审计）、lab 统一流 SSE（模型不可用时接受 error 帧）、会话记录、控制面反代、
KB/契约/评测与 forwarder 探活。

## 7. 安全与运维提示

- 浏览器只用登录 JWT 调用同源网关；`AGENT_API_KEY` / `FORWARDER_API_KEY` / 模型密钥只在服务端环境变量中。
- `.env.full`、`.env`、`data/`、`logs/`、`*.db` 均已被 `.gitignore` 忽略；不要提交任何真实密钥。
- 更换模型档位后需重启 lab-forwarder（Compose 重新 `up -d` 或重启 `dev-full.sh`）。
- 生产环境请为 `JWT_SECRET`、数据库密码、lab 密钥使用随机值，并配置 TLS /反向代理与网络访问控制。
