// 前端模块与动作描述（页面 import 并 registerModule；同时是前端 KB 生成器的事实源）。
const module = {
  "module": "dashboard",
  "title": "概览",
  "routePath": "/dashboard",
  "component": "dashboard/index",
  "permission": "dashboard:view",
  "description": "概览页面（路由 /dashboard）。展示客户与工单业务指标、工单状态/分类分布、近 7 天工单趋势、最近工单，以及智能助手使用统计与服务状态。",
  "capabilities": [
    "查看客户总数、工单总数、进行中工单与工单总金额",
    "查看工单状态/分类/优先级分布与近 7 天工单趋势",
    "查看最近工单列表",
    "查看智能助手使用统计与服务状态"
  ],
  "actions": [
    {
      "name": "refreshDashboard",
      "description": "刷新概览业务统计、智能统计与服务状态",
      "params": []
    }
  ],
  "apis": [
    "GET /api/dashboard/stats",
    "GET /api/healthz",
    "GET /admin-api/system/status"
  ],
  "fields": [
    {
      "name": "ticketCount",
      "type": "number",
      "description": "工单总数"
    },
    {
      "name": "totalAmount",
      "type": "number",
      "description": "工单总金额（元）"
    }
  ],
  "workflows": [
    {
      "id": "open_dashboard",
      "name": "打开概览页面",
      "description": "跳转到概览页面（/dashboard）查看业务与智能统计",
      "crud": "query",
      "keywords": [
        "概览",
        "首页",
        "仪表盘",
        "工作台",
        "dashboard"
      ],
      "steps": [
        {
          "type": "navigate",
          "params": {
            "path": "/dashboard"
          },
          "description": "跳转至「概览」页面"
        }
      ]
    },
    {
      "id": "dashboard__refresh",
      "name": "刷新概览统计",
      "description": "刷新概览页面的业务统计与服务状态",
      "crud": "query",
      "keywords": [
        "刷新概览",
        "刷新统计",
        "查看工单趋势"
      ],
      "steps": [
        {
          "type": "navigate",
          "params": {
            "path": "/dashboard"
          },
          "description": "跳转至「概览」页面"
        },
        {
          "type": "click",
          "params": {
            "selector": "dashboard-refresh"
          },
          "description": "点击刷新按钮"
        }
      ]
    }
  ]
};

export default module;
