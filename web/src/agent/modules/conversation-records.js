// 前端模块与动作描述（页面 import 并 registerModule；同时是前端 KB 生成器的事实源）。
const module = {
  "module": "conversation-records",
  "title": "会话与记录",
  "routePath": "/conversations",
  "component": "conversations/index",
  "permission": "conversations:view",
  "description": "会话与记录页面（路由 /conversations）。管理当前账号的历史会话、问答记录与问数审计，支持查看消息、删除会话与筛选记录。",
  "capabilities": [
    "按标题关键字检索会话并查看会话消息",
    "查看问答记录详情与问数审计 SQL",
    "删除单个会话或批量删除会话"
  ],
  "actions": [
    {
      "name": "queryConversations",
      "description": "按关键字分页筛选会话",
      "params": [
        "keyword"
      ]
    },
    {
      "name": "filterChatRecords",
      "description": "按关键字、场景与状态筛选问答记录",
      "params": [
        "keyword",
        "scene",
        "status"
      ]
    },
    {
      "name": "deleteConversation",
      "description": "按会话标题关键字删除指定会话",
      "params": [
        "conversation_title"
      ]
    }
  ],
  "apis": [
    "GET /api/conversations",
    "GET /api/records",
    "GET /api/audits",
    "DELETE /api/conversations/{id}"
  ],
  "fields": [
    {
      "name": "keyword",
      "type": "string",
      "description": "会话标题或问题关键字"
    },
    {
      "name": "scene",
      "type": "string",
      "description": "问答场景：chat / workflow / data_query"
    },
    {
      "name": "status",
      "type": "string",
      "description": "问答状态：ok / error / interrupted"
    }
  ],
  "workflows": [
    {
      "id": "open_conversations",
      "name": "打开会话与记录",
      "description": "跳转到会话与记录页面（/conversations）",
      "crud": "query",
      "keywords": [
        "会话与记录",
        "会话记录",
        "问答记录",
        "问数审计"
      ],
      "steps": [
        {
          "type": "navigate",
          "params": {
            "path": "/conversations"
          },
          "description": "跳转至「会话与记录」页面"
        }
      ]
    },
    {
      "id": "conversations__filter_records",
      "name": "筛选问答记录",
      "description": "按关键字、场景与状态筛选问答记录",
      "crud": "query",
      "keywords": [
        "筛选问答记录",
        "查询问答记录",
        "按状态筛选记录",
        "问答记录筛选"
      ],
      "params_schema": {
        "keyword": {
          "type": "string",
          "description": "问题关键字",
          "required": false
        },
        "scene": {
          "type": "string",
          "description": "场景",
          "required": false,
          "enum": [
            "chat",
            "workflow",
            "data_query"
          ]
        },
        "status": {
          "type": "string",
          "description": "状态",
          "required": false,
          "enum": [
            "ok",
            "error",
            "interrupted"
          ]
        }
      },
      "steps": [
        {
          "type": "navigate",
          "params": {
            "path": "/conversations"
          },
          "description": "跳转至「会话与记录」页面"
        },
        {
          "type": "click",
          "params": {
            "text": "问答记录"
          },
          "description": "切换到「问答记录」页签"
        },
        {
          "type": "form_fill",
          "params": {
            "form": "record-filter",
            "field": "keyword",
            "value": "{{keyword}}"
          },
          "description": "填写筛选关键字"
        },
        {
          "type": "form_fill",
          "params": {
            "form": "record-filter",
            "field": "scene",
            "value": "{{scene}}"
          },
          "description": "选择场景"
        },
        {
          "type": "form_fill",
          "params": {
            "form": "record-filter",
            "field": "status",
            "value": "{{status}}"
          },
          "description": "选择状态"
        },
        {
          "type": "click",
          "params": {
            "selector": "record-search"
          },
          "description": "点击查询"
        }
      ]
    },
    {
      "id": "conversations__delete",
      "name": "删除会话",
      "description": "删除指定的历史会话及其问答记录",
      "crud": "delete",
      "permission": "conversations:delete",
      "keywords": [
        "删除会话",
        "移除会话",
        "删除对话记录"
      ],
      "params_schema": {
        "conversation_title": {
          "type": "string",
          "description": "待删除会话标题关键字",
          "required": true
        }
      },
      "steps": [
        {
          "type": "navigate",
          "params": {
            "path": "/conversations"
          },
          "description": "跳转至「会话与记录」页面"
        },
        {
          "type": "form_fill",
          "params": {
            "form": "conversation-filter",
            "field": "keyword",
            "value": "{{conversation_title}}"
          },
          "description": "输入会话标题关键字"
        },
        {
          "type": "click",
          "params": {
            "selector": "conversation-search"
          },
          "description": "点击查询"
        },
        {
          "type": "confirm",
          "params": {
            "selector": "conversation-delete-{{conversation_title}}"
          },
          "description": "删除对应的会话"
        }
      ]
    }
  ]
};

export default module;
