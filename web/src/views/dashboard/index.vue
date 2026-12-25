<script setup lang="ts">
import {
  CheckCircleOutlined,
  ClockCircleOutlined,
  MessageOutlined,
  ReloadOutlined,
} from '@ant-design/icons-vue';
import * as echarts from 'echarts';
import { computed, nextTick, onBeforeUnmount, onMounted, ref } from 'vue';
import { useRouter } from 'vue-router';

import type { ControlStatus } from '@/api/control';
import { controlApi } from '@/api/control';
import type { DashboardStats, GatewayHealth, RecentTicket } from '@/api/conversations';
import { conversationApi } from '@/api/conversations';
import dashboardModule from '@/agent/modules/dashboard.js';
import { useAgentRuntime } from '@/agent/runtime.js';
import { registerModule } from '@/agent/toolRegistry.js';
import { formatLocal } from '@/utils/time';

registerModule(dashboardModule);

const router = useRouter();
const loading = ref(true);
const stats = ref<DashboardStats | null>(null);
const gateway = ref<GatewayHealth | null>(null);
const control = ref<ControlStatus | null>(null);
const trendEl = ref<HTMLDivElement | null>(null);
const statusEl = ref<HTMLDivElement | null>(null);
let trendChart: echarts.ECharts | null = null;
let statusChart: echarts.ECharts | null = null;

const ticketStatusLabels: Record<string, string> = {
  open: '待处理',
  processing: '处理中',
  resolved: '已解决',
  closed: '已关闭',
};
const ticketStatusColors: Record<string, string> = {
  open: '#2563eb',
  processing: '#f59e0b',
  resolved: '#10b981',
  closed: '#94a3b8',
};
const priorityLabels: Record<string, string> = { low: '低', medium: '中', high: '高' };
const priorityColor: Record<string, string> = { low: 'default', medium: 'blue', high: 'red' };

const business = computed(() => stats.value?.business);
const weekNewTickets = computed(() =>
  (business.value?.trend || []).reduce((sum, item) => sum + (item.ticketCount || 0), 0),
);

const recentColumns = [
  { title: '创建日期', dataIndex: 'createdDate', key: 'createdDate', width: 110 },
  { title: '工单标题', dataIndex: 'title', key: 'title', ellipsis: true },
  { title: '客户', dataIndex: 'customerName', key: 'customerName', width: 170, ellipsis: true },
  { title: '分类', dataIndex: 'category', key: 'category', width: 74 },
  { title: '状态', dataIndex: 'status', key: 'status', width: 88 },
  { title: '优先级', dataIndex: 'priority', key: 'priority', width: 78 },
  { title: '金额', dataIndex: 'amount', key: 'amount', width: 100 },
];

const gatewayModeText = computed(() => {
  if (!gateway.value) return '未知';
  return gateway.value.mode === 'lab' ? 'lab 中继模式' : '离线演示模式';
});

function formatMoney(value?: number) {
  return `¥${Number(value || 0).toLocaleString('zh-CN', { minimumFractionDigits: 2, maximumFractionDigits: 2 })}`;
}

function renderCharts() {
  const biz = business.value;
  if (trendEl.value) {
    trendChart = trendChart || echarts.init(trendEl.value);
    const trend = biz?.trend || [];
    trendChart.setOption(
      {
        tooltip: { trigger: 'axis' },
        legend: { top: 0, textStyle: { color: '#64748b' } },
        grid: { left: 44, right: 56, top: 40, bottom: 28, containLabel: true },
        xAxis: {
          type: 'category',
          data: trend.map((item) => item.date.slice(5)),
          axisLine: { lineStyle: { color: '#e2e8f0' } },
          axisLabel: { color: '#94a3b8' },
        },
        yAxis: [
          {
            type: 'value',
            minInterval: 1,
            splitLine: { lineStyle: { color: '#eef2f7' } },
            axisLabel: { color: '#94a3b8' },
          },
          {
            type: 'value',
            splitLine: { show: false },
            axisLabel: { color: '#94a3b8', formatter: '¥{value}' },
          },
        ],
        series: [
          {
            name: '新增工单',
            type: 'bar',
            barMaxWidth: 26,
            itemStyle: { color: '#3b82f6', borderRadius: [5, 5, 0, 0] },
            data: trend.map((item) => item.ticketCount),
          },
          {
            name: '工单金额',
            type: 'line',
            yAxisIndex: 1,
            smooth: true,
            symbolSize: 6,
            lineStyle: { color: '#10b981', width: 2.5 },
            itemStyle: { color: '#10b981' },
            data: trend.map((item) => item.amount),
          },
        ],
      },
      true,
    );
    trendChart.resize();
  }
  if (statusEl.value) {
    statusChart = statusChart || echarts.init(statusEl.value);
    const breakdown = biz?.statusBreakdown || [];
    statusChart.setOption(
      {
        tooltip: { trigger: 'item' },
        legend: { bottom: 0, textStyle: { color: '#64748b' } },
        series: [
          {
            type: 'pie',
            radius: ['42%', '68%'],
            center: ['50%', '44%'],
            itemStyle: { borderColor: '#fff', borderRadius: 6, borderWidth: 2 },
            label: { color: '#475569', formatter: '{b}: {c}' },
            data: breakdown.map((item) => ({
              name: ticketStatusLabels[item.name] || item.name,
              value: item.count,
              itemStyle: { color: ticketStatusColors[item.name] || '#6366f1' },
            })),
          },
        ],
      },
      true,
    );
    statusChart.resize();
  }
}

function handleResize() {
  trendChart?.resize();
  statusChart?.resize();
}

async function load() {
  loading.value = true;
  try {
    const [statsRes, gwRes, ctrlRes] = await Promise.all([
      conversationApi.dashboard().catch(() => null),
      conversationApi.gatewayHealth().catch(() => null),
      controlApi.systemStatus().catch(() => null),
    ]);
    stats.value = statsRes;
    gateway.value = gwRes;
    control.value = ctrlRes;
    await nextTick();
    renderCharts();
  } finally {
    loading.value = false;
  }
}

function openTicketStatus(record: RecentTicket) {
  void router.push({ path: '/tickets', query: { keyword: record.title } });
}

useAgentRuntime('dashboard', {
  getContext: () => {
    const biz = stats.value?.business;
    return {
      customerCount: biz?.customerCount ?? 0,
      ticketCount: biz?.ticketCount ?? 0,
      activeTicketCount: biz?.activeTicketCount ?? 0,
      totalAmount: biz?.totalAmount ?? 0,
      statusBreakdown: (biz?.statusBreakdown || []).map((item) => ({
        status: ticketStatusLabels[item.name] || item.name,
        count: item.count,
      })),
      categoryBreakdown: (biz?.categoryBreakdown || []).map((item) => ({
        category: item.name,
        count: item.count,
      })),
      recentTickets: (biz?.recentTickets || []).slice(0, 5).map((item) => ({
        title: item.title,
        customerName: item.customerName,
        status: ticketStatusLabels[item.status] || item.status,
        priority: priorityLabels[item.priority] || item.priority,
      })),
      assistant: stats.value
        ? { conversations: stats.value.conversationCount, records: stats.value.recordCount }
        : undefined,
    };
  },
  runStep: async (step: any) => {
    if (step.type === 'click' && step.params?.selector === 'dashboard-refresh') {
      await load();
      const biz = stats.value?.business;
      return {
        handled: true,
        message: `概览已刷新：客户 ${biz?.customerCount ?? 0} 位、工单 ${biz?.ticketCount ?? 0} 条、进行中 ${biz?.activeTicketCount ?? 0} 条`,
      };
    }
    return false;
  },
});

onMounted(() => {
  window.addEventListener('resize', handleResize);
  void load();
});

onBeforeUnmount(() => {
  window.removeEventListener('resize', handleResize);
  trendChart?.dispose();
  statusChart?.dispose();
});
</script>

<template>
  <div class="page">
    <div class="page-header">
      <div>
        <h2 class="page-title">概览</h2>
        <div class="page-subtitle">客户与工单业务概况、智能助手使用统计与服务健康状态</div>
      </div>
      <a-button id="dashboard-refresh" :loading="loading" @click="load">
        <template #icon><ReloadOutlined /></template>
        刷新
      </a-button>
    </div>

    <a-spin :spinning="loading && !stats">
      <div class="stat-grid">
        <div class="stat-card">
          <div class="stat-label">客户总数</div>
          <div class="stat-value">{{ business?.customerCount ?? 0 }}</div>
          <div class="stat-hint">已建档客户</div>
        </div>
        <div class="stat-card">
          <div class="stat-label">工单总数</div>
          <div class="stat-value">{{ business?.ticketCount ?? 0 }}</div>
          <div class="stat-hint">进行中（待处理 + 处理中）{{ business?.activeTicketCount ?? 0 }} 条</div>
        </div>
        <div class="stat-card">
          <div class="stat-label">工单总金额</div>
          <div class="stat-value">{{ formatMoney(business?.totalAmount) }}</div>
          <div class="stat-hint">全部工单金额合计</div>
        </div>
        <div class="stat-card">
          <div class="stat-label">近 7 天新增工单</div>
          <div class="stat-value">{{ weekNewTickets }}</div>
          <div class="stat-hint">按创建日期统计</div>
        </div>
      </div>

      <a-row :gutter="16">
        <a-col :lg="15" :xs="24">
          <div class="card card-pad">
            <div class="section-title">近 7 天工单趋势</div>
            <div ref="trendEl" class="trend-chart" />
          </div>
        </a-col>
        <a-col :lg="9" :xs="24">
          <div class="card card-pad">
            <div class="section-title">工单状态分布</div>
            <div ref="statusEl" class="trend-chart" />
          </div>
        </a-col>
      </a-row>

      <a-row :gutter="16" class="second-row">
        <a-col :lg="15" :xs="24">
          <div class="card card-pad">
            <div class="section-title">
              <span>最近工单</span>
              <a-button size="small" type="link" @click="router.push('/tickets')">查看全部</a-button>
            </div>
            <a-table
              :columns="recentColumns"
              :data-source="business?.recentTickets || []"
              :locale="{ emptyText: '暂无工单数据' }"
              :pagination="false"
              row-key="id"
              size="middle"
              @row-click="openTicketStatus"
            >
              <template #bodyCell="{ column, record }">
                <template v-if="column.key === 'status'">
                  <a-tag :bordered="false">{{ ticketStatusLabels[record.status] || record.status }}</a-tag>
                </template>
                <template v-else-if="column.key === 'priority'">
                  <a-tag :color="priorityColor[record.priority]" :bordered="false">
                    {{ priorityLabels[record.priority] || record.priority }}
                  </a-tag>
                </template>
                <template v-else-if="column.key === 'amount'">
                  {{ formatMoney(record.amount) }}
                </template>
              </template>
            </a-table>
          </div>
        </a-col>
        <a-col :lg="9" :xs="24">
          <div class="card card-pad smart-card">
            <div class="section-title">智能助手与服务状态</div>
            <div class="smart-grid">
              <div>
                <div class="smart-value">{{ stats?.conversationCount ?? 0 }}</div>
                <div class="smart-label"><MessageOutlined /> 会话总数</div>
              </div>
              <div>
                <div class="smart-value">{{ stats?.recordCount ?? 0 }}</div>
                <div class="smart-label"><CheckCircleOutlined /> 问答轮次</div>
              </div>
              <div>
                <div class="smart-value">{{ stats?.successRate ?? 0 }}%</div>
                <div class="smart-label"><CheckCircleOutlined /> 成功率</div>
              </div>
              <div>
                <div class="smart-value">{{ stats?.avgDurationMs ?? 0 }}<span class="unit"> ms</span></div>
                <div class="smart-label"><ClockCircleOutlined /> 平均耗时</div>
              </div>
            </div>

            <div class="service-list">
              <div class="service-row">
                <span>Go 网关（{{ gatewayModeText }}）</span>
                <a-tag :color="gateway?.status === 'ok' ? 'green' : 'red'">
                  {{ gateway?.status === 'ok' ? '在线' : '未知' }}
                </a-tag>
              </div>
              <div class="service-row">
                <span>FastAPI 控制面 · KB {{ control?.kb?.frontend_version || '—' }}</span>
                <a-tag :color="control ? (control.kb.ok ? 'green' : 'orange') : 'red'">
                  {{ control ? (control.kb.ok ? '正常' : `问题 ${control.kb.issues}`) : '不可达' }}
                </a-tag>
              </div>
              <div class="service-row">
                <span>模型转发器{{ control?.forwarder?.forwarder?.model ? ` · ${control.forwarder.forwarder.model}` : '' }}</span>
                <a-tag :color="control?.forwarder?.reachable ? 'green' : 'default'">
                  {{ control?.forwarder?.reachable ? '可达' : '不可达' }}
                </a-tag>
              </div>
              <div class="service-row">
                <span>lab 评测与 Trace</span>
                <a-tag :color="control?.lab?.root_configured ? 'blue' : 'default'">
                  {{ control?.lab?.root_configured ? '已配置' : '未配置' }}
                </a-tag>
              </div>
            </div>
          </div>
        </a-col>
      </a-row>
    </a-spin>
  </div>
</template>

<style scoped>
.unit {
  color: #94a3b8;
  font-size: 13px;
  font-weight: 500;
}

.trend-chart {
  height: 260px;
  width: 100%;
}

.second-row {
  margin-top: 16px;
}

.smart-grid {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 12px;
  margin-bottom: 12px;
}

.smart-grid > div {
  padding: 10px 12px;
  border-radius: 10px;
  background: #f8fafc;
}

.smart-value {
  color: #0f172a;
  font-size: 20px;
  font-weight: 650;
}

.smart-label {
  display: flex;
  align-items: center;
  gap: 5px;
  margin-top: 2px;
  color: #64748b;
  font-size: 12px;
}

.service-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 8px 0;
  color: #334155;
  font-size: 13px;
  border-bottom: 1px dashed #eef2f7;
}

.service-row:last-child {
  border-bottom: none;
}
</style>
