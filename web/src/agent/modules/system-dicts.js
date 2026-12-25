// 前端模块与动作描述（页面 import 并 registerModule；同时是前端 KB 生成器的事实源）。
const module = {
  "module": "system-dicts",
  "title": "字典管理",
  "routePath": "/system/dicts",
  "component": "system/dicts/index",
  "permission": "system:dict:view",
  "description": "字典管理页面（路由 /system/dicts）。维护字典类型与字典项，支持按类型查看、新增、编辑与删除字典项。",
  "capabilities": [
    "查看字典类型列表与字典项数量",
    "新增/编辑/删除字典类型",
    "查看、新增、编辑与删除字典项"
  ],
  "actions": [
    {
      "name": "queryDictTypes",
      "description": "查看字典类型列表",
      "params": []
    },
    {
      "name": "createDictType",
      "description": "新增字典类型",
      "params": [
        "code",
        "name"
      ]
    },
    {
      "name": "createDictItem",
      "description": "新增字典项",
      "params": [
        "dict_code",
        "label",
        "value"
      ]
    },
    {
      "name": "deleteDictType",
      "description": "删除字典类型",
      "params": [
        "dict_code"
      ]
    }
  ],
  "apis": [
    "GET /api/system/dicts",
    "POST /api/system/dicts",
    "GET /api/system/dicts/{id}/items",
    "POST /api/system/dicts/{id}/items"
  ],
  "fields": [
    {
      "name": "code",
      "type": "string",
      "description": "字典编码"
    },
    {
      "name": "label",
      "type": "string",
      "description": "字典项标签"
    },
    {
      "name": "value",
      "type": "string",
      "description": "字典项键值"
    }
  ],
  "workflows": [
    {
      "id": "open_system_dicts",
      "name": "打开字典管理",
      "description": "跳转到字典管理页面（/system/dicts）",
      "crud": "query",
      "keywords": [
        "字典管理",
        "数据字典",
        "字典项"
      ],
      "steps": [
        {
          "type": "navigate",
          "params": {
            "path": "/system/dicts"
          },
          "description": "跳转至「字典管理」页面"
        }
      ]
    },
    {
      "id": "system_dicts__query",
      "name": "查看字典类型",
      "description": "查看字典类型列表",
      "crud": "query",
      "keywords": [
        "查看字典",
        "字典类型列表",
        "字典类型"
      ],
      "steps": [
        {
          "type": "navigate",
          "params": {
            "path": "/system/dicts"
          },
          "description": "跳转至「字典管理」页面"
        }
      ]
    },
    {
      "id": "system_dicts__create_type",
      "name": "新增字典类型",
      "description": "新增一个字典类型",
      "crud": "create",
      "permission": "system:dict:manage",
      "keywords": [
        "新增字典类型",
        "创建字典",
        "新建字典",
        "新建字典类型",
        "新建"
      ],
      "params_schema": {
        "code": {
          "type": "string",
          "description": "字典编码",
          "required": true
        },
        "name": {
          "type": "string",
          "description": "字典名称",
          "required": true
        }
      },
      "steps": [
        {
          "type": "navigate",
          "params": {
            "path": "/system/dicts"
          },
          "description": "跳转至「字典管理」页面"
        },
        {
          "type": "click",
          "params": {
            "selector": "dict-type-create"
          },
          "description": "点击新增字典类型按钮"
        },
        {
          "type": "form_fill",
          "params": {
            "form": "dict-type-form",
            "field": "code",
            "value": "{{code}}"
          },
          "description": "填写字典编码"
        },
        {
          "type": "form_fill",
          "params": {
            "form": "dict-type-form",
            "field": "name",
            "value": "{{name}}"
          },
          "description": "填写字典名称"
        },
        {
          "type": "confirm",
          "params": {
            "selector": "dict-type-save"
          },
          "description": "保存字典类型"
        }
      ]
    },
    {
      "id": "system_dicts__create_item",
      "name": "新增字典项",
      "description": "为指定字典类型新增一个字典项",
      "crud": "create",
      "permission": "system:dict:manage",
      "keywords": [
        "新增字典项",
        "添加字典项",
        "新建字典项",
        "新建"
      ],
      "params_schema": {
        "dict_code": {
          "type": "string",
          "description": "字典编码，例如 ticket_status",
          "required": true
        },
        "label": {
          "type": "string",
          "description": "字典项标签",
          "required": true
        },
        "value": {
          "type": "string",
          "description": "字典项键值",
          "required": true
        }
      },
      "steps": [
        {
          "type": "navigate",
          "params": {
            "path": "/system/dicts"
          },
          "description": "跳转至「字典管理」页面"
        },
        {
          "type": "click",
          "params": {
            "selector": "dict-type-view-{{dict_code}}"
          },
          "description": "选择字典类型"
        },
        {
          "type": "click",
          "params": {
            "selector": "dict-item-create"
          },
          "description": "点击新增字典项按钮"
        },
        {
          "type": "form_fill",
          "params": {
            "form": "dict-item-form",
            "field": "label",
            "value": "{{label}}"
          },
          "description": "填写字典项标签"
        },
        {
          "type": "form_fill",
          "params": {
            "form": "dict-item-form",
            "field": "value",
            "value": "{{value}}"
          },
          "description": "填写字典项键值"
        },
        {
          "type": "confirm",
          "params": {
            "selector": "dict-item-save"
          },
          "description": "保存字典项"
        }
      ]
    },
    {
      "id": "system_dicts__delete_type",
      "name": "删除字典类型",
      "description": "按字典编码删除字典类型及其字典项",
      "crud": "delete",
      "permission": "system:dict:manage",
      "keywords": [
        "删除字典类型",
        "删除字典"
      ],
      "params_schema": {
        "dict_code": {
          "type": "string",
          "description": "待删除字典编码",
          "required": true
        }
      },
      "steps": [
        {
          "type": "navigate",
          "params": {
            "path": "/system/dicts"
          },
          "description": "跳转至「字典管理」页面"
        },
        {
          "type": "confirm",
          "params": {
            "selector": "dict-type-delete-{{dict_code}}"
          },
          "description": "点击删除并确认"
        }
      ]
    }
  ]
};

export default module;
