// 前端模块与动作描述（页面 import 并 registerModule；同时是前端 KB 生成器的事实源）。
const module = {
  "module": "approvals",
  "title": "审批中心",
  "routePath": "/approvals",
  "component": "approvals/index",
  "permission": "biz:approval:view",
  "description": "AI 与高风险操作审批中心（路由 /approvals）。承接智能助手、MCP 外部调用与人工提交的待复核申请，支持通过后自动无头执行工作流、驳回与撤回。",
  "capabilities": [
    "按关键字、状态、风险等级与来源筛选审批单",
    "查看审批参数载荷与执行结果",
    "审批通过并自动执行关联工作流",
    "驳回或撤回待审批申请"
  ],
  "actions": [
    {
      "name": "queryApprovals",
      "description": "筛选审批申请列表",
      "params": ["keyword", "status", "risk_level"]
    },
    {
      "name": "reviewApproval",
      "description": "审批通过或驳回",
      "params": ["id", "decision", "comment"]
    }
  ],
  "apis": [
    "GET /api/approvals",
    "POST /api/approvals",
    "POST /api/approvals/{id}/review",
    "POST /api/approvals/{id}/cancel"
  ],
  "fields": [
    { "name": "title", "type": "string", "description": "审批单标题" },
    { "name": "source", "type": "string", "description": "来源：assistant / mcp / manual" },
    { "name": "riskLevel", "type": "string", "description": "风险等级：low / medium / high" },
    { "name": "status", "type": "string", "description": "状态：pending / approved / rejected / cancelled" }
  ],
  "workflows": [
    {
      "id": "open_approvals",
      "name": "打开审批中心",
      "description": "跳转到审批中心页面（/approvals）",
      "crud": "query",
      "keywords": ["审批中心", "待审批", "审批列表", "打开审批"],
      "steps": [
        { "type": "navigate", "params": { "path": "/approvals" }, "description": "跳转到审批中心页面" }
      ]
    },
    {
      "id": "approvals__query",
      "name": "筛选审批单",
      "description": "按状态或风险等级筛选审批申请",
      "crud": "query",
      "featured": true,
      "keywords": ["查询审批", "筛选审批", "高风险审批", "查看待审批"],
      "params_schema": {
        "keyword": { "type": "string", "description": "标题、工作流或申请人关键字", "required": false },
        "status": {
          "type": "string",
          "description": "审批状态：pending / approved / rejected / cancelled",
          "required": false,
          "enum": ["pending", "approved", "rejected", "cancelled"]
        },
        "risk_level": {
          "type": "string",
          "description": "风险等级：low / medium / high",
          "required": false,
          "enum": ["low", "medium", "high"]
        }
      },
      "steps": [
        { "type": "navigate", "params": { "path": "/approvals" }, "description": "跳转到审批中心页面" },
        { "type": "form_fill", "params": { "form": "approval-filter", "field": "keyword", "value": "{{keyword}}" }, "description": "填写搜索关键字" },
        { "type": "form_fill", "params": { "form": "approval-filter", "field": "status", "value": "{{status}}" }, "description": "选择审批状态" },
        { "type": "form_fill", "params": { "form": "approval-filter", "field": "risk_level", "value": "{{risk_level}}" }, "description": "选择风险等级" },
        { "type": "click", "params": { "selector": "approval-search" }, "description": "点击查询" }
      ]
    }
  ]
};

export default module;
