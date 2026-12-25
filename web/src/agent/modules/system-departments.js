// 前端模块与动作描述（页面 import 并 registerModule；同时是前端 KB 生成器的事实源）。
const module = {
  "module": "system-departments",
  "title": "部门管理",
  "routePath": "/system/departments",
  "component": "system/departments/index",
  "permission": "system:dept:view",
  "description": "部门管理页面（路由 /system/departments）。以树表查看组织部门，支持新增、编辑与删除部门，维护编码、负责人、联系电话、排序与状态。",
  "capabilities": [
    "查看部门树与各部门用户数",
    "新增下级部门",
    "编辑部门信息与状态",
    "删除无子部门且无用户的部门"
  ],
  "actions": [
    {
      "name": "queryDepartments",
      "description": "查看部门列表",
      "params": []
    },
    {
      "name": "createDepartment",
      "description": "新增部门",
      "params": [
        "name",
        "code",
        "leader"
      ]
    },
    {
      "name": "updateDepartment",
      "description": "编辑部门",
      "params": [
        "dept_name",
        "leader"
      ]
    },
    {
      "name": "deleteDepartment",
      "description": "删除部门",
      "params": [
        "dept_name"
      ]
    }
  ],
  "apis": [
    "GET /api/system/departments",
    "POST /api/system/departments",
    "PUT /api/system/departments/{id}",
    "DELETE /api/system/departments/{id}"
  ],
  "fields": [
    {
      "name": "name",
      "type": "string",
      "description": "部门名称"
    },
    {
      "name": "code",
      "type": "string",
      "description": "部门编码"
    },
    {
      "name": "leader",
      "type": "string",
      "description": "负责人"
    }
  ],
  "workflows": [
    {
      "id": "open_system_departments",
      "name": "打开部门管理",
      "description": "跳转到部门管理页面（/system/departments）",
      "crud": "query",
      "keywords": [
        "部门管理",
        "组织架构",
        "部门列表"
      ],
      "steps": [
        {
          "type": "navigate",
          "params": {
            "path": "/system/departments"
          },
          "description": "跳转至「部门管理」页面"
        }
      ]
    },
    {
      "id": "system_departments__query",
      "name": "查看部门列表",
      "description": "查看部门树与用户数",
      "crud": "query",
      "keywords": [
        "查看部门",
        "部门树",
        "部门列表"
      ],
      "steps": [
        {
          "type": "navigate",
          "params": {
            "path": "/system/departments"
          },
          "description": "跳转至「部门管理」页面"
        }
      ]
    },
    {
      "id": "system_departments__create",
      "name": "新增部门",
      "description": "新增一个下级部门",
      "crud": "create",
      "permission": "system:dept:manage",
      "keywords": [
        "新增部门",
        "创建部门",
        "添加部门",
        "新建部门",
        "新建"
      ],
      "params_schema": {
        "name": {
          "type": "string",
          "description": "部门名称",
          "required": true
        },
        "code": {
          "type": "string",
          "description": "部门编码",
          "required": true
        },
        "leader": {
          "type": "string",
          "description": "负责人",
          "required": false
        }
      },
      "steps": [
        {
          "type": "navigate",
          "params": {
            "path": "/system/departments"
          },
          "description": "跳转至「部门管理」页面"
        },
        {
          "type": "click",
          "params": {
            "selector": "dept-create"
          },
          "description": "点击新增部门按钮"
        },
        {
          "type": "form_fill",
          "params": {
            "form": "dept-form",
            "field": "name",
            "value": "{{name}}"
          },
          "description": "填写部门名称"
        },
        {
          "type": "form_fill",
          "params": {
            "form": "dept-form",
            "field": "code",
            "value": "{{code}}"
          },
          "description": "填写部门编码"
        },
        {
          "type": "form_fill",
          "params": {
            "form": "dept-form",
            "field": "leader",
            "value": "{{leader}}"
          },
          "description": "填写负责人"
        },
        {
          "type": "confirm",
          "params": {
            "selector": "dept-save"
          },
          "description": "保存部门"
        }
      ]
    },
    {
      "id": "system_departments__update",
      "name": "编辑部门",
      "description": "按部门名称定位并编辑部门",
      "crud": "update",
      "permission": "system:dept:manage",
      "keywords": [
        "编辑部门",
        "修改部门"
      ],
      "params_schema": {
        "dept_name": {
          "type": "string",
          "description": "待编辑部门名称",
          "required": true
        },
        "leader": {
          "type": "string",
          "description": "新的负责人",
          "required": false
        }
      },
      "steps": [
        {
          "type": "navigate",
          "params": {
            "path": "/system/departments"
          },
          "description": "跳转至「部门管理」页面"
        },
        {
          "type": "click",
          "params": {
            "selector": "dept-edit-{{dept_name}}"
          },
          "description": "点击对应部门的编辑按钮"
        },
        {
          "type": "form_fill",
          "params": {
            "form": "dept-form",
            "field": "leader",
            "value": "{{leader}}"
          },
          "description": "填写新的负责人"
        },
        {
          "type": "confirm",
          "params": {
            "selector": "dept-save"
          },
          "description": "保存修改"
        }
      ]
    },
    {
      "id": "system_departments__delete",
      "name": "删除部门",
      "description": "按部门名称删除无子级且无用户的部门",
      "crud": "delete",
      "permission": "system:dept:manage",
      "keywords": [
        "删除部门",
        "移除部门"
      ],
      "params_schema": {
        "dept_name": {
          "type": "string",
          "description": "待删除部门名称",
          "required": true
        }
      },
      "steps": [
        {
          "type": "navigate",
          "params": {
            "path": "/system/departments"
          },
          "description": "跳转至「部门管理」页面"
        },
        {
          "type": "confirm",
          "params": {
            "selector": "dept-delete-{{dept_name}}"
          },
          "description": "点击删除并确认"
        }
      ]
    }
  ]
};

export default module;
