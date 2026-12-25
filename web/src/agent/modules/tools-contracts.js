// 前端模块与动作描述（页面 import 并 registerModule；同时是前端 KB 生成器的事实源）。
const module = {
  "module": "tools-contracts",
  "title": "工具与契约",
  "routePath": "/tools",
  "component": "tools/index",
  "permission": "tools:view",
  "description": "工具与契约页面（路由 /tools）。浏览 data_tool_catalog 工具目录与统一流契约文档。",
  "capabilities": [
    "查看工具目录中每个工具的入参 Schema、输出指标与错误码",
    "查看统一流契约版本与帧定义并展开原始 JSON"
  ],
  "actions": [
    {
      "name": "viewToolDetail",
      "description": "查看指定工具详情",
      "params": [
        "tool_name"
      ]
    },
    {
      "name": "viewContractDocument",
      "description": "查看指定契约文档",
      "params": [
        "contract_name"
      ]
    }
  ],
  "apis": [
    "GET /admin-api/kb/tools",
    "GET /admin-api/contracts",
    "GET /admin-api/contracts/{name}"
  ],
  "fields": [
    {
      "name": "tool_name",
      "type": "string",
      "description": "工具名称"
    },
    {
      "name": "contract_name",
      "type": "string",
      "description": "契约文件名（不含 .schema.json）"
    }
  ],
  "workflows": [
    {
      "id": "open_tools",
      "name": "打开工具与契约",
      "description": "跳转到工具与契约页面（/tools）",
      "crud": "query",
      "keywords": [
        "工具与契约",
        "工具目录",
        "契约文档",
        "工具列表"
      ],
      "steps": [
        {
          "type": "navigate",
          "params": {
            "path": "/tools"
          },
          "description": "跳转至「工具与契约」页面"
        }
      ]
    },
    {
      "id": "tools__view_tool",
      "name": "查看工具详情",
      "description": "查看指定工具的说明、参数 Schema 与输出指标",
      "crud": "query",
      "keywords": [
        "查看工具详情",
        "工具参数",
        "工具输出指标"
      ],
      "params_schema": {
        "tool_name": {
          "type": "string",
          "description": "工具名称",
          "required": true
        }
      },
      "steps": [
        {
          "type": "navigate",
          "params": {
            "path": "/tools"
          },
          "description": "跳转至「工具与契约」页面"
        },
        {
          "type": "click",
          "params": {
            "selector": "tool-view-{{tool_name}}"
          },
          "description": "点击工具列表查看按钮"
        }
      ]
    },
    {
      "id": "tools__view_contract",
      "name": "查看契约文档",
      "description": "查看指定统一流契约的版本、帧定义与原始 JSON",
      "crud": "query",
      "keywords": [
        "查看契约",
        "统一流契约",
        "契约版本"
      ],
      "params_schema": {
        "contract_name": {
          "type": "string",
          "description": "契约名称，例如 assistant-stream",
          "required": true
        }
      },
      "steps": [
        {
          "type": "navigate",
          "params": {
            "path": "/tools"
          },
          "description": "跳转至「工具与契约」页面"
        },
        {
          "type": "click",
          "params": {
            "text": "契约文档"
          },
          "description": "切换到「契约文档」页签"
        },
        {
          "type": "click",
          "params": {
            "selector": "contract-view-{{contract_name}}"
          },
          "description": "点击对应契约的查看按钮"
        }
      ]
    }
  ]
};

export default module;
