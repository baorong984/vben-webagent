// 前端模块与动作描述（页面 import 并 registerModule；同时是前端 KB 生成器的事实源）。
const module = {
  "module": "system-logs",
  "title": "操作日志",
  "routePath": "/system/logs",
  "component": "system/logs/index",
  "permission": "system:log:view",
  "description": "操作日志页面（路由 /system/logs）。查看后台增删改操作的审计日志，支持按关键字、模块与请求方法筛选。",
  "capabilities": [
    "按关键字/模块/请求方法筛选操作日志",
    "查看操作人、模块、动作、路径、状态码、耗时与 IP"
  ],
  "actions": [
    {
      "name": "queryLogs",
      "description": "筛选操作日志",
      "params": [
        "keyword",
        "module",
        "method"
      ]
    }
  ],
  "apis": [
    "GET /api/system/logs"
  ],
  "fields": [
    {
      "name": "keyword",
      "type": "string",
      "description": "用户名或路径关键字"
    },
    {
      "name": "module",
      "type": "string",
      "description": "业务模块名称"
    },
    {
      "name": "method",
      "type": "string",
      "description": "HTTP 方法"
    }
  ],
  "workflows": [
    {
      "id": "open_system_logs",
      "name": "打开操作日志",
      "description": "跳转到操作日志页面（/system/logs）",
      "crud": "query",
      "keywords": [
        "操作日志",
        "审计日志",
        "操作记录"
      ],
      "steps": [
        {
          "type": "navigate",
          "params": {
            "path": "/system/logs"
          },
          "description": "跳转至「操作日志」页面"
        }
      ]
    },
    {
      "id": "system_logs__query",
      "name": "筛选操作日志",
      "description": "按关键字、模块或请求方法筛选操作日志",
      "crud": "query",
      "keywords": [
        "筛选操作日志",
        "查询操作日志",
        "查看审计日志"
      ],
      "params_schema": {
        "keyword": {
          "type": "string",
          "description": "用户名、模块或路径关键字",
          "required": false
        },
        "module": {
          "type": "string",
          "description": "模块名称",
          "required": false,
          "enum": [
            "客户管理",
            "工单管理",
            "用户管理",
            "角色权限",
            "菜单管理",
            "部门管理",
            "字典管理"
          ]
        },
        "method": {
          "type": "string",
          "description": "请求方法",
          "required": false,
          "enum": [
            "POST",
            "PUT",
            "DELETE"
          ]
        }
      },
      "steps": [
        {
          "type": "navigate",
          "params": {
            "path": "/system/logs"
          },
          "description": "跳转至「操作日志」页面"
        },
        {
          "type": "form_fill",
          "params": {
            "form": "log-filter",
            "field": "keyword",
            "value": "{{keyword}}"
          },
          "description": "填写关键字"
        },
        {
          "type": "form_fill",
          "params": {
            "form": "log-filter",
            "field": "module",
            "value": "{{module}}"
          },
          "description": "选择模块"
        },
        {
          "type": "form_fill",
          "params": {
            "form": "log-filter",
            "field": "method",
            "value": "{{method}}"
          },
          "description": "选择请求方法"
        },
        {
          "type": "click",
          "params": {
            "selector": "log-search"
          },
          "description": "点击查询"
        }
      ]
    }
  ]
};

export default module;
