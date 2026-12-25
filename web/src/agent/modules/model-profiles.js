// 前端模块与动作描述（页面 import 并 registerModule；同时是前端 KB 生成器的事实源）。
const module = {
  "module": "model-profiles",
  "title": "模型与转发",
  "routePath": "/models",
  "component": "models/index",
  "permission": "models:view",
  "description": "模型与转发页面（路由 /models）。登记模型档位（API Key 只写不读）、切换启用档位并探测转发器健康状态。",
  "capabilities": [
    "新增、编辑、删除模型档位登记",
    "启用指定模型档位",
    "探测模型转发器 /healthz 可达性与当前模型"
  ],
  "actions": [
    {
      "name": "createModelProfile",
      "description": "新增模型档位登记",
      "params": [
        "name",
        "base_url",
        "model"
      ]
    },
    {
      "name": "editModelProfile",
      "description": "编辑模型档位登记",
      "params": [
        "name",
        "model"
      ]
    },
    {
      "name": "activateModelProfile",
      "description": "启用模型档位",
      "params": [
        "name"
      ]
    },
    {
      "name": "checkForwarderHealth",
      "description": "检查转发器可达性",
      "params": []
    }
  ],
  "apis": [
    "GET /admin-api/models/profiles",
    "POST /admin-api/models/profiles",
    "GET /admin-api/models/health"
  ],
  "fields": [
    {
      "name": "name",
      "type": "string",
      "description": "档位名称"
    },
    {
      "name": "base_url",
      "type": "string",
      "description": "模型服务 Base URL"
    },
    {
      "name": "model",
      "type": "string",
      "description": "模型名"
    }
  ],
  "workflows": [
    {
      "id": "open_models",
      "name": "打开模型与转发",
      "description": "跳转到模型与转发页面（/models）",
      "crud": "query",
      "keywords": [
        "模型与转发",
        "模型档位",
        "模型管理",
        "转发器"
      ],
      "steps": [
        {
          "type": "navigate",
          "params": {
            "path": "/models"
          },
          "description": "跳转至「模型与转发」页面"
        }
      ]
    },
    {
      "id": "models__create_profile",
      "name": "新增模型档位",
      "description": "在模型与转发页面新增一个模型档位登记",
      "crud": "create",
      "permission": "models:view",
      "keywords": [
        "新增模型档位",
        "添加模型",
        "新建模型档位",
        "新建"
      ],
      "params_schema": {
        "name": {
          "type": "string",
          "description": "档位名称",
          "required": true
        },
        "base_url": {
          "type": "string",
          "description": "模型服务 Base URL",
          "required": false
        },
        "model": {
          "type": "string",
          "description": "模型名",
          "required": true
        }
      },
      "steps": [
        {
          "type": "navigate",
          "params": {
            "path": "/models"
          },
          "description": "跳转至「模型与转发」页面"
        },
        {
          "type": "click",
          "params": {
            "selector": "model-profile-create"
          },
          "description": "点击新增档位按钮"
        },
        {
          "type": "form_fill",
          "params": {
            "form": "model-profile-form",
            "field": "name",
            "value": "{{name}}"
          },
          "description": "填写档位名称"
        },
        {
          "type": "form_fill",
          "params": {
            "form": "model-profile-form",
            "field": "model",
            "value": "{{model}}"
          },
          "description": "填写模型名"
        },
        {
          "type": "form_fill",
          "params": {
            "form": "model-profile-form",
            "field": "base_url",
            "value": "{{base_url}}"
          },
          "description": "填写 Base URL"
        },
        {
          "type": "confirm",
          "params": {
            "selector": "model-profile-save"
          },
          "description": "保存档位登记"
        }
      ]
    },
    {
      "id": "models__activate_profile",
      "name": "启用模型档位",
      "description": "启用指定的模型档位登记",
      "crud": "update",
      "permission": "models:view",
      "keywords": [
        "启用模型档位",
        "切换模型档位",
        "激活模型"
      ],
      "params_schema": {
        "name": {
          "type": "string",
          "description": "要启用的档位名称",
          "required": true
        }
      },
      "steps": [
        {
          "type": "navigate",
          "params": {
            "path": "/models"
          },
          "description": "跳转至「模型与转发」页面"
        },
        {
          "type": "click",
          "params": {
            "selector": "model-profile-activate-{{name}}"
          },
          "description": "点击对应档位的启用按钮"
        }
      ]
    },
    {
      "id": "models__check_forwarder",
      "name": "检查转发器状态",
      "description": "检查模型转发器是否可达以及当前模型档位",
      "crud": "query",
      "keywords": [
        "检查转发器",
        "转发器健康",
        "转发器状态"
      ],
      "steps": [
        {
          "type": "navigate",
          "params": {
            "path": "/models"
          },
          "description": "跳转至「模型与转发」页面"
        },
        {
          "type": "click",
          "params": {
            "selector": "model-health-check"
          },
          "description": "点击检查转发器按钮"
        }
      ]
    }
  ]
};

export default module;
