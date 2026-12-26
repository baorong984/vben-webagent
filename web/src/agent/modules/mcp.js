// 前端模块与动作描述（页面 import 并 registerModule；同时是前端 KB 生成器的事实源）。
const module = {
  "module": "mcp",
  "title": "MCP 服务",
  "routePath": "/mcp",
  "component": "mcp/index",
  "permission": "mcp:view",
  "description": "MCP Server 管理与调试台（路由 /mcp）。基于前端工作流 KB、后端 P1 只读数据工具与 SQL 守卫动态暴露受 RBAC 管控的 MCP Tools / Resources / Prompts，支持个人令牌签发、调用审计与在线 JSON-RPC 调试。",
  "capabilities": [
    "浏览当前账号可调用的 MCP Tools / Resources / Prompts",
    "签发与吊销 wamcp_ 个人访问令牌",
    "在线调试 MCP JSON-RPC 2.0 端点",
    "审计 MCP 调用日志"
  ],
  "actions": [
    {
      "name": "openMcpConsole",
      "description": "打开 MCP 服务管理页",
      "params": []
    }
  ],
  "apis": [
    "GET /api/mcp",
    "POST /api/mcp",
    "GET /api/mcp/overview",
    "GET /api/mcp/tokens",
    "POST /api/mcp/tokens",
    "DELETE /api/mcp/tokens/{id}",
    "GET /api/mcp/logs"
  ],
  "fields": [
    { "name": "name", "type": "string", "description": "MCP 工具或令牌名称" },
    { "name": "category", "type": "string", "description": "工具类别：builtin / data_tool / workflow" }
  ],
  "workflows": [
    {
      "id": "open_mcp",
      "name": "打开 MCP 服务",
      "description": "跳转到 MCP 服务管理与调试页面（/mcp）",
      "crud": "query",
      "keywords": ["MCP", "MCP服务", "MCP工具", "打开MCP", "外部智能体接入"],
      "steps": [
        { "type": "navigate", "params": { "path": "/mcp" }, "description": "跳转到 MCP 服务页面" }
      ]
    },
    {
      "id": "mcp__switch_tokens",
      "name": "查看 MCP 令牌",
      "description": "打开 MCP 服务页面并切换到访问令牌页签",
      "crud": "query",
      "keywords": ["MCP令牌", "生成MCP密钥", "管理MCP令牌"],
      "steps": [
        { "type": "navigate", "params": { "path": "/mcp" }, "description": "跳转到 MCP 服务页面" },
        { "type": "click", "params": { "text": "访问令牌" }, "description": "切换到访问令牌页签" }
      ]
    },
    {
      "id": "mcp__switch_playground",
      "name": "打开 MCP 调试台",
      "description": "打开 MCP 服务页面并切换到在线调试页签",
      "crud": "query",
      "keywords": ["MCP调试", "测试MCP", "调用MCP工具"],
      "steps": [
        { "type": "navigate", "params": { "path": "/mcp" }, "description": "跳转到 MCP 服务页面" },
        { "type": "click", "params": { "text": "在线调试" }, "description": "切换到在线调试页签" }
      ]
    }
  ]
};

export default module;
