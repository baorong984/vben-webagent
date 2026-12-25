# WebAgent Console 产品应用测试报告

- 报告日期：2026-12-25
- 被测版本：WebAgent Console `v0.3.0`（KB `0.3.0`，16 模块 / 64 工作流）
- 测试模型：宿主机侧本地 9B `qwen3.5-9b-fp8`（OpenAI 兼容网关 `http://<model-gateway>:35080/v1`，lab 档位 `LLM_PROFILE=gateway`）
- 测试入口：`http://127.0.0.1:8080`（端口转发到部署网关）
- 前端构建：`web-dist/index.html` SHA-256 `eb7be922380ee1c828057561db61c13509fd2a74ca06aa808a9220945421634d`（与部署构建暂存及网关实测返回一致）

## 1. 结论摘要

**通过。** 本轮在“无业务硬编码”清理与重新部署之后，对真实 9B 模型与完整产品应用进行了回归验收：

| 测试类别 | 结果 |
| --- | --- |
| 仓库自动化（KB 门禁 + Node + Python + Go） | 全部通过（Node 6 / Python 18 / Go 15 个测试函数；KB 24 个产物一致） |
| 部署态 API / 链路冒烟 | **25 / 25 通过** |
| 浏览器页面烟测（全部 16 个模块） | **24 / 24 通过** |
| 真实 9B 悬浮助手与后台主流程 | **26 / 26 通过** |
| 真实 9B 清空筛选工作流 | **4 / 4 通过** |
| 真实 9B operator RBAC 权限边界 | **6 / 6 通过** |
| 真实 9B 系统管理智能工作流 | **7 / 7 通过** |
| 部署态端到端检查合计 | **92 / 92 通过** |
| 通用链路零业务硬编码守卫 | 通过（自动扫描 + 代码审计） |

真实模型运行期间累计 30 条问答记录全部 `status=ok`（workflow 22 / chat 4 / data_query 4）；4 条问数审计全部 `guard_status=ok`；lab 应用最近 1 小时日志无 ERROR/Traceback。测试结束后平台库测试记录已清空，演示库恢复 `8` 客户 / `24` 工单。

## 2. 测试环境与拓扑

```text
宿主机侧本地 9B 模型网关 http://<model-gateway>:35080/v1 (qwen3.5-9b-fp8)
        ▲
        │ lab / 转发器可达（部署机与 lab 容器实测）
        ▼
部署机
├── lab-app / lab-forwarder (Docker host network :8010 / :18200)
│     └── apps/console profile：prompt_fragments=0，核心契约，KB 指到 Console 资产
├── webagent-gateway (:8080, systemd user active)  ── 托管新前端构建 + /api + /admin-api 反代
├── webagent-control (:8081, systemd user active)
└── webagent-mysql (127.0.0.1:3307, healthy)
      ├── webagent_console（平台库）
      └── webagent_demo（demo_tickets / demo_customers）
        ▲
浏览器 / 自动化 Firefox（端口转发 127.0.0.1:8080 → 部署网关 8080）
```

- 测试方式：真实浏览器（Firefox headless + Selenium）走完整前端与 SSE；网关/API 冒烟脚本；仓库单测与 KB 门禁；`lab-app` 实际调用宿主机侧 9B。
- 凭据边界：浏览器仅使用登录 JWT；不直连 lab；测试脚本与报告不含任何密钥。
- 数据基线：`webagent_demo` 8 客户 / 24 工单，客户名称/工单标题确定性种子；无测试残留。

完整业务清单与人工复核步骤见 `tests/WINDOWS-VALIDATION-CHECKLIST.md`。

## 3. 自动化与静态门禁结果

| 套件 | 结果 | 说明 |
| --- | --- | --- |
| `python scripts/kb/generate_all.py --check` | PASS | 24 个生成文件与事实源逐字节一致（v0.3.0 / 16 模块 / 64 工作流 / 24 个文件） |
| Node 执行器/注册表测试 | **6 / 6** | 占位符解析与类型保留、参数校验/清空、运行时优先与 DOM 回退、未授权导航拦截、中止、写工作流权限与 16/64 不变量 |
| Python 测试（控制面 + KB 管线） | **18 / 18** | 控制面 API；KB 确定性生成、写权限、表单 id、后端 KB 与 schema 对拍、推荐问题、运行时策略/离线演示资产派生、通用链路零业务硬编码守卫 |
| Go 测试（网关） | **PASS** | `gateway/internal/app`、`gateway/internal/dataquery` 全部通过；共 15 个测试函数（守卫/执行器/离线演示/鉴权/RBAC/业务与系统 CRUD/模拟 lab 中继/失败分支） |
| 部署态冒烟 `SMOKE_DEPLOYED=1` | **25 / 25** | 见 §4 |
| 新增零业务硬编码守卫 | PASS | 扫描网关通用层、控制面、前端助手运行时/组件、KB 生成器、部署与 DB 辅助脚本，无业务表/列/页面字面量 |

## 4. 部署态 API 与链路冒烟（25 / 25）

| 分组 | 检查项（全部 PASS） |
| --- | --- |
| 网关与前端 | gateway `/api/healthz`（mode=lab）、`web index served` |
| 认证/RBAC | admin 通配权限、admin 菜单完整、operator 菜单过滤、operator 删除被拒、`/admin-api` 匿名请求被拒 |
| 推荐问题 | `recommend questions from KB asset`（5 个：customers__query / tickets__query / tickets__create / demo-query / ticket-status-stats） |
| 业务 API | `/api/biz/customers`、`/api/biz/tickets` 正常；概览统计与业务统计正常 |
| 演示问数链路 | framing、`data_result`、不下发 `data_query` 原始帧、列/标签正确、`compose_audits` 审计成功（资产驱动草案 + LIMIT 探测） |
| lab 统一流 | SSE framing、真实 9B 回答、会话/问答记录落库 |
| 控制面/转发器 | `/admin-api` 反代控制面状态正常、转发器探活可达 |
| 知识/契约/评测 | 前端 KB 16 模块 / 64 工作流可读、契约可用、评测概览实时可读 |

## 5. 页面烟测（24 / 24，全部 16 模块）

| 模块/路由 | 结果 | 验证点 |
| --- | --- | --- |
| `/dashboard` 概览 | PASS ×2 | 页面加载；业务统计展示 8 客户 / 24 工单 |
| `/customers` 客户管理 | PASS | 页面加载、8 位客户与演示客户可见 |
| `/tickets` 工单管理 | PASS | 页面加载、24 条工单与最新工单行可见 |
| `/system/users` 用户管理 | PASS | 用户列表（admin / operator） |
| `/system/roles` 角色权限 | PASS | 角色列表（管理员 / 运维观察员） |
| `/system/menus` 菜单管理 | PASS | 菜单树与业务菜单项可见 |
| `/system/departments` 部门管理 | PASS | 页面加载正常 |
| `/system/dicts` 字典管理 | PASS | 页面加载正常 |
| `/system/logs` 操作日志 | PASS | 页面加载正常 |
| `/conversations` 会话与记录 | PASS ×3 | 页面加载；问答记录页签、问数审计页签切换正常 |
| `/kb` 知识库 | PASS ×2 | 双 KB 总览；前端 KB v0.3.0 / 模块数 16，校验通过 |
| `/workflows` 工作流管理 | PASS ×2 | 页面加载；64 个工作流可读（如 `customers__create`） |
| `/tools` 工具与契约 | PASS ×2 | 页面加载；切到「契约文档」可读 `assistant-stream` 等契约 |
| `/models` 模型与转发 | PASS ×2 | 页面加载；转发器探活信息可见 |
| `/evals` 评测与追踪 | PASS | 页面加载正常（配置 LAB_ROOT 读取真实评测资产） |
| `/assistant` 助手调试台 | PASS ×2 | 页面加载；推荐问题从 API 加载可见 |

## 6. 真实 9B 模型验收明细（43 / 43）

### 6.1 管理员主流程与悬浮助手（26 / 26）

| 分组 | 检查项 | 结果 / 实测证据 |
| --- | --- | --- |
| 悬浮助手 | FAB 可见 | PASS |
| 悬浮助手 | 头部「WebAgent 助手」、三标签（智导/智操/智问）、当前路由 `/dashboard` | PASS |
| 悬浮助手 | 5 个 KB 推荐问题 chips 全部加载 | PASS（customers__query / tickets__query / tickets__create / demo-query / ticket-status-stats） |
| 悬浮助手 | 推荐标签来自 KB 资产 | PASS（筛选客户、新建工单、统计各状态工单数量、演示问数） |
| 悬浮助手 | 无硬编码快捷示例，占位文案通用 | PASS（无 `.example-chip`；placeholder=`输入问题或操作指令，Enter 发送，Shift+Enter 换行`） |
| 智导 | `打开客户管理` 自动执行 | PASS（约 **1.8s**，自动跳 `/customers`，显示 8 位客户与「星河巡检服务有限公司」） |
| 智问 | 页面上下文问答 `请介绍一下当前页面的客户总数和当前筛选条件` | PASS（回答「客户总数 8」「当前无筛选条件」，基于 `page_context`） |
| 智导 | `筛选华东的客户` 自动执行 | PASS（页面筛选到华东、共 2 位客户、包含「江海智能检测站」） |
| 智操 | 新建客户待确认并提取全部参数 | PASS（温测客户 / 华东 / 13900001111 / 确认执行） |
| 智操 | 确认前不写库 | PASS（API 查询 0 条） |
| 智操 | 确认后客户落库 | PASS（区域、电话正确） |
| 智操 | 编辑客户待确认参数正确 | PASS（温测客户 / 华北） |
| 智操 | 确认后客户更新生效 | PASS（区域华北、电话 13900002222） |
| 智操 | 确认后客户删除生效 | PASS（API 0 条） |
| 智操 | 取消新建客户不落库 | PASS（卡片「已取消」，API 0 条） |
| 智操 | 新建工单待确认展示全部参数 | PASS（标题/客户/分类/状态/优先级/金额） |
| 智操 | 确认后工单落库且字段正确 | PASS（星河巡检、processing、high、¥520） |
| 智操 | 修改工单状态待确认 | PASS（温测工单 → resolved） |
| 智操 | 工单状态更新生效 | PASS（API 返回 resolved） |
| 智操 | 工单删除生效 | PASS（API 0 条） |
| 智问 | 真实 NL→SQL 生成图表与接地解读 | PASS（约 **7.9s**；4 种状态各 6 条、总数 24、图表 + 解读） |
| 智问 | `切换表格视图`（ui_action） | PASS（上一轮结果卡片切到表格 + 提示「已为您切换回表格视图。」） |
| 智问 | 多轮追问 `查一下 processing 状态的工单数量` | PASS（返回 processing 状态工单数量 6） |
| 智问 | `演示问数` 本地只读守卫链路 | PASS（生成「演示工单状态统计」数据卡片） |
| 智问 | 基础闲聊 W-C5 | PASS（正常回答且未产生执行计划） |
| 智导 | `查看前端知识库 customers` | PASS（跳 `/kb` 并打开前端模块 customers 抽屉） |

### 6.2 清空筛选工作流（4 / 4）

| 检查项 | 结果 |
| --- | --- |
| 真实筛选华东客户 → 已筛选 2 位 | PASS |
| `清空客户筛选` → `customers__reset` 自动执行 → 恢复 8 位客户 | PASS |
| `打开工单管理` → `/tickets` 共 24 条 | PASS |
| `清空工单筛选` → `tickets__reset` 自动执行 → 保持 24 条全量 | PASS |

### 6.3 operator RBAC 权限边界（6 / 6）

| 检查项 | 结果 |
| --- | --- |
| operator 登录后可见悬浮助手 FAB | PASS |
| `新建客户…` 工作流被拦为「已阻止」，缺 `biz:customer:manage`，无确认按钮 | PASS |
| 拦截后未写入客户 | PASS（API 0 条） |
| `打开系统用户` 被网关按菜单裁剪 `authorized_paths`，lab 返回「暂不支持该操作」 | PASS（页面不跳 `/system/users`） |
| 未授权导航未生成执行计划 | PASS |
| 允许的只读工作流 `打开客户管理` 正常执行 | PASS（8 位客户） |

### 6.4 系统管理智能工作流（7 / 7）

| 检查项 | 结果 |
| --- | --- |
| 新增角色待确认并正确提取 `assistant_win / 助手角色` | PASS |
| 确认后角色落库 | PASS |
| 删除角色生效 | PASS |
| 新增部门待确认并正确提取 `助手测试部 / AITEST / 张三` | PASS |
| 确认后部门落库 | PASS |
| 删除部门生效 | PASS |
| 操作日志筛选（角色权限 + POST）自动执行到 `/system/logs` | PASS |

测试结束已清理角色/部门（恢复 2 角色 / 4 部门）及测试产生的客户、工单。

## 7. 问数守卫与审计证据

测试期间 `webagent_console.compose_audits` 共 4 条，全部 `guard_status=ok`（平均执行耗时 1.25ms），例如：

- 真实多轮追问生成：`SELECT status, COUNT(*) AS processing_cnt FROM demo_tickets WHERE status = 'processing' GROUP BY status ORDER BY processing_cnt DESC LIMIT 200` → 守卫通过，`row_count=1`，耗时 4ms
- 「演示问数」资产驱动草案：`SELECT status, COUNT(*) AS ticket_count, SUM(amount) AS total_amount FROM demo_tickets GROUP BY status ORDER BY ticket_count DESC, status ASC` → 守卫自动追加 `LIMIT 1001`，`row_count=4`，未截断
- `demo_query` 原始帧未下发浏览器（smoke 验证）；演示问数在 lab 模式下仍可由网关本地守卫执行

测试期间问答记录 30 条全部成功（workflow 22 / chat 4 / data_query 4），无异常记录；operation_logs 11 条均为正常增删改操作；lab 应用日志无错误/异常堆栈。

## 8. 无业务硬编码复核

| 层 | 检查结论 |
| --- | --- |
| lab（Console 路径） | 仅通用 `backend_kb_loader` 注入；`apps/console` 0 提示词槽位、核心契约；`agent.apps --check` 通过；历史 `apps/lai` 已在开源仓库 `webagent-lab` 移除，仅保留 `apps/console` 与通用 `apps/demo` |
| Go 网关通用层（中继/守卫/配置/离线演示加载器） | 无客户/工单表名、页面名；表策略读取 `assets/runtime/data-policy.json`（env 可覆盖），离线演示数据/问数草案读取 `assets/runtime/offline-demo.json` |
| FastAPI 控制面 | 仅读 KB/契约/模型/评测等通用资产，无业务字面量 |
| 前端通用助手 | `workflowExecutor` / `catalog` / `toolRegistry` / `assistant` store / `AssistantDock` / `DataResultCard` / `/assistant` 调试页无业务词；推荐问题来自 API（KB 资产） |
| KB 生成器与部署脚本 | 业务种子在 `db/schema/demo_seed.json`，推荐补充在 `kb-src/recommend.json`，离线问数草案在 `kb-src/offline_demo.json`，脱敏列在 `db/schema/demo_tables.json` 以 `mask` 标记；生成器/部署/DB 脚本无业务字面量 |
| 业务层（按设计保留） | 后台业务页面 `views/{customers,tickets,dashboard}`、模块描述 `web/src/agent/modules/*.js`、`gateway/internal/app/{business,dashboard}.go` 与后台菜单/权限/字典种子、`db/schema/*.json`、`kb-src/*.json` 及生成产物 |

自动回归门禁：`tests/kb/test_kb_generation.py::test_generic_runtime_and_generators_have_no_business_hardcoding`，本轮通过。

## 9. 本轮修复与测试脚本修正

- **部署脚本修正**：`scripts/db/init_demo_mysql.py` 的 `count_rows` 兼容 `verify_demo_mysql.py` 的 DictCursor，修复校验脚本读取行数时的 `KeyError: 0`；重新部署后演示库校验通过（2 张表，`demo_customers=8, demo_tickets=24`）。
- **无新增产品缺陷**：真实 9B 复测所有断言通过。页面烟测中有 3 处为测试脚本预期修正（工单列表默认按 ID 倒序显示最新行；KB 页展示模块数 16、64 工作流总数在工作流管理页；工具与契约页默认在「工具目录」页签需切到「契约文档」），非产品问题。
- **前序修复回归**：无业务硬编码清理、资产驱动策略/离线演示、前端通用占位、推荐问题 API 化、系统管理 CRUD 权限与参数提取均回归通过。

## 10. 遗留说明与建议

1. **模型路由口径**：本地 9B 对含「统计」的句子优先判工作流，因此推荐问数问题采用「查一下…并画柱状图」；含「多少」的页面问题会走 `data_query`，询问页面状态建议用「请介绍一下…」句式（已在验证清单注明）。
2. **lab 骨架边界**：开源仓库 `webagent-lab` 已移除 `apps/lai` 历史应用资产；`apps/console` 无业务提示词、使用核心契约，仅与 `apps/demo` 通用示例并存。
3. **真实模型非确定性**：本轮 43 项真实模型检查全部通过；若重启宿主机侧模型服务，建议等待模型就绪后按 `tests/WINDOWS-VALIDATION-CHECKLIST.md` 复跑 M 节。
4. **测试产物**：截图位于 VM `/tmp/webagent_report_shots/`；测试原始结果 JSON 位于 `/tmp/webagent_report_{admin,pages,system}.json`（临时目录，不随仓库提交）。
5. **数据状态**：平台库测试记录已清空（会话/问答/审计/操作日志均为 0；用户 2 / 角色 2 / 部门 4 / 字典类型 4 / 菜单 18）；演示库 8 客户 / 24 工单。
6. **浏览器端**：需强制刷新（`Ctrl+F5`）加载新构建；当前 `index.html` 哈希与部署构建一致。
7. **本轮未专项覆盖项（非阻塞）**：W-M10 模糊请求补问/不支持候选卡片（既有 mock E2E 已验证）、ASR 语音输入（需音频输入）、上游模型欠费/超时降级（Go 模拟 lab 单测与冒烟错误分支覆盖）；不影响本轮核心产品验收结论。
