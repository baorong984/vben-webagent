// 前端模块与动作描述（页面 import 并 registerModule；同时是前端 KB 生成器的事实源）。
const module = {
  "module": "assistant-playground",
  "title": "助手调试台",
  "routePath": "/assistant",
  "component": "assistant/index",
  "permission": "assistant:debug",
  "description": "助手调试台页面（路由 /assistant）。在线调试 WebAgent 统一流 SSE：配置页面上下文、发送问题、查看工作流选择/问数结果/原始帧时间线、切换历史会话。",
  "capabilities": [
    "输入自然语言并触发统一流 SSE 调试",
    "配置 current_path、current_title 与 page_context 快照",
    "查看工作流选择卡片、data_result 表格/图表双视图与原始 SSE 帧时间线",
    "新建对话、切换历史会话、停止生成"
  ],
  "actions": [
    {
      "name": "sendQuestion",
      "description": "在调试台输入问题并发送",
      "params": [
        "question"
      ]
    },
    {
      "name": "newConversation",
      "description": "新建一个空白调试会话",
      "params": []
    },
    {
      "name": "viewRawFrames",
      "description": "展开查看当前轮次的原始 SSE 帧",
      "params": []
    },
    {
      "name": "setPageContext",
      "description": "配置页面上下文快照",
      "params": [
        "current_path",
        "current_title"
      ]
    }
  ],
  "apis": [
    "POST /api/assistant/stream",
    "GET /api/recommend/questions",
    "GET /api/conversations"
  ],
  "fields": [
    {
      "name": "question",
      "type": "string",
      "description": "本轮发送给统一流的问题"
    },
    {
      "name": "current_path",
      "type": "string",
      "description": "页面上下文中的当前路由路径"
    },
    {
      "name": "page_context",
      "type": "object",
      "description": "页面上下文只读快照，键为模块标识"
    }
  ],
  "workflows": [
    {
      "id": "open_assistant_playground",
      "name": "打开助手调试台",
      "description": "跳转到助手调试台页面（/assistant）调试统一流",
      "crud": "query",
      "keywords": [
        "助手调试台",
        "调试台",
        "统一流调试",
        "打开调试台"
      ],
      "steps": [
        {
          "type": "navigate",
          "params": {
            "path": "/assistant"
          },
          "description": "跳转至「助手调试台」页面"
        }
      ]
    },
    {
      "id": "assistant_playground__send_question",
      "name": "发送调试问题",
      "description": "在助手调试台输入问题并发送，观察统一流 SSE 帧",
      "crud": "create",
      "permission": "assistant:debug",
      "keywords": [
        "发送问题",
        "调试统一流",
        "测试助手",
        "提问调试"
      ],
      "params_schema": {
        "question": {
          "type": "string",
          "description": "要发送给统一流的问题",
          "required": true
        }
      },
      "steps": [
        {
          "type": "navigate",
          "params": {
            "path": "/assistant"
          },
          "description": "跳转至「助手调试台」页面"
        },
        {
          "type": "form_fill",
          "params": {
            "form": "assistant-input",
            "field": "question",
            "value": "{{question}}"
          },
          "description": "填写调试问题"
        },
        {
          "type": "click",
          "params": {
            "selector": "assistant-send"
          },
          "description": "点击发送按钮"
        }
      ]
    },
    {
      "id": "assistant_playground__new_conversation",
      "name": "在调试台新建对话",
      "description": "在助手调试台新建一个空白会话",
      "crud": "create",
      "permission": "assistant:debug",
      "keywords": [
        "新建对话",
        "开启新对话",
        "清空调试台"
      ],
      "steps": [
        {
          "type": "navigate",
          "params": {
            "path": "/assistant"
          },
          "description": "跳转至「助手调试台」页面"
        },
        {
          "type": "click",
          "params": {
            "selector": "assistant-new-conversation"
          },
          "description": "点击新建对话按钮"
        }
      ]
    },
    {
      "id": "assistant_playground__view_raw_frames",
      "name": "查看原始 SSE 帧",
      "description": "展开助手调试台最近一轮回答的原始 SSE 帧时间线",
      "crud": "query",
      "keywords": [
        "原始帧",
        "查看原始帧",
        "SSE 帧",
        "帧时间线"
      ],
      "steps": [
        {
          "type": "navigate",
          "params": {
            "path": "/assistant"
          },
          "description": "跳转至「助手调试台」页面"
        },
        {
          "type": "click",
          "params": {
            "selector": "assistant-raw-frames"
          },
          "description": "点击查看原始帧"
        }
      ]
    }
  ]
};

export default module;
