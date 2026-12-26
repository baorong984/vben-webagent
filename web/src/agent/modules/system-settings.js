// 前端模块与动作描述（页面 import 并 registerModule；同时是前端 KB 生成器的事实源）。
const module = {
  "module": "system-settings",
  "title": "参数设置",
  "routePath": "/system/settings",
  "component": "system/settings/index",
  "permission": "system:setting:view",
  "description": "系统参数设置页面（路由 /system/settings）。维护安全策略、智能助手治理开关、MCP 写策略与界面参数。",
  "capabilities": [
    "按关键字和分组筛选系统参数",
    "修改内置治理开关与自定义参数",
    "新增或删除自定义参数"
  ],
  "actions": [
    {
      "name": "querySettings",
      "description": "筛选系统参数",
      "params": ["keyword", "group_name"]
    },
    {
      "name": "updateSetting",
      "description": "修改系统参数值",
      "params": ["param_key", "param_value"]
    }
  ],
  "apis": [
    "GET /api/system/settings",
    "POST /api/system/settings",
    "PUT /api/system/settings/{id}",
    "DELETE /api/system/settings/{id}"
  ],
  "fields": [
    { "name": "paramKey", "type": "string", "description": "参数键名" },
    { "name": "paramName", "type": "string", "description": "参数名称" },
    { "name": "paramValue", "type": "string", "description": "参数值" },
    { "name": "groupName", "type": "string", "description": "分组：security / assistant / mcp / ui" }
  ],
  "workflows": [
    {
      "id": "open_system_settings",
      "name": "打开参数设置",
      "description": "跳转到系统参数设置页面（/system/settings）",
      "crud": "query",
      "keywords": ["参数设置", "系统配置", "系统参数", "打开配置"],
      "steps": [
        { "type": "navigate", "params": { "path": "/system/settings" }, "description": "跳转到参数设置页面" }
      ]
    },
    {
      "id": "system_settings__query",
      "name": "筛选系统参数",
      "description": "按关键字或分组筛选系统参数",
      "crud": "query",
      "keywords": ["查询参数", "筛选配置", "MCP 配置项"],
      "params_schema": {
        "keyword": { "type": "string", "description": "参数键名或名称关键字", "required": false },
        "group_name": {
          "type": "string",
          "description": "分组：security / assistant / mcp / ui",
          "required": false,
          "enum": ["security", "assistant", "mcp", "ui"]
        }
      },
      "steps": [
        { "type": "navigate", "params": { "path": "/system/settings" }, "description": "跳转到参数设置页面" },
        { "type": "form_fill", "params": { "form": "setting-filter", "field": "keyword", "value": "{{keyword}}" }, "description": "填写参数关键字" },
        { "type": "form_fill", "params": { "form": "setting-filter", "field": "group_name", "value": "{{group_name}}" }, "description": "选择参数分组" },
        { "type": "click", "params": { "selector": "setting-search" }, "description": "点击查询" }
      ]
    },
    {
      "id": "system_settings__update",
      "name": "修改系统参数",
      "description": "根据参数键名更新参数值（需确认）",
      "crud": "update",
      "permission": "system:setting:manage",
      "keywords": ["修改参数", "更新配置", "切换审批开关", "关闭MCP"],
      "params_schema": {
        "param_key": { "type": "string", "description": "参数键名（如 mcp.enabled）", "required": true },
        "param_value": { "type": "string", "description": "新的参数值", "required": true }
      },
      "steps": [
        { "type": "navigate", "params": { "path": "/system/settings" }, "description": "跳转到参数设置页面" },
        { "type": "click", "params": { "selector": "setting-edit-{{param_key}}" }, "description": "打开参数编辑弹窗" },
        { "type": "form_fill", "params": { "form": "setting-form", "field": "param_value", "value": "{{param_value}}" }, "description": "填写新参数值" },
        { "type": "confirm", "params": { "selector": "setting-save" }, "description": "确认保存参数" }
      ]
    }
  ]
};

export default module;
