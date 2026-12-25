// 前端模块与动作描述（页面 import 并 registerModule；同时是前端 KB 生成器的事实源）。
const module = {
  "module": "knowledge-base",
  "title": "知识库",
  "routePath": "/kb",
  "component": "kb/index",
  "permission": "kb:view",
  "description": "知识库页面（路由 /kb）。总览前端工作流 KB 与后端数据库 KB 的元数据、校验状态、模块详情与表结构。",
  "capabilities": [
    "查看双知识库版本、生成时间与校验结果",
    "查看前端模块的能力、动作与工作流清单",
    "查看后端模块接口、权限码与表字段结构"
  ],
  "actions": [
    {
      "name": "viewFrontendModule",
      "description": "查看前端工作流 KB 模块详情",
      "params": [
        "module"
      ]
    },
    {
      "name": "viewBackendModule",
      "description": "查看后端数据库 KB 模块详情",
      "params": [
        "module"
      ]
    }
  ],
  "apis": [
    "GET /admin-api/kb/status",
    "GET /admin-api/kb/frontend",
    "GET /admin-api/kb/backend"
  ],
  "fields": [
    {
      "name": "module",
      "type": "string",
      "description": "知识库模块名"
    }
  ],
  "workflows": [
    {
      "id": "open_kb",
      "name": "打开知识库",
      "description": "跳转到知识库页面（/kb）查看双知识库资产",
      "crud": "query",
      "keywords": [
        "知识库",
        "打开知识库",
        "KB",
        "双知识库"
      ],
      "steps": [
        {
          "type": "navigate",
          "params": {
            "path": "/kb"
          },
          "description": "跳转至「知识库」页面"
        }
      ]
    },
    {
      "id": "kb__view_frontend_module",
      "name": "查看前端 KB 模块详情",
      "description": "查看指定前端工作流 KB 模块的能力、动作与工作流",
      "crud": "query",
      "keywords": [
        "查看前端知识库",
        "前端 KB 模块",
        "工作流知识库模块"
      ],
      "params_schema": {
        "module": {
          "type": "string",
          "description": "前端模块名，例如 assistant-playground",
          "required": true
        }
      },
      "steps": [
        {
          "type": "navigate",
          "params": {
            "path": "/kb"
          },
          "description": "跳转至「知识库」页面"
        },
        {
          "type": "click",
          "params": {
            "selector": "frontend-module-view-{{module}}"
          },
          "description": "点击对应前端模块的查看按钮"
        }
      ]
    },
    {
      "id": "kb__view_backend_module",
      "name": "查看后端 KB 模块详情",
      "description": "查看指定后端数据库 KB 模块的表结构与权限码",
      "crud": "query",
      "keywords": [
        "查看后端知识库",
        "后端 KB 模块",
        "表结构知识库"
      ],
      "params_schema": {
        "module": {
          "type": "string",
          "description": "后端模块名，例如 demo_ticket",
          "required": true
        }
      },
      "steps": [
        {
          "type": "navigate",
          "params": {
            "path": "/kb"
          },
          "description": "跳转至「知识库」页面"
        },
        {
          "type": "click",
          "params": {
            "text": "后端数据库 KB"
          },
          "description": "切换到「后端数据库 KB」页签"
        },
        {
          "type": "click",
          "params": {
            "selector": "backend-module-view-{{module}}"
          },
          "description": "点击对应后端模块的查看按钮"
        }
      ]
    }
  ]
};

export default module;
