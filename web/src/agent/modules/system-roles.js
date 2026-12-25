// 前端模块与动作描述（页面 import 并 registerModule；同时是前端 KB 生成器的事实源）。
const module = {
  "module": "system-roles",
  "title": "角色权限",
  "routePath": "/system/roles",
  "component": "system/roles/index",
  "permission": "system:role:view",
  "description": "角色权限页面（路由 /system/roles）。查看角色列表与权限码，新增角色、编辑角色权限与名称、删除未被使用的非内置角色。",
  "capabilities": [
    "查看角色列表与权限码",
    "新增角色并勾选权限",
    "编辑角色名称与权限",
    "删除未被用户使用的角色"
  ],
  "actions": [
    {
      "name": "queryRoles",
      "description": "查看角色与权限码列表",
      "params": []
    },
    {
      "name": "createRole",
      "description": "新增角色",
      "params": [
        "code",
        "name"
      ]
    },
    {
      "name": "updateRole",
      "description": "编辑角色名称与权限",
      "params": [
        "role_code"
      ]
    },
    {
      "name": "deleteRole",
      "description": "删除角色",
      "params": [
        "role_code"
      ]
    }
  ],
  "apis": [
    "GET /api/system/roles",
    "POST /api/system/roles",
    "PUT /api/system/roles/{id}",
    "DELETE /api/system/roles/{id}",
    "GET /api/system/permissions"
  ],
  "fields": [
    {
      "name": "code",
      "type": "string",
      "description": "角色标识"
    },
    {
      "name": "name",
      "type": "string",
      "description": "角色名称"
    }
  ],
  "workflows": [
    {
      "id": "open_system_roles",
      "name": "打开角色权限",
      "description": "跳转到角色权限页面（/system/roles）",
      "crud": "query",
      "keywords": [
        "角色权限",
        "角色管理",
        "权限码",
        "角色列表"
      ],
      "steps": [
        {
          "type": "navigate",
          "params": {
            "path": "/system/roles"
          },
          "description": "跳转至「角色权限」页面"
        }
      ]
    },
    {
      "id": "system_roles__query",
      "name": "查看角色列表",
      "description": "查看角色与其权限码列表",
      "crud": "query",
      "keywords": [
        "查看角色",
        "角色列表",
        "权限码列表"
      ],
      "steps": [
        {
          "type": "navigate",
          "params": {
            "path": "/system/roles"
          },
          "description": "跳转至「角色权限」页面"
        }
      ]
    },
    {
      "id": "system_roles__create",
      "name": "新增角色",
      "description": "新增一个角色并配置权限",
      "crud": "create",
      "permission": "system:role:manage",
      "keywords": [
        "新增角色",
        "创建角色",
        "添加角色",
        "新建角色",
        "新建"
      ],
      "params_schema": {
        "code": {
          "type": "string",
          "description": "角色标识（小写字母开头）",
          "required": true
        },
        "name": {
          "type": "string",
          "description": "角色名称",
          "required": true
        }
      },
      "steps": [
        {
          "type": "navigate",
          "params": {
            "path": "/system/roles"
          },
          "description": "跳转至「角色权限」页面"
        },
        {
          "type": "click",
          "params": {
            "selector": "role-create"
          },
          "description": "点击新增角色按钮"
        },
        {
          "type": "form_fill",
          "params": {
            "form": "role-form",
            "field": "code",
            "value": "{{code}}"
          },
          "description": "填写角色标识"
        },
        {
          "type": "form_fill",
          "params": {
            "form": "role-form",
            "field": "name",
            "value": "{{name}}"
          },
          "description": "填写角色名称"
        },
        {
          "type": "confirm",
          "params": {
            "selector": "role-save"
          },
          "description": "保存新角色"
        }
      ]
    },
    {
      "id": "system_roles__update",
      "name": "编辑角色权限",
      "description": "按角色标识定位并修改角色名称或权限",
      "crud": "update",
      "permission": "system:role:manage",
      "keywords": [
        "编辑角色",
        "修改角色权限",
        "角色授权"
      ],
      "params_schema": {
        "role_code": {
          "type": "string",
          "description": "待编辑角色标识",
          "required": true
        },
        "name": {
          "type": "string",
          "description": "新的角色名称",
          "required": false
        }
      },
      "steps": [
        {
          "type": "navigate",
          "params": {
            "path": "/system/roles"
          },
          "description": "跳转至「角色权限」页面"
        },
        {
          "type": "click",
          "params": {
            "selector": "role-edit-{{role_code}}"
          },
          "description": "点击对应角色的编辑按钮"
        },
        {
          "type": "form_fill",
          "params": {
            "form": "role-form",
            "field": "name",
            "value": "{{name}}"
          },
          "description": "填写新的角色名称"
        },
        {
          "type": "confirm",
          "params": {
            "selector": "role-save"
          },
          "description": "保存修改"
        }
      ]
    },
    {
      "id": "system_roles__delete",
      "name": "删除角色",
      "description": "按角色标识删除未被使用的角色",
      "crud": "delete",
      "permission": "system:role:manage",
      "keywords": [
        "删除角色",
        "移除角色"
      ],
      "params_schema": {
        "role_code": {
          "type": "string",
          "description": "待删除角色标识",
          "required": true
        }
      },
      "steps": [
        {
          "type": "navigate",
          "params": {
            "path": "/system/roles"
          },
          "description": "跳转至「角色权限」页面"
        },
        {
          "type": "confirm",
          "params": {
            "selector": "role-delete-{{role_code}}"
          },
          "description": "点击删除并确认"
        }
      ]
    }
  ]
};

export default module;
