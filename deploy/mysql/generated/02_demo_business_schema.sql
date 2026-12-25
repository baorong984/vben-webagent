-- GENERATED FILE: do not edit by hand.
-- Source: db/schema/demo_tables.json + scripts/kb/generate_backend_kb.py
-- Target: database webagent_demo (MySQL 8.0)
USE webagent_demo;

CREATE TABLE IF NOT EXISTS `demo_customers` (
  `id` BIGINT NOT NULL AUTO_INCREMENT COMMENT '客户ID',
  `name` VARCHAR(64) NOT NULL COMMENT '客户名称',
  `region` VARCHAR(32) NOT NULL COMMENT '所属区域：华东 / 华北 / 华南 / 西南',
  `contact_phone` VARCHAR(32) NULL COMMENT '联系电话',
  PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci COMMENT='演示客户维度表';

CREATE TABLE IF NOT EXISTS `demo_tickets` (
  `id` BIGINT NOT NULL AUTO_INCREMENT COMMENT '工单ID',
  `customer_id` BIGINT NOT NULL COMMENT '所属客户ID（关联 demo_customers.id）',
  `title` VARCHAR(128) NOT NULL COMMENT '工单标题',
  `category` VARCHAR(32) NOT NULL COMMENT '工单分类：巡检 / 维修 / 咨询',
  `status` VARCHAR(16) NOT NULL COMMENT '工单状态：open / processing / resolved / closed',
  `priority` VARCHAR(16) NOT NULL COMMENT '优先级：low / medium / high',
  `amount` DECIMAL(12,2) NOT NULL COMMENT '工单金额（元）',
  `contact_phone` VARCHAR(32) NULL COMMENT '联系人电话',
  `created_date` DATE NOT NULL COMMENT '创建日期',
  PRIMARY KEY (`id`),
  KEY `idx_demo_tickets_customer` (`customer_id`),
  KEY `idx_demo_tickets_status` (`status`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci COMMENT='演示工单事实表';
