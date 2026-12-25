// 前端模块与动作描述（页面 import 并 registerModule；同时是前端 KB 生成器的事实源）。
const module = {
  "module": "tickets",
  "title": "工单管理",
  "routePath": "/tickets",
  "component": "tickets/index",
  "permission": "biz:ticket:view",
  "description": "工单管理页面（路由 /tickets）。支持按关键字、状态、分类、优先级筛选工单，新增、编辑、修改状态与删除工单，展示所属客户、金额与创建日期。",
  "capabilities": [
    "按关键字/状态/分类/优先级/客户筛选工单",
    "新建工单（客户、标题、分类、状态、优先级、金额、联系电话、创建日期）",
    "编辑工单与修改状态",
    "删除工单"
  ],
  "actions": [
    {
      "name": "queryTickets",
      "description": "按条件筛选工单",
      "params": [
        "keyword",
        "status",
        "category",
        "priority"
      ]
    },
    {
      "name": "createTicket",
      "description": "新建工单",
      "params": [
        "customer_name",
        "title",
        "category",
        "status",
        "priority",
        "amount"
      ]
    },
    {
      "name": "updateTicketStatus",
      "description": "修改工单状态",
      "params": [
        "title",
        "status"
      ]
    },
    {
      "name": "deleteTicket",
      "description": "删除工单",
      "params": [
        "title"
      ]
    }
  ],
  "apis": [
    "GET /api/biz/tickets",
    "POST /api/biz/tickets",
    "PUT /api/biz/tickets/{id}",
    "DELETE /api/biz/tickets/{id}"
  ],
  "fields": [
    {
      "name": "title",
      "type": "string",
      "description": "工单标题"
    },
    {
      "name": "status",
      "type": "string",
      "description": "工单状态：open / processing / resolved / closed"
    },
    {
      "name": "priority",
      "type": "string",
      "description": "优先级：low / medium / high"
    },
    {
      "name": "amount",
      "type": "number",
      "description": "工单金额（元）"
    }
  ],
  "workflows": [
    {
      "id": "open_tickets",
      "name": "打开工单管理",
      "description": "跳转到工单管理页面（/tickets）",
      "crud": "query",
      "keywords": [
        "工单管理",
        "工单列表",
        "工单",
        "打开工单"
      ],
      "steps": [
        {
          "type": "navigate",
          "params": {
            "path": "/tickets"
          },
          "description": "跳转至「工单管理」页面"
        }
      ]
    },
    {
      "id": "tickets__query",
      "name": "筛选工单",
      "description": "按关键字、状态、分类或优先级筛选工单",
      "crud": "query",
      "keywords": [
        "筛选工单",
        "查询工单",
        "按状态查工单",
        "待处理工单"
      ],
      "featured": true,
      "params_schema": {
        "keyword": {
          "type": "string",
          "description": "工单标题、客户名称或联系电话关键字",
          "required": false
        },
        "status": {
          "type": "string",
          "description": "工单状态",
          "required": false,
          "enum": [
            "open",
            "processing",
            "resolved",
            "closed"
          ]
        },
        "category": {
          "type": "string",
          "description": "工单分类",
          "required": false,
          "enum": [
            "巡检",
            "维修",
            "咨询"
          ]
        },
        "priority": {
          "type": "string",
          "description": "优先级",
          "required": false,
          "enum": [
            "low",
            "medium",
            "high"
          ]
        }
      },
      "steps": [
        {
          "type": "navigate",
          "params": {
            "path": "/tickets"
          },
          "description": "跳转至「工单管理」页面"
        },
        {
          "type": "form_fill",
          "params": {
            "form": "ticket-filter",
            "field": "keyword",
            "value": "{{keyword}}"
          },
          "description": "填写工单关键字"
        },
        {
          "type": "form_fill",
          "params": {
            "form": "ticket-filter",
            "field": "status",
            "value": "{{status}}"
          },
          "description": "选择工单状态"
        },
        {
          "type": "form_fill",
          "params": {
            "form": "ticket-filter",
            "field": "category",
            "value": "{{category}}"
          },
          "description": "选择工单分类"
        },
        {
          "type": "form_fill",
          "params": {
            "form": "ticket-filter",
            "field": "priority",
            "value": "{{priority}}"
          },
          "description": "选择优先级"
        },
        {
          "type": "click",
          "params": {
            "selector": "ticket-search"
          },
          "description": "点击查询"
        }
      ]
    },
    {
      "id": "tickets__reset",
      "name": "清空工单筛选",
      "description": "清空工单管理页面的关键字、状态、分类与优先级筛选条件并重新查询全部工单",
      "crud": "query",
      "keywords": [
        "清空工单筛选",
        "重置工单筛选",
        "清空筛选",
        "重置筛选",
        "显示全部工单",
        "取消筛选"
      ],
      "steps": [
        {
          "type": "navigate",
          "params": {
            "path": "/tickets"
          },
          "description": "跳转至「工单管理」页面"
        },
        {
          "type": "form_fill",
          "params": {
            "form": "ticket-filter",
            "field": "keyword",
            "value": ""
          },
          "description": "清空工单关键字"
        },
        {
          "type": "form_fill",
          "params": {
            "form": "ticket-filter",
            "field": "status",
            "value": ""
          },
          "description": "清空工单状态"
        },
        {
          "type": "form_fill",
          "params": {
            "form": "ticket-filter",
            "field": "category",
            "value": ""
          },
          "description": "清空工单分类"
        },
        {
          "type": "form_fill",
          "params": {
            "form": "ticket-filter",
            "field": "priority",
            "value": ""
          },
          "description": "清空优先级"
        },
        {
          "type": "click",
          "params": {
            "selector": "ticket-search"
          },
          "description": "点击查询"
        }
      ]
    },
    {
      "id": "tickets__create",
      "name": "新建工单",
      "description": "填写工单信息并选择所属客户来新建工单",
      "crud": "create",
      "permission": "biz:ticket:manage",
      "keywords": [
        "新建工单",
        "创建工单",
        "新增工单",
        "新建"
      ],
      "featured": true,
      "params_schema": {
        "title": {
          "type": "string",
          "description": "工单标题",
          "required": true
        },
        "customer_name": {
          "type": "string",
          "description": "所属客户名称",
          "required": true
        },
        "category": {
          "type": "string",
          "description": "工单分类",
          "required": true,
          "enum": [
            "巡检",
            "维修",
            "咨询"
          ]
        },
        "status": {
          "type": "string",
          "description": "工单状态",
          "required": true,
          "enum": [
            "open",
            "processing",
            "resolved",
            "closed"
          ]
        },
        "priority": {
          "type": "string",
          "description": "优先级",
          "required": true,
          "enum": [
            "low",
            "medium",
            "high"
          ]
        },
        "amount": {
          "type": "number",
          "description": "工单金额（元）",
          "required": false
        }
      },
      "steps": [
        {
          "type": "navigate",
          "params": {
            "path": "/tickets"
          },
          "description": "跳转至「工单管理」页面"
        },
        {
          "type": "click",
          "params": {
            "selector": "ticket-create"
          },
          "description": "点击新建工单按钮"
        },
        {
          "type": "form_fill",
          "params": {
            "form": "ticket-form",
            "field": "title",
            "value": "{{title}}"
          },
          "description": "填写工单标题"
        },
        {
          "type": "form_fill",
          "params": {
            "form": "ticket-form",
            "field": "customer_name",
            "value": "{{customer_name}}"
          },
          "description": "选择所属客户"
        },
        {
          "type": "form_fill",
          "params": {
            "form": "ticket-form",
            "field": "category",
            "value": "{{category}}"
          },
          "description": "选择工单分类"
        },
        {
          "type": "form_fill",
          "params": {
            "form": "ticket-form",
            "field": "status",
            "value": "{{status}}"
          },
          "description": "选择工单状态"
        },
        {
          "type": "form_fill",
          "params": {
            "form": "ticket-form",
            "field": "priority",
            "value": "{{priority}}"
          },
          "description": "选择优先级"
        },
        {
          "type": "form_fill",
          "params": {
            "form": "ticket-form",
            "field": "amount",
            "value": "{{amount}}"
          },
          "description": "填写工单金额"
        },
        {
          "type": "confirm",
          "params": {
            "selector": "ticket-save"
          },
          "description": "保存新工单"
        }
      ]
    },
    {
      "id": "tickets__update_status",
      "name": "修改工单状态",
      "description": "按工单标题定位并修改工单状态",
      "crud": "update",
      "permission": "biz:ticket:manage",
      "keywords": [
        "修改工单状态",
        "更新工单",
        "编辑工单"
      ],
      "params_schema": {
        "title": {
          "type": "string",
          "description": "工单标题",
          "required": true
        },
        "status": {
          "type": "string",
          "description": "新的工单状态",
          "required": true,
          "enum": [
            "open",
            "processing",
            "resolved",
            "closed"
          ]
        }
      },
      "steps": [
        {
          "type": "navigate",
          "params": {
            "path": "/tickets"
          },
          "description": "跳转至「工单管理」页面"
        },
        {
          "type": "form_fill",
          "params": {
            "form": "ticket-filter",
            "field": "keyword",
            "value": "{{title}}"
          },
          "description": "按工单标题搜索"
        },
        {
          "type": "click",
          "params": {
            "selector": "ticket-search"
          },
          "description": "点击查询"
        },
        {
          "type": "click",
          "params": {
            "selector": "ticket-edit-{{title}}"
          },
          "description": "点击对应工单行的编辑按钮"
        },
        {
          "type": "form_fill",
          "params": {
            "form": "ticket-form",
            "field": "status",
            "value": "{{status}}"
          },
          "description": "选择新的工单状态"
        },
        {
          "type": "confirm",
          "params": {
            "selector": "ticket-save"
          },
          "description": "保存修改"
        }
      ]
    },
    {
      "id": "tickets__delete",
      "name": "删除工单",
      "description": "按工单标题定位并删除工单",
      "crud": "delete",
      "permission": "biz:ticket:manage",
      "keywords": [
        "删除工单",
        "移除工单"
      ],
      "params_schema": {
        "title": {
          "type": "string",
          "description": "待删除工单标题",
          "required": true
        }
      },
      "steps": [
        {
          "type": "navigate",
          "params": {
            "path": "/tickets"
          },
          "description": "跳转至「工单管理」页面"
        },
        {
          "type": "form_fill",
          "params": {
            "form": "ticket-filter",
            "field": "keyword",
            "value": "{{title}}"
          },
          "description": "按工单标题搜索"
        },
        {
          "type": "click",
          "params": {
            "selector": "ticket-search"
          },
          "description": "点击查询"
        },
        {
          "type": "confirm",
          "params": {
            "selector": "ticket-delete-{{title}}"
          },
          "description": "点击删除并确认"
        }
      ]
    }
  ]
};

export default module;
