# VM / 服务器部署指南

本指南面向单机部署 WebAgent Console（Go 网关 + FastAPI 控制面 + MySQL + lab）。
如果只需要快速启动，请优先使用 [FULL-STACK.md](FULL-STACK.md) 的 Docker Compose 或
`scripts/dev-full.sh`。

## 1. 部署拓扑

```text
浏览器
  │  HTTP(S) :8080（远程访问时在宿主机/安全组做端口转发，或前置反向代理）
  ▼
Go 网关 :8080  ── 托管 web-dist（SPA 回退）
  ├── /api/*        → 网关自身（JWT/RBAC、SSE 中继、只读 SQL 守卫、会话/审计）
  ├── /admin-api/*  → 反向代理 → FastAPI 控制面 :8081
  ├── MySQL         127.0.0.1:3307（webagent_console / webagent_demo）
  ├── lab app       http://127.0.0.1:8010（Bearer AGENT_API_KEY = lab CONSOLE_API_KEY）
  └── lab forwarder http://127.0.0.1:18200 → OpenAI 兼容上游模型
```

## 2. 资源放置

| 资源 | 建议位置 | 说明 |
| --- | --- | --- |
| 源码 / KB 事实源 / 生成产物 | 仓库检出目录 | 只放文本、生成资产与脚本 |
| 部署根目录 | `$WEBAGENT_DEPLOY_DIR`（默认 `~/work/webagent-console`） | 本地磁盘 |
| 凭据文件 | `<部署根目录>/env/{mysql.env,app.env}`（目录 0700、文件 0600） | 由脚本生成，不打印，不进仓库 |
| 网关二进制 / 前端 dist | `<部署根目录>/{bin,web-dist}` | 由脚本构建并托管 |
| 控制面虚拟环境 | `<部署根目录>/venv` 或 `WEBAGENT_VENV` | FastAPI / PyMySQL |
| MySQL 数据卷 | Docker 命名卷 `webagent_console_mysql_data` | MySQL 8.0 |
| lab 检出目录 | `LAB_ROOT`（默认同级 `../webagent-lab`） | 独立开源分支，含 `apps/console` |

## 3. 一键部署（VM / 单机）

前提：安装 Go ≥ 1.26.5、Node ≥ 20.19、Python ≥ 3.11、Docker Compose，并检出开源
`webagent-lab` 仓库（至少在 lab `.env` 中配置 `CONSOLE_API_KEY` 与模型档位，或由脚本生成
`CONSOLE_API_KEY` 后同步到 lab 运行环境）。

```bash
cd /path/to/vue-vben-admin
LAB_ROOT=/path/to/webagent-lab \
GO_BIN=$(command -v go) \
./scripts/deploy-vm.sh
```

`scripts/deploy-vm.sh` 按顺序执行：

1. 创建/复用控制面 venv；
2. 运行 `scripts/deploy_vm_env.py` 生成非打印密钥文件（`env/mysql.env`、`env/app.env`，并确保 lab `.env`
   存在同一 `CONSOLE_API_KEY`）；
3. `python scripts/kb/generate_all.py --check` 校验生成产物与事实源一致；
4. 启动 `deploy/docker-compose.vm.yml` 的 MySQL，应用并校验生成演示库 DDL/种子；
5. 编译网关二进制到本地部署目录；
6. 构建前端并同步到 `web-dist/`；
7. 写入 systemd 用户服务 `webagent-gateway` / `webagent-control` 并重启；
8. 健康检查 `/api/healthz` 与控制面 `/healthz`。

> lab 容器需要挂载本仓库 `assets/` 到 `/console/assets`（只读），并通过 `CONSOLE_WORKFLOW_KB_DIR`
> / `CONSOLE_BACKEND_KB_DIR` 指向生成的 KB。可直接使用 `deploy/docker-compose.full.yml` 让 lab
> 与前后端一起编排，无需手工维护 lab 容器。

## 4. 运维命令

```bash
export XDG_RUNTIME_DIR="${XDG_RUNTIME_DIR:-/run/user/$(id -u)}"
systemctl --user status webagent-gateway webagent-control
journalctl --user -u webagent-gateway -u webagent-control -n 80 --no-pager
docker compose -p webagent-console -f deploy/docker-compose.vm.yml --env-file "$HOME/work/webagent-console/env/mysql.env" ps
```

### KB 变更

```bash
python scripts/kb/generate_all.py
python scripts/kb/generate_all.py --check
```

### 重置平台库（不影响演示业务库）

```bash
source "$HOME/work/webagent-console/env/mysql.env"
docker exec -e MYSQL_PWD="$MYSQL_ROOT_PASSWORD" webagent-mysql mysql -uroot -e \
  "DROP DATABASE IF EXISTS webagent_console; CREATE DATABASE webagent_console CHARACTER SET utf8mb4 COLLATE utf8mb4_general_ci; GRANT ALL PRIVILEGES ON webagent_console.* TO 'webagent'@'%'; FLUSH PRIVILEGES;"
systemctl --user restart webagent-gateway webagent-control
```

## 5. 模型与 lab 配置要点

- lab `.env` 的 `LLM_PROFILE` 选择模型档位（`local` / `gateway` / `remote27b`）；切换后重启
  lab-forwarder 与 lab-app。
- 网关侧 `LAB_BASE_URL=http://127.0.0.1:8010`、`AGENT_API_KEY=<lab CONSOLE_API_KEY>`；
  控制面 `FORWARDER_BASE_URL=http://127.0.0.1:18200` 用于探活。
- `DATA_POLICY_PATH` / `DATA_QUERY_OFFLINE_DEMO_PATH` 指向生成产物；
  `DATA_QUERY_ALLOWED_TABLES` / `DATA_QUERY_MASK_COLUMNS` 由 `deploy_vm_env.py` 从
  `assets/runtime/data-policy.json` 派生，也可用环境变量覆盖。
- 上游模型欠费、超时或不可用时：管理页面、登录/RBAC、本地「演示问数」（守卫 + 审计）、
  KB/契约/工作流页面仍可用；悬浮助手会返回明确错误帧，不伪造结果。

## 6. 安全边界

- 浏览器只持有登录 JWT，不接触 lab/forwarder 密钥；所有密钥只在服务端环境变量或 0600 文件中。
- 网关日志不记录请求体、Authorization、问题原文；问数结果行不写入平台库、不打印日志。
- 生产部署请配置强 `JWT_SECRET`、随机数据库/lab 密钥，限制 8080 暴露面并启用 TLS/反向代理。
