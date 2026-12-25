// 前端模块与动作描述（页面 import 并 registerModule；同时是前端 KB 生成器的事实源）。
const module = {
  "module": "customers",
  "title": "客户管理",
  "routePath": "/customers",
  "component": "customers/index",
  "permission": "biz:customer:view",
  "description": "客户管理页面（路由 /customers）。支持按客户名称、联系电话与所属区域筛选客户，新增、编辑、删除客户，并展示每个客户的关联工单数量。",
  "capabilities": [
    "按客户名称/联系电话关键字与区域筛选客户",
    "新增客户（名称、区域、联系电话）",
    "编辑与删除客户（存在关联工单时禁止删除）",
    "查看客户关联工单数量"
  ],
  "actions": [
    {
      "name": "queryCustomers",
      "description": "按关键字与区域筛选客户",
      "params": [
        "keyword",
        "region"
      ]
    },
    {
      "name": "createCustomer",
      "description": "新增客户",
      "params": [
        "name",
        "region",
        "contact_phone"
      ]
    },
    {
      "name": "updateCustomer",
      "description": "编辑客户信息",
      "params": [
        "customer_name",
        "region",
        "contact_phone"
      ]
    },
    {
      "name": "deleteCustomer",
      "description": "删除客户",
      "params": [
        "customer_name"
      ]
    }
  ],
  "apis": [
    "GET /api/biz/customers",
    "POST /api/biz/customers",
    "PUT /api/biz/customers/{id}",
    "DELETE /api/biz/customers/{id}"
  ],
  "fields": [
    {
      "name": "name",
      "type": "string",
      "description": "客户名称"
    },
    {
      "name": "region",
      "type": "string",
      "description": "所属区域：华东 / 华北 / 华南 / 西南"
    },
    {
      "name": "contactPhone",
      "type": "string",
      "description": "联系电话"
    }
  ],
  "workflows": [
    {
      "id": "open_customers",
      "name": "打开客户管理",
      "description": "跳转到客户管理页面（/customers）",
      "crud": "query",
      "keywords": [
        "客户管理",
        "客户列表",
        "客户档案",
        "打开客户"
      ],
      "steps": [
        {
          "type": "navigate",
          "params": {
            "path": "/customers"
          },
          "description": "跳转至「客户管理」页面"
        }
      ]
    },
    {
      "id": "customers__query",
      "name": "筛选客户",
      "description": "按关键字或所属区域筛选客户",
      "crud": "query",
      "keywords": [
        "筛选客户",
        "查找客户",
        "按区域查客户",
        "客户查询"
      ],
      "featured": true,
      "params_schema": {
        "keyword": {
          "type": "string",
          "description": "客户名称或联系电话关键字",
          "required": false
        },
        "region": {
          "type": "string",
          "description": "所属区域",
          "required": false,
          "enum": [
            "华东",
            "华北",
            "华南",
            "西南"
          ]
        }
      },
      "steps": [
        {
          "type": "navigate",
          "params": {
            "path": "/customers"
          },
          "description": "跳转至「客户管理」页面"
        },
        {
          "type": "form_fill",
          "params": {
            "form": "customer-filter",
            "field": "keyword",
            "value": "{{keyword}}"
          },
          "description": "填写客户关键字"
        },
        {
          "type": "form_fill",
          "params": {
            "form": "customer-filter",
            "field": "region",
            "value": "{{region}}"
          },
          "description": "选择所属区域"
        },
        {
          "type": "click",
          "params": {
            "selector": "customer-search"
          },
          "description": "点击查询"
        }
      ]
    },
    {
      "id": "customers__reset",
      "name": "清空客户筛选",
      "description": "清空客户管理页面的关键字与区域筛选条件并重新查询全部客户",
      "crud": "query",
      "keywords": [
        "清空客户筛选",
        "重置客户筛选",
        "清空筛选",
        "重置筛选",
        "显示全部客户",
        "取消筛选"
      ],
      "steps": [
        {
          "type": "navigate",
          "params": {
            "path": "/customers"
          },
          "description": "跳转至「客户管理」页面"
        },
        {
          "type": "form_fill",
          "params": {
            "form": "customer-filter",
            "field": "keyword",
            "value": ""
          },
          "description": "清空客户关键字"
        },
        {
          "type": "form_fill",
          "params": {
            "form": "customer-filter",
            "field": "region",
            "value": ""
          },
          "description": "清空所属区域"
        },
        {
          "type": "click",
          "params": {
            "selector": "customer-search"
          },
          "description": "点击查询"
        }
      ]
    },
    {
      "id": "customers__create",
      "name": "新增客户",
      "description": "填写客户名称、所属区域与联系电话新增客户",
      "crud": "create",
      "permission": "biz:customer:manage",
      "keywords": [
        "新增客户",
        "创建客户",
        "添加客户",
        "新建客户",
        "新建"
      ],
      "params_schema": {
        "name": {
          "type": "string",
          "description": "客户名称",
          "required": true
        },
        "region": {
          "type": "string",
          "description": "所属区域",
          "required": true,
          "enum": [
            "华东",
            "华北",
            "华南",
            "西南"
          ]
        },
        "contact_phone": {
          "type": "string",
          "description": "联系电话",
          "required": false
        }
      },
      "steps": [
        {
          "type": "navigate",
          "params": {
            "path": "/customers"
          },
          "description": "跳转至「客户管理」页面"
        },
        {
          "type": "click",
          "params": {
            "selector": "customer-create"
          },
          "description": "点击新增客户按钮"
        },
        {
          "type": "form_fill",
          "params": {
            "form": "customer-form",
            "field": "name",
            "value": "{{name}}"
          },
          "description": "填写客户名称"
        },
        {
          "type": "form_fill",
          "params": {
            "form": "customer-form",
            "field": "region",
            "value": "{{region}}"
          },
          "description": "选择所属区域"
        },
        {
          "type": "form_fill",
          "params": {
            "form": "customer-form",
            "field": "contact_phone",
            "value": "{{contact_phone}}"
          },
          "description": "填写联系电话"
        },
        {
          "type": "confirm",
          "params": {
            "selector": "customer-save"
          },
          "description": "保存新客户"
        }
      ]
    },
    {
      "id": "customers__update",
      "name": "编辑客户",
      "description": "按客户名称定位并修改客户区域或联系电话",
      "crud": "update",
      "permission": "biz:customer:manage",
      "keywords": [
        "编辑客户",
        "修改客户",
        "更新客户信息"
      ],
      "params_schema": {
        "customer_name": {
          "type": "string",
          "description": "待编辑客户名称",
          "required": true
        },
        "region": {
          "type": "string",
          "description": "新的所属区域",
          "required": false,
          "enum": [
            "华东",
            "华北",
            "华南",
            "西南"
          ]
        },
        "contact_phone": {
          "type": "string",
          "description": "新的联系电话",
          "required": false
        }
      },
      "steps": [
        {
          "type": "navigate",
          "params": {
            "path": "/customers"
          },
          "description": "跳转至「客户管理」页面"
        },
        {
          "type": "form_fill",
          "params": {
            "form": "customer-filter",
            "field": "keyword",
            "value": "{{customer_name}}"
          },
          "description": "按客户名称搜索"
        },
        {
          "type": "click",
          "params": {
            "selector": "customer-search"
          },
          "description": "点击查询"
        },
        {
          "type": "click",
          "params": {
            "selector": "customer-edit-{{customer_name}}"
          },
          "description": "点击对应客户行的编辑按钮"
        },
        {
          "type": "form_fill",
          "params": {
            "form": "customer-form",
            "field": "region",
            "value": "{{region}}"
          },
          "description": "选择新的所属区域"
        },
        {
          "type": "form_fill",
          "params": {
            "form": "customer-form",
            "field": "contact_phone",
            "value": "{{contact_phone}}"
          },
          "description": "填写新的联系电话"
        },
        {
          "type": "confirm",
          "params": {
            "selector": "customer-save"
          },
          "description": "保存修改"
        }
      ]
    },
    {
      "id": "customers__delete",
      "name": "删除客户",
      "description": "按客户名称定位并删除客户",
      "crud": "delete",
      "permission": "biz:customer:manage",
      "keywords": [
        "删除客户",
        "移除客户"
      ],
      "params_schema": {
        "customer_name": {
          "type": "string",
          "description": "待删除客户名称",
          "required": true
        }
      },
      "steps": [
        {
          "type": "navigate",
          "params": {
            "path": "/customers"
          },
          "description": "跳转至「客户管理」页面"
        },
        {
          "type": "form_fill",
          "params": {
            "form": "customer-filter",
            "field": "keyword",
            "value": "{{customer_name}}"
          },
          "description": "按客户名称搜索"
        },
        {
          "type": "click",
          "params": {
            "selector": "customer-search"
          },
          "description": "点击查询"
        },
        {
          "type": "confirm",
          "params": {
            "selector": "customer-delete-{{customer_name}}"
          },
          "description": "点击删除并确认"
        }
      ]
    }
  ]
};

export default module;
