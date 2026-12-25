// 前端模块与动作描述（页面 import 并 registerModule；同时是前端 KB 生成器的事实源）。
const module = {
  "module": "workflow-management",
  "title": "工作流管理",
  "routePath": "/workflows",
  "component": "workflows/index",
  "permission": "workflows:view",
  "description": "工作流管理页面（路由 /workflows）。只读浏览前端工作流 KB：模块分组、统计图、CRUD 筛选、步骤与参数 schema 详情。",
  "capabilities": [
    "按模块、CRUD 类型与关键字筛选工作流",
    "查看各模块工作流数量与 CRUD 分布统计图",
    "查看工作流步骤时间线与 params_schema"
  ],
  "actions": [
    {
      "name": "filterWorkflows",
      "description": "按模块、CRUD 类型与关键字筛选工作流",
      "params": [
        "module",
        "crud",
        "keyword"
      ]
    },
    {
      "name": "openWorkflowDetail",
      "description": "打开工作流详情抽屉",
      "params": [
        "workflow_id"
      ]
    }
  ],
  "apis": [
    "GET /admin-api/kb/frontend/workflows"
  ],
  "fields": [
    {
      "name": "module",
      "type": "string",
      "description": "所属模块名"
    },
    {
      "name": "crud",
      "type": "string",
      "description": "CRUD 类型：query / create / update / delete"
    }
  ],
  "workflows": [
    {
      "id": "open_workflows",
      "name": "打开工作流管理",
      "description": "跳转到工作流管理页面（/workflows）浏览工作流定义",
      "crud": "query",
      "keywords": [
        "工作流管理",
        "工作流列表",
        "工作流定义"
      ],
      "steps": [
        {
          "type": "navigate",
          "params": {
            "path": "/workflows"
          },
          "description": "跳转至「工作流管理」页面"
        }
      ]
    },
    {
      "id": "workflows__filter",
      "name": "筛选工作流",
      "description": "按模块、CRUD 类型与关键字筛选工作流",
      "crud": "query",
      "keywords": [
        "筛选工作流",
        "查找工作流",
        "按模块筛选工作流",
        "工作流筛选"
      ],
      "params_schema": {
        "module": {
          "type": "string",
          "description": "模块名，例如 assistant-playground",
          "required": false
        },
        "crud": {
          "type": "string",
          "description": "CRUD 类型",
          "required": false,
          "enum": [
            "query",
            "create",
            "update",
            "delete"
          ]
        },
        "keyword": {
          "type": "string",
          "description": "工作流名称或关键词",
          "required": false
        }
      },
      "steps": [
        {
          "type": "navigate",
          "params": {
            "path": "/workflows"
          },
          "description": "跳转至「工作流管理」页面"
        },
        {
          "type": "form_fill",
          "params": {
            "form": "workflow-filter",
            "field": "module",
            "value": "{{module}}"
          },
          "description": "选择模块"
        },
        {
          "type": "form_fill",
          "params": {
            "form": "workflow-filter",
            "field": "crud",
            "value": "{{crud}}"
          },
          "description": "选择 CRUD 类型"
        },
        {
          "type": "form_fill",
          "params": {
            "form": "workflow-filter",
            "field": "keyword",
            "value": "{{keyword}}"
          },
          "description": "填写筛选关键字"
        },
        {
          "type": "click",
          "params": {
            "selector": "workflow-search"
          },
          "description": "点击查询"
        }
      ]
    },
    {
      "id": "workflows__view_detail",
      "name": "查看工作流详情",
      "description": "打开指定工作流的步骤与参数 schema 详情",
      "crud": "query",
      "keywords": [
        "查看工作流详情",
        "工作流步骤",
        "工作流参数"
      ],
      "params_schema": {
        "workflow_keyword": {
          "type": "string",
          "description": "工作流名称、ID 或关键词",
          "required": true
        }
      },
      "steps": [
        {
          "type": "navigate",
          "params": {
            "path": "/workflows"
          },
          "description": "跳转至「工作流管理」页面"
        },
        {
          "type": "form_fill",
          "params": {
            "form": "workflow-filter",
            "field": "keyword",
            "value": "{{workflow_keyword}}"
          },
          "description": "填写筛选关键字"
        },
        {
          "type": "click",
          "params": {
            "selector": "workflow-search"
          },
          "description": "点击查询"
        },
        {
          "type": "click",
          "params": {
            "selector": "workflow-view-{{workflow_keyword}}"
          },
          "description": "点击对应工作流行的查看按钮"
        }
      ]
    }
  ]
};

export default module;
