// 前端模块与动作描述（页面 import 并 registerModule；同时是前端 KB 生成器的事实源）。
const module = {
  "module": "system-menus",
  "title": "菜单管理",
  "routePath": "/system/menus",
  "component": "system/menus/index",
  "permission": "system:menu:view",
  "description": "菜单管理页面（路由 /system/menus）。以树表查看后端驱动菜单，支持新增、编辑与删除菜单/目录，维护路由路径、组件、权限码与排序。",
  "capabilities": [
    "查看后端驱动菜单树",
    "新增目录或菜单",
    "编辑菜单标题、路径、组件与权限码",
    "删除无子级的菜单"
  ],
  "actions": [
    {
      "name": "queryMenus",
      "description": "查看菜单树列表",
      "params": []
    },
    {
      "name": "createMenu",
      "description": "新增菜单或目录",
      "params": [
        "title",
        "name",
        "path",
        "type"
      ]
    },
    {
      "name": "updateMenu",
      "description": "编辑菜单",
      "params": [
        "menu_name",
        "title"
      ]
    },
    {
      "name": "deleteMenu",
      "description": "删除菜单",
      "params": [
        "menu_name"
      ]
    }
  ],
  "apis": [
    "GET /api/system/menus",
    "POST /api/system/menus",
    "PUT /api/system/menus/{id}",
    "DELETE /api/system/menus/{id}"
  ],
  "fields": [
    {
      "name": "name",
      "type": "string",
      "description": "菜单名称"
    },
    {
      "name": "title",
      "type": "string",
      "description": "菜单标题"
    },
    {
      "name": "path",
      "type": "string",
      "description": "路由路径"
    }
  ],
  "workflows": [
    {
      "id": "open_system_menus",
      "name": "打开菜单管理",
      "description": "跳转到菜单管理页面（/system/menus）",
      "crud": "query",
      "keywords": [
        "菜单管理",
        "路由菜单",
        "菜单树"
      ],
      "steps": [
        {
          "type": "navigate",
          "params": {
            "path": "/system/menus"
          },
          "description": "跳转至「菜单管理」页面"
        }
      ]
    },
    {
      "id": "system_menus__query",
      "name": "查看菜单树",
      "description": "查看后端驱动菜单树与权限码",
      "crud": "query",
      "keywords": [
        "查看菜单",
        "菜单树",
        "查询菜单"
      ],
      "steps": [
        {
          "type": "navigate",
          "params": {
            "path": "/system/menus"
          },
          "description": "跳转至「菜单管理」页面"
        }
      ]
    },
    {
      "id": "system_menus__create",
      "name": "新增菜单",
      "description": "新增一个目录或菜单项",
      "crud": "create",
      "permission": "system:menu:manage",
      "keywords": [
        "新增菜单",
        "创建菜单",
        "添加目录",
        "新建菜单",
        "新建"
      ],
      "params_schema": {
        "title": {
          "type": "string",
          "description": "菜单标题",
          "required": true
        },
        "name": {
          "type": "string",
          "description": "菜单名称",
          "required": true
        },
        "path": {
          "type": "string",
          "description": "路由路径，以 / 开头",
          "required": true
        },
        "type": {
          "type": "string",
          "description": "类型",
          "required": true,
          "enum": [
            "menu",
            "dir"
          ]
        },
        "component": {
          "type": "string",
          "description": "组件路径（菜单类型必填），例如 customers/index",
          "required": false
        }
      },
      "steps": [
        {
          "type": "navigate",
          "params": {
            "path": "/system/menus"
          },
          "description": "跳转至「菜单管理」页面"
        },
        {
          "type": "click",
          "params": {
            "selector": "menu-create"
          },
          "description": "点击新增菜单按钮"
        },
        {
          "type": "form_fill",
          "params": {
            "form": "menu-form",
            "field": "type",
            "value": "{{type}}"
          },
          "description": "选择目录或菜单类型"
        },
        {
          "type": "form_fill",
          "params": {
            "form": "menu-form",
            "field": "title",
            "value": "{{title}}"
          },
          "description": "填写菜单标题"
        },
        {
          "type": "form_fill",
          "params": {
            "form": "menu-form",
            "field": "name",
            "value": "{{name}}"
          },
          "description": "填写菜单名称"
        },
        {
          "type": "form_fill",
          "params": {
            "form": "menu-form",
            "field": "path",
            "value": "{{path}}"
          },
          "description": "填写路由路径"
        },
        {
          "type": "form_fill",
          "params": {
            "form": "menu-form",
            "field": "component",
            "value": "{{component}}"
          },
          "description": "填写组件路径"
        },
        {
          "type": "confirm",
          "params": {
            "selector": "menu-save"
          },
          "description": "保存菜单"
        }
      ]
    },
    {
      "id": "system_menus__update",
      "name": "编辑菜单",
      "description": "按菜单名称定位并编辑菜单",
      "crud": "update",
      "permission": "system:menu:manage",
      "keywords": [
        "编辑菜单",
        "修改菜单"
      ],
      "params_schema": {
        "menu_name": {
          "type": "string",
          "description": "待编辑菜单名称",
          "required": true
        },
        "title": {
          "type": "string",
          "description": "新的菜单标题",
          "required": false
        }
      },
      "steps": [
        {
          "type": "navigate",
          "params": {
            "path": "/system/menus"
          },
          "description": "跳转至「菜单管理」页面"
        },
        {
          "type": "click",
          "params": {
            "selector": "menu-edit-{{menu_name}}"
          },
          "description": "点击对应菜单的编辑按钮"
        },
        {
          "type": "form_fill",
          "params": {
            "form": "menu-form",
            "field": "title",
            "value": "{{title}}"
          },
          "description": "填写新的菜单标题"
        },
        {
          "type": "confirm",
          "params": {
            "selector": "menu-save"
          },
          "description": "保存修改"
        }
      ]
    },
    {
      "id": "system_menus__delete",
      "name": "删除菜单",
      "description": "按菜单名称删除无子级的菜单",
      "crud": "delete",
      "permission": "system:menu:manage",
      "keywords": [
        "删除菜单",
        "移除菜单"
      ],
      "params_schema": {
        "menu_name": {
          "type": "string",
          "description": "待删除菜单名称",
          "required": true
        }
      },
      "steps": [
        {
          "type": "navigate",
          "params": {
            "path": "/system/menus"
          },
          "description": "跳转至「菜单管理」页面"
        },
        {
          "type": "confirm",
          "params": {
            "selector": "menu-delete-{{menu_name}}"
          },
          "description": "点击删除并确认"
        }
      ]
    }
  ]
};

export default module;
