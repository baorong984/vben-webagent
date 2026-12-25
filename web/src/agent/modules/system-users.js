// 前端模块与动作描述（页面 import 并 registerModule；同时是前端 KB 生成器的事实源）。
const module = {
  "module": "system-users",
  "title": "用户管理",
  "routePath": "/system/users",
  "component": "system/users/index",
  "permission": "system:user:view",
  "description": "用户管理页面（路由 /system/users）。查询平台账号，新增/编辑用户并分配角色与部门，重置密码、启用/禁用与删除非当前登录账号。",
  "capabilities": [
    "按用户名或姓名检索平台账号",
    "新增用户并分配角色与部门",
    "编辑用户信息、重置密码与启用/禁用",
    "删除非当前登录账号"
  ],
  "actions": [
    {
      "name": "queryUsers",
      "description": "按关键字检索用户",
      "params": [
        "keyword"
      ]
    },
    {
      "name": "createUser",
      "description": "新增平台用户",
      "params": [
        "username",
        "real_name",
        "role",
        "dept"
      ]
    },
    {
      "name": "updateUser",
      "description": "编辑用户、角色、部门或状态",
      "params": [
        "username",
        "role",
        "dept",
        "status"
      ]
    },
    {
      "name": "deleteUser",
      "description": "删除指定用户",
      "params": [
        "username"
      ]
    }
  ],
  "apis": [
    "GET /api/system/users",
    "POST /api/system/users",
    "PUT /api/system/users/{id}",
    "DELETE /api/system/users/{id}"
  ],
  "fields": [
    {
      "name": "username",
      "type": "string",
      "description": "登录用户名"
    },
    {
      "name": "realName",
      "type": "string",
      "description": "用户姓名"
    },
    {
      "name": "roleId",
      "type": "number",
      "description": "角色 ID"
    },
    {
      "name": "deptId",
      "type": "number",
      "description": "部门 ID"
    }
  ],
  "workflows": [
    {
      "id": "open_system_users",
      "name": "打开用户管理",
      "description": "跳转到用户管理页面（/system/users）",
      "crud": "query",
      "keywords": [
        "用户管理",
        "账号管理",
        "平台账号",
        "用户列表"
      ],
      "steps": [
        {
          "type": "navigate",
          "params": {
            "path": "/system/users"
          },
          "description": "跳转至「用户管理」页面"
        }
      ]
    },
    {
      "id": "system_users__query",
      "name": "筛选用户",
      "description": "按用户名或姓名筛选平台账号",
      "crud": "query",
      "keywords": [
        "筛选用户",
        "查找用户",
        "查询账号"
      ],
      "params_schema": {
        "keyword": {
          "type": "string",
          "description": "用户名或姓名关键字",
          "required": true
        }
      },
      "steps": [
        {
          "type": "navigate",
          "params": {
            "path": "/system/users"
          },
          "description": "跳转至「用户管理」页面"
        },
        {
          "type": "form_fill",
          "params": {
            "form": "user-filter",
            "field": "keyword",
            "value": "{{keyword}}"
          },
          "description": "填写用户名或姓名"
        },
        {
          "type": "click",
          "params": {
            "selector": "user-search"
          },
          "description": "点击查询"
        }
      ]
    },
    {
      "id": "system_users__create",
      "name": "新增平台用户",
      "description": "在用户管理页面新增一个平台登录账号",
      "crud": "create",
      "permission": "system:user:manage",
      "keywords": [
        "新增用户",
        "创建账号",
        "添加用户",
        "新建用户",
        "新建"
      ],
      "params_schema": {
        "username": {
          "type": "string",
          "description": "登录用户名（3~32 位）",
          "required": true
        },
        "real_name": {
          "type": "string",
          "description": "用户姓名",
          "required": false
        },
        "role": {
          "type": "string",
          "description": "角色名称",
          "required": false,
          "enum": [
            "管理员",
            "运维观察员"
          ]
        },
        "dept": {
          "type": "string",
          "description": "部门名称",
          "required": false,
          "enum": [
            "总公司",
            "技术运维部",
            "巡检作业部",
            "客户服务部"
          ]
        }
      },
      "steps": [
        {
          "type": "navigate",
          "params": {
            "path": "/system/users"
          },
          "description": "跳转至「用户管理」页面"
        },
        {
          "type": "click",
          "params": {
            "selector": "user-create"
          },
          "description": "点击新增用户按钮"
        },
        {
          "type": "form_fill",
          "params": {
            "form": "user-form",
            "field": "username",
            "value": "{{username}}"
          },
          "description": "填写登录用户名"
        },
        {
          "type": "form_fill",
          "params": {
            "form": "user-form",
            "field": "real_name",
            "value": "{{real_name}}"
          },
          "description": "填写用户姓名"
        },
        {
          "type": "form_fill",
          "params": {
            "form": "user-form",
            "field": "role",
            "value": "{{role}}"
          },
          "description": "选择角色"
        },
        {
          "type": "form_fill",
          "params": {
            "form": "user-form",
            "field": "dept",
            "value": "{{dept}}"
          },
          "description": "选择所属部门"
        },
        {
          "type": "confirm",
          "params": {
            "selector": "user-save"
          },
          "description": "保存新用户"
        }
      ]
    },
    {
      "id": "system_users__update",
      "name": "编辑平台用户",
      "description": "按用户名定位并编辑用户信息、角色或状态",
      "crud": "update",
      "permission": "system:user:manage",
      "keywords": [
        "编辑用户",
        "修改用户",
        "重置用户密码",
        "禁用用户"
      ],
      "params_schema": {
        "username": {
          "type": "string",
          "description": "待编辑用户名",
          "required": true
        },
        "real_name": {
          "type": "string",
          "description": "新的姓名",
          "required": false
        },
        "role": {
          "type": "string",
          "description": "新角色",
          "required": false,
          "enum": [
            "管理员",
            "运维观察员"
          ]
        },
        "status": {
          "type": "string",
          "description": "状态",
          "required": false,
          "enum": [
            "启用",
            "禁用"
          ]
        }
      },
      "steps": [
        {
          "type": "navigate",
          "params": {
            "path": "/system/users"
          },
          "description": "跳转至「用户管理」页面"
        },
        {
          "type": "form_fill",
          "params": {
            "form": "user-filter",
            "field": "keyword",
            "value": "{{username}}"
          },
          "description": "按用户名搜索"
        },
        {
          "type": "click",
          "params": {
            "selector": "user-search"
          },
          "description": "点击查询"
        },
        {
          "type": "click",
          "params": {
            "selector": "user-edit-{{username}}"
          },
          "description": "点击对应用户行的编辑按钮"
        },
        {
          "type": "form_fill",
          "params": {
            "form": "user-form",
            "field": "real_name",
            "value": "{{real_name}}"
          },
          "description": "填写新的姓名"
        },
        {
          "type": "form_fill",
          "params": {
            "form": "user-form",
            "field": "role",
            "value": "{{role}}"
          },
          "description": "选择新的角色"
        },
        {
          "type": "form_fill",
          "params": {
            "form": "user-form",
            "field": "status",
            "value": "{{status}}"
          },
          "description": "选择状态"
        },
        {
          "type": "confirm",
          "params": {
            "selector": "user-save"
          },
          "description": "保存修改"
        }
      ]
    },
    {
      "id": "system_users__delete",
      "name": "删除平台用户",
      "description": "按用户名定位并删除平台登录账号",
      "crud": "delete",
      "permission": "system:user:manage",
      "keywords": [
        "删除用户",
        "移除账号"
      ],
      "params_schema": {
        "username": {
          "type": "string",
          "description": "待删除用户名",
          "required": true
        }
      },
      "steps": [
        {
          "type": "navigate",
          "params": {
            "path": "/system/users"
          },
          "description": "跳转至「用户管理」页面"
        },
        {
          "type": "form_fill",
          "params": {
            "form": "user-filter",
            "field": "keyword",
            "value": "{{username}}"
          },
          "description": "按用户名搜索"
        },
        {
          "type": "click",
          "params": {
            "selector": "user-search"
          },
          "description": "点击查询"
        },
        {
          "type": "confirm",
          "params": {
            "selector": "user-delete-{{username}}"
          },
          "description": "点击删除并确认"
        }
      ]
    }
  ]
};

export default module;
