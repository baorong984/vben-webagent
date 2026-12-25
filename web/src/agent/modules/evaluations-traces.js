// 前端模块与动作描述（页面 import 并 registerModule；同时是前端 KB 生成器的事实源）。
const module = {
  "module": "evaluations-traces",
  "title": "评测与追踪",
  "routePath": "/evals",
  "component": "evals/index",
  "permission": "evals:view",
  "description": "评测与追踪页面（路由 /evals）。浏览 lab 的离线评测结果、评测测试文件与运行 Trace 记录。",
  "capabilities": [
    "浏览评测结果文件列表与指标摘要",
    "展开查看评测结果原始 JSON",
    "浏览并展开运行 Trace 的逐条事件"
  ],
  "actions": [
    {
      "name": "viewEvalResult",
      "description": "查看评测结果原始 JSON",
      "params": [
        "file"
      ]
    },
    {
      "name": "viewTrace",
      "description": "查看 Trace 逐条事件",
      "params": [
        "file"
      ]
    }
  ],
  "apis": [
    "GET /admin-api/evals/overview",
    "GET /admin-api/evals/results/{file}",
    "GET /admin-api/traces/{file}"
  ],
  "fields": [
    {
      "name": "file",
      "type": "string",
      "description": "评测结果或 Trace 文件名"
    }
  ],
  "workflows": [
    {
      "id": "open_evals",
      "name": "打开评测与追踪",
      "description": "跳转到评测与追踪页面（/evals）",
      "crud": "query",
      "keywords": [
        "评测与追踪",
        "评测结果",
        "运行追踪",
        "Trace"
      ],
      "steps": [
        {
          "type": "navigate",
          "params": {
            "path": "/evals"
          },
          "description": "跳转至「评测与追踪」页面"
        }
      ]
    },
    {
      "id": "evals__view_result",
      "name": "查看评测结果",
      "description": "打开指定评测结果的原始 JSON 详情",
      "crud": "query",
      "keywords": [
        "查看评测结果",
        "评测报告",
        "指标摘要"
      ],
      "params_schema": {
        "file": {
          "type": "string",
          "description": "评测结果文件名",
          "required": true
        }
      },
      "steps": [
        {
          "type": "navigate",
          "params": {
            "path": "/evals"
          },
          "description": "跳转至「评测与追踪」页面"
        },
        {
          "type": "click",
          "params": {
            "selector": "eval-result-view-{{file}}"
          },
          "description": "点击结果行查看按钮"
        }
      ]
    },
    {
      "id": "evals__view_trace",
      "name": "查看运行 Trace",
      "description": "打开指定 Trace 文件并浏览逐条事件",
      "crud": "query",
      "keywords": [
        "查看 Trace",
        "运行记录",
        "Trace 文件"
      ],
      "params_schema": {
        "file": {
          "type": "string",
          "description": "Trace 文件名",
          "required": true
        }
      },
      "steps": [
        {
          "type": "navigate",
          "params": {
            "path": "/evals"
          },
          "description": "跳转至「评测与追踪」页面"
        },
        {
          "type": "click",
          "params": {
            "text": "Trace 运行记录"
          },
          "description": "切换到「Trace 运行记录」页签"
        },
        {
          "type": "click",
          "params": {
            "selector": "trace-view-{{file}}"
          },
          "description": "点击对应 Trace 行的查看按钮"
        }
      ]
    }
  ]
};

export default module;
