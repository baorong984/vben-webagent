// 前端模块与动作描述（页面 import 并 registerModule；同时是前端 KB 生成器的事实源）。
const module = {
  "module": "orders",
  "title": "合同订单",
  "routePath": "/orders",
  "component": "orders/index",
  "permission": "biz:order:view",
  "description": "合同订单管理页面（路由 /orders）。支持按关键字、订单状态、产品类型筛选合同订单，受角色数据权限（dataScope）约束，支持新建、编辑状态与删除订单。",
  "capabilities": [
    "按编号/标题/客户/负责人筛选合同订单",
    "新建合同订单（关联客户、产品类型、状态、签约金额、负责人、签约日期）",
    "编辑订单与更新交付状态",
    "删除合同订单"
  ],
  "actions": [
    {
      "name": "queryOrders",
      "description": "按条件筛选合同订单",
      "params": ["keyword", "status", "product_type"]
    },
    {
      "name": "createOrder",
      "description": "新建合同订单",
      "params": ["customer_name", "title", "product_type", "status", "amount", "owner_name"]
    },
    {
      "name": "updateOrderStatus",
      "description": "更新合同订单状态",
      "params": ["title", "status"]
    },
    {
      "name": "deleteOrder",
      "description": "删除合同订单",
      "params": ["title"]
    }
  ],
  "apis": [
    "GET /api/biz/orders",
    "POST /api/biz/orders",
    "PUT /api/biz/orders/{id}",
    "DELETE /api/biz/orders/{id}"
  ],
  "fields": [
    { "name": "orderNo", "type": "string", "description": "合同订单编号" },
    { "name": "title", "type": "string", "description": "合同订单标题" },
    { "name": "productType", "type": "string", "description": "产品类型：标准版 / 企业版 / 私有化部署" },
    { "name": "status", "type": "string", "description": "订单状态：pending / paid / delivering / completed / cancelled" },
    { "name": "amount", "type": "number", "description": "签约金额（元）" },
    { "name": "ownerName", "type": "string", "description": "签约负责人" }
  ],
  "workflows": [
    {
      "id": "open_orders",
      "name": "打开合同订单",
      "description": "跳转到合同订单管理页面（/orders）",
      "crud": "query",
      "keywords": ["合同订单", "订单管理", "订单列表", "打开订单"],
      "steps": [
        { "type": "navigate", "params": { "path": "/orders" }, "description": "跳转到合同订单页面" }
      ]
    },
    {
      "id": "orders__query",
      "name": "筛选合同订单",
      "description": "按关键字、订单状态或产品类型筛选合同订单",
      "crud": "query",
      "featured": true,
      "keywords": ["筛选订单", "查询订单", "待付款订单", "私有化合同", "订单查询"],
      "params_schema": {
        "keyword": { "type": "string", "description": "订单编号/标题/客户/负责人关键字", "required": false },
        "status": {
          "type": "string",
          "description": "订单状态：pending / paid / delivering / completed / cancelled",
          "required": false,
          "enum": ["pending", "paid", "delivering", "completed", "cancelled"]
        },
        "product_type": {
          "type": "string",
          "description": "产品类型：标准版 / 企业版 / 私有化部署",
          "required": false,
          "enum": ["标准版", "企业版", "私有化部署"]
        }
      },
      "steps": [
        { "type": "navigate", "params": { "path": "/orders" }, "description": "跳转到合同订单页面" },
        { "type": "form_fill", "params": { "form": "order-filter", "field": "keyword", "value": "{{keyword}}" }, "description": "填写订单关键字" },
        { "type": "form_fill", "params": { "form": "order-filter", "field": "status", "value": "{{status}}" }, "description": "选择订单状态" },
        { "type": "form_fill", "params": { "form": "order-filter", "field": "product_type", "value": "{{product_type}}" }, "description": "选择产品类型" },
        { "type": "click", "params": { "selector": "order-search" }, "description": "点击查询" }
      ]
    },
    {
      "id": "orders__reset",
      "name": "重置订单筛选",
      "description": "清空合同订单筛选条件并重新加载全部可见订单",
      "crud": "query",
      "keywords": ["重置订单筛选", "清空订单条件", "全部订单"],
      "steps": [
        { "type": "navigate", "params": { "path": "/orders" }, "description": "跳转到合同订单页面" },
        { "type": "click", "params": { "selector": "order-reset" }, "description": "点击重置" }
      ]
    },
    {
      "id": "orders__create",
      "name": "新建合同订单",
      "description": "新建一笔合同订单记录（需确认后提交）",
      "crud": "create",
      "permission": "biz:order:manage",
      "keywords": ["新建订单", "新增合同", "创建订单", "录订单"],
      "params_schema": {
        "title": { "type": "string", "description": "合同订单标题", "required": true },
        "customer_name": { "type": "string", "description": "所属客户名称", "required": true },
        "product_type": {
          "type": "string",
          "description": "产品类型：标准版 / 企业版 / 私有化部署",
          "required": false,
          "enum": ["标准版", "企业版", "私有化部署"]
        },
        "status": {
          "type": "string",
          "description": "订单状态：pending / paid / delivering / completed / cancelled",
          "required": false,
          "enum": ["pending", "paid", "delivering", "completed", "cancelled"]
        },
        "amount": { "type": "number", "description": "签约金额（元）", "required": false },
        "owner_name": { "type": "string", "description": "签约负责人", "required": false }
      },
      "steps": [
        { "type": "navigate", "params": { "path": "/orders" }, "description": "跳转到合同订单页面" },
        { "type": "click", "params": { "selector": "order-create" }, "description": "点击新建订单" },
        { "type": "form_fill", "params": { "form": "order-form", "field": "title", "value": "{{title}}" }, "description": "填写订单标题" },
        { "type": "form_fill", "params": { "form": "order-form", "field": "customer_name", "value": "{{customer_name}}" }, "description": "选择所属客户" },
        { "type": "form_fill", "params": { "form": "order-form", "field": "product_type", "value": "{{product_type}}" }, "description": "选择产品类型" },
        { "type": "form_fill", "params": { "form": "order-form", "field": "status", "value": "{{status}}" }, "description": "选择订单状态" },
        { "type": "form_fill", "params": { "form": "order-form", "field": "amount", "value": "{{amount}}" }, "description": "填写签约金额" },
        { "type": "form_fill", "params": { "form": "order-form", "field": "owner_name", "value": "{{owner_name}}" }, "description": "填写签约负责人" },
        { "type": "confirm", "params": { "selector": "order-save" }, "description": "确认保存订单" }
      ]
    },
    {
      "id": "orders__update_status",
      "name": "更新订单状态",
      "description": "按订单标题或编号更新合同订单状态（需确认）",
      "crud": "update",
      "permission": "biz:order:manage",
      "keywords": ["修改订单状态", "更新订单", "订单已付款", "订单已完成"],
      "params_schema": {
        "title": { "type": "string", "description": "合同订单标题或编号", "required": true },
        "status": {
          "type": "string",
          "description": "目标状态：pending / paid / delivering / completed / cancelled",
          "required": true,
          "enum": ["pending", "paid", "delivering", "completed", "cancelled"]
        }
      },
      "steps": [
        { "type": "navigate", "params": { "path": "/orders" }, "description": "跳转到合同订单页面" },
        { "type": "form_fill", "params": { "form": "order-filter", "field": "keyword", "value": "{{title}}" }, "description": "按标题定位订单" },
        { "type": "click", "params": { "selector": "order-search" }, "description": "点击查询" },
        { "type": "click", "params": { "selector": "order-edit-{{title}}" }, "description": "打开订单编辑弹窗" },
        { "type": "form_fill", "params": { "form": "order-form", "field": "status", "value": "{{status}}" }, "description": "修改订单状态" },
        { "type": "confirm", "params": { "selector": "order-save" }, "description": "确认保存" }
      ]
    },
    {
      "id": "orders__delete",
      "name": "删除合同订单",
      "description": "删除指定标题或编号的合同订单（高风险操作，需确认或走审批）",
      "crud": "delete",
      "permission": "biz:order:manage",
      "keywords": ["删除订单", "移除合同", "作废订单"],
      "params_schema": {
        "title": { "type": "string", "description": "合同订单标题或编号", "required": true }
      },
      "steps": [
        { "type": "navigate", "params": { "path": "/orders" }, "description": "跳转到合同订单页面" },
        { "type": "form_fill", "params": { "form": "order-filter", "field": "keyword", "value": "{{title}}" }, "description": "按标题定位订单" },
        { "type": "click", "params": { "selector": "order-search" }, "description": "点击查询" },
        { "type": "confirm", "params": { "selector": "order-delete-{{title}}" }, "description": "确认删除订单" }
      ]
    }
  ]
};

export default module;
