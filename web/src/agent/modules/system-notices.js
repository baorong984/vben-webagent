// 前端模块与动作描述（页面 import 并 registerModule；同时是前端 KB 生成器的事实源）。
const module = {
  "module": "system-notices",
  "title": "通知公告",
  "routePath": "/system/notices",
  "component": "system/notices/index",
  "permission": "system:notice:view",
  "description": "通知公告管理页面（路由 /system/notices）。支持发布、编辑、置顶与删除系统公告、业务通知与安全预警。",
  "capabilities": [
    "按关键字、分类与状态检索通知公告",
    "发布新公告并支持置顶",
    "编辑与删除公告"
  ],
  "actions": [
    {
      "name": "queryNotices",
      "description": "筛选通知公告",
      "params": ["keyword", "category"]
    },
    {
      "name": "createNotice",
      "description": "发布通知公告",
      "params": ["title", "category", "level", "content"]
    },
    {
      "name": "deleteNotice",
      "description": "删除通知公告",
      "params": ["title"]
    }
  ],
  "apis": [
    "GET /api/system/notices",
    "POST /api/system/notices",
    "PUT /api/system/notices/{id}",
    "DELETE /api/system/notices/{id}"
  ],
  "fields": [
    { "name": "title", "type": "string", "description": "公告标题" },
    { "name": "category", "type": "string", "description": "分类：system / business / security" },
    { "name": "level", "type": "string", "description": "级别：normal / important / urgent" },
    { "name": "status", "type": "string", "description": "状态：draft / published" }
  ],
  "workflows": [
    {
      "id": "open_system_notices",
      "name": "打开通知公告",
      "description": "跳转到通知公告管理页面（/system/notices）",
      "crud": "query",
      "keywords": ["通知公告", "系统公告", "公告管理", "打开公告"],
      "steps": [
        { "type": "navigate", "params": { "path": "/system/notices" }, "description": "跳转到通知公告页面" }
      ]
    },
    {
      "id": "system_notices__query",
      "name": "筛选通知公告",
      "description": "按关键字或分类筛选通知公告",
      "crud": "query",
      "keywords": ["查询公告", "筛选公告", "安全预警公告"],
      "params_schema": {
        "keyword": { "type": "string", "description": "标题或内容关键字", "required": false },
        "category": {
          "type": "string",
          "description": "公告分类：system / business / security",
          "required": false,
          "enum": ["system", "business", "security"]
        }
      },
      "steps": [
        { "type": "navigate", "params": { "path": "/system/notices" }, "description": "跳转到通知公告页面" },
        { "type": "form_fill", "params": { "form": "notice-filter", "field": "keyword", "value": "{{keyword}}" }, "description": "填写公告关键字" },
        { "type": "form_fill", "params": { "form": "notice-filter", "field": "category", "value": "{{category}}" }, "description": "选择公告分类" },
        { "type": "click", "params": { "selector": "notice-search" }, "description": "点击查询" }
      ]
    },
    {
      "id": "system_notices__create",
      "name": "发布通知公告",
      "description": "新增并发布一条通知公告（需确认）",
      "crud": "create",
      "permission": "system:notice:manage",
      "keywords": ["发布公告", "新增通知", "发通知", "创建公告"],
      "params_schema": {
        "title": { "type": "string", "description": "公告标题", "required": true },
        "category": {
          "type": "string",
          "description": "分类：system / business / security",
          "required": false,
          "enum": ["system", "business", "security"]
        },
        "level": {
          "type": "string",
          "description": "级别：normal / important / urgent",
          "required": false,
          "enum": ["normal", "important", "urgent"]
        },
        "content": { "type": "string", "description": "公告正文内容", "required": false }
      },
      "steps": [
        { "type": "navigate", "params": { "path": "/system/notices" }, "description": "跳转到通知公告页面" },
        { "type": "click", "params": { "selector": "notice-create" }, "description": "点击发布公告" },
        { "type": "form_fill", "params": { "form": "notice-form", "field": "title", "value": "{{title}}" }, "description": "填写公告标题" },
        { "type": "form_fill", "params": { "form": "notice-form", "field": "category", "value": "{{category}}" }, "description": "选择公告分类" },
        { "type": "form_fill", "params": { "form": "notice-form", "field": "level", "value": "{{level}}" }, "description": "选择重要级别" },
        { "type": "form_fill", "params": { "form": "notice-form", "field": "content", "value": "{{content}}" }, "description": "填写公告正文" },
        { "type": "confirm", "params": { "selector": "notice-save" }, "description": "确认发布公告" }
      ]
    },
    {
      "id": "system_notices__delete",
      "name": "删除通知公告",
      "description": "按标题删除指定通知公告（需确认）",
      "crud": "delete",
      "permission": "system:notice:manage",
      "keywords": ["删除公告", "移除通知"],
      "params_schema": {
        "title": { "type": "string", "description": "公告标题", "required": true }
      },
      "steps": [
        { "type": "navigate", "params": { "path": "/system/notices" }, "description": "跳转到通知公告页面" },
        { "type": "form_fill", "params": { "form": "notice-filter", "field": "keyword", "value": "{{title}}" }, "description": "按标题搜索公告" },
        { "type": "click", "params": { "selector": "notice-search" }, "description": "点击查询" },
        { "type": "confirm", "params": { "selector": "notice-delete-{{title}}" }, "description": "确认删除公告" }
      ]
    }
  ]
};

export default module;
