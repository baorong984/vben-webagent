<script setup lang="ts">
import { CheckOutlined, CloseOutlined, SearchOutlined } from '@ant-design/icons-vue';
import { Modal, message } from 'ant-design-vue';
import { onMounted, reactive, ref } from 'vue';

import type { ApprovalItem } from '@/api/governance';
import { governanceApi } from '@/api/governance';
import approvalsModule from '@/agent/modules/approvals.js';
import { useAgentRuntime } from '@/agent/runtime.js';
import { registerModule } from '@/agent/toolRegistry.js';
import { useAuthStore } from '@/store/auth';

registerModule(approvalsModule);

const auth = useAuthStore();
const loading = ref(false);
const items = ref<ApprovalItem[]>([]);
const total = ref(0);
const page = ref(1);
const pageSize = ref(10);
const summary = reactive({ pending: 0, approved: 0, rejected: 0 });
const filterKeyword = ref('');
const filterStatus = ref<string | undefined>(undefined);
const filterRisk = ref<string | undefined>(undefined);

const detailOpen = ref(false);
const activeItem = ref<ApprovalItem | null>(null);

const statusMap: Record<string, { label: string; color: string }> = {
  pending: { label: '待审批', color: 'gold' },
  approved: { label: '已通过', color: 'green' },
  rejected: { label: '已驳回', color: 'red' },
  cancelled: { label: '已撤回', color: 'default' },
};
const riskMap: Record<string, { label: string; color: string }> = {
  low: { label: '低风险', color: 'default' },
  medium: { label: '中风险', color: 'blue' },
  high: { label: '高风险', color: 'red' },
};
const sourceMap: Record<string, string> = {
  assistant: '智能助手',
  mcp: 'MCP 外部调用',
  manual: '人工提交',
};

const columns = [
  { title: 'ID', dataIndex: 'id', key: 'id', width: 64 },
  { title: '申请标题', dataIndex: 'title', key: 'title', ellipsis: true },
  { title: '来源', dataIndex: 'source', key: 'source', width: 108 },
  { title: '风险等级', dataIndex: 'riskLevel', key: 'riskLevel', width: 92 },
  { title: '申请人', dataIndex: 'requesterName', key: 'requesterName', width: 96 },
  { title: '状态', dataIndex: 'status', key: 'status', width: 88 },
  { title: '提交时间', dataIndex: 'createdAt', key: 'createdAt', width: 158 },
  { title: '操作', key: 'actions', width: 196 },
];

async function load(targetPage = page.value) {
  loading.value = true;
  try {
    const res = await governanceApi.approvals({
      page: targetPage,
      pageSize: pageSize.value,
      keyword: filterKeyword.value.trim() || undefined,
      status: filterStatus.value || undefined,
      riskLevel: filterRisk.value || undefined,
    });
    items.value = res.items || [];
    total.value = res.total || 0;
    page.value = res.page || targetPage;
    if (res.summary) {
      summary.pending = res.summary.pending || 0;
      summary.approved = res.summary.approved || 0;
      summary.rejected = res.summary.rejected || 0;
    }
  } finally {
    loading.value = false;
  }
}

async function search() {
  page.value = 1;
  await load(1);
}

function resetFilters() {
  filterKeyword.value = '';
  filterStatus.value = undefined;
  filterRisk.value = undefined;
  void search();
}

function openDetail(item: ApprovalItem) {
  activeItem.value = item;
  detailOpen.value = true;
}

function handleReview(item: ApprovalItem, decision: 'approve' | 'reject') {
  const isApprove = decision === 'approve';
  Modal.confirm({
    title: isApprove ? '审批通过并执行' : '驳回审批申请',
    content: isApprove
      ? `确认通过「${item.title}」？通过后系统将尝试自动无头执行对应工作流。`
      : `确认驳回「${item.title}」？驳回后不会产生任何数据变更。`,
    okText: isApprove ? '通过并执行' : '确认驳回',
    okType: isApprove ? 'primary' : 'danger',
    cancelText: '取消',
    onOk: async () => {
      const res = await governanceApi.reviewApproval(item.id, {
        decision,
        comment: isApprove ? '核实无误，准予执行' : '风险未确认，已驳回',
      });
      message.success(res.execResult || (isApprove ? '已通过' : '已驳回'));
      detailOpen.value = false;
      await load();
    },
  });
}

function handleCancel(item: ApprovalItem) {
  Modal.confirm({
    title: '撤回审批单',
    content: `确认撤回「${item.title}」？`,
    okText: '撤回',
    cancelText: '取消',
    onOk: async () => {
      await governanceApi.cancelApproval(item.id);
      message.success('审批单已撤回');
      await load();
    },
  });
}

useAgentRuntime('approvals', {
  getContext: () => ({
    pendingCount: summary.pending,
    approvedCount: summary.approved,
    rejectedCount: summary.rejected,
    total: total.value,
  }),
  runStep: async (step: any, ctx: any) => {
    const params = step.params || {};
    const wp = ctx?.params || {};
    if (step.type === 'form_fill' && params.form === 'approval-filter') {
      const val = String(params.value ?? '');
      if (params.field === 'keyword') filterKeyword.value = val;
      else if (params.field === 'status') filterStatus.value = val || undefined;
      else if (params.field === 'risk_level') filterRisk.value = val || undefined;
      else return false;
      return { handled: true };
    }
    if (step.type === 'click' && params.selector === 'approval-search') {
      if ('keyword' in wp) filterKeyword.value = String(wp.keyword ?? '');
      if ('status' in wp) filterStatus.value = wp.status ? String(wp.status) : undefined;
      if ('risk_level' in wp) filterRisk.value = wp.risk_level ? String(wp.risk_level) : undefined;
      await search();
      return { handled: true, message: `已筛选审批单，共 ${total.value} 条` };
    }
    return false;
  },
});

onMounted(() => {
  void load();
});
</script>

<template>
  <div class="page">
    <div class="page-header">
      <div>
        <h2 class="page-title">审批中心</h2>
        <div class="page-subtitle">AI 写操作与高风险变更的治理闸门：审批通过后由网关无头工作流执行器自动落库并全程留痕</div>
      </div>
    </div>

    <div class="kpi-row">
      <div class="card kpi-card">
        <div class="kpi-label">待审批</div>
        <div class="kpi-value warn">{{ summary.pending }}</div>
      </div>
      <div class="card kpi-card">
        <div class="kpi-label">已通过</div>
        <div class="kpi-value ok">{{ summary.approved }}</div>
      </div>
      <div class="card kpi-card">
        <div class="kpi-label">已驳回</div>
        <div class="kpi-value bad">{{ summary.rejected }}</div>
      </div>
    </div>

    <div class="card card-pad">
      <div id="approval-filter" class="toolbar">
        <a-input
          v-model:value="filterKeyword"
          allow-clear
          placeholder="标题 / 工作流 / 申请人"
          style="width: 240px"
          @press-enter="search"
        >
          <template #prefix><SearchOutlined style="color: #94a3b8" /></template>
        </a-input>
        <a-select v-model:value="filterStatus" allow-clear placeholder="审批状态" style="width: 120px">
          <a-select-option v-for="(val, key) in statusMap" :key="key" :value="key">{{ val.label }}</a-select-option>
        </a-select>
        <a-select v-model:value="filterRisk" allow-clear placeholder="风险等级" style="width: 120px">
          <a-select-option v-for="(val, key) in riskMap" :key="key" :value="key">{{ val.label }}</a-select-option>
        </a-select>
        <a-button id="approval-search" type="primary" @click="search">查询</a-button>
        <a-button @click="resetFilters">重置</a-button>
      </div>

      <a-table
        :columns="columns"
        :data-source="items"
        :loading="loading"
        :pagination="{
          current: page,
          pageSize,
          total,
          size: 'small',
          showTotal: (t: number) => `共 ${t} 条`,
        }"
        row-key="id"
        size="middle"
        @change="(pag: any) => { pageSize = pag.pageSize; load(pag.current); }"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.key === 'source'">
            <a-tag :bordered="false">{{ sourceMap[record.source] || record.source }}</a-tag>
          </template>
          <template v-else-if="column.key === 'riskLevel'">
            <a-tag :color="riskMap[record.riskLevel]?.color" :bordered="false">
              {{ riskMap[record.riskLevel]?.label || record.riskLevel }}
            </a-tag>
          </template>
          <template v-else-if="column.key === 'status'">
            <a-tag :color="statusMap[record.status]?.color" :bordered="false">
              {{ statusMap[record.status]?.label || record.status }}
            </a-tag>
          </template>
          <template v-else-if="column.key === 'actions'">
            <a-space>
              <a-button size="small" type="link" @click="openDetail(record)">详情</a-button>
              <template v-if="record.status === 'pending' && auth.can('biz:approval:review')">
                <a-button size="small" type="link" @click="handleReview(record, 'approve')">
                  <CheckOutlined /> 通过
                </a-button>
                <a-button danger size="small" type="link" @click="handleReview(record, 'reject')">
                  <CloseOutlined /> 驳回
                </a-button>
              </template>
              <a-button
                v-else-if="record.status === 'pending' && record.requesterId === auth.userInfo?.userId"
                size="small"
                type="link"
                @click="handleCancel(record)"
              >
                撤回
              </a-button>
            </a-space>
          </template>
        </template>
      </a-table>
    </div>

    <a-drawer v-model:open="detailOpen" :title="`审批单 #${activeItem?.id || ''}`" width="560">
      <template v-if="activeItem">
        <a-descriptions :column="2" bordered size="small">
          <a-descriptions-item label="申请标题" :span="2">{{ activeItem.title }}</a-descriptions-item>
          <a-descriptions-item label="来源">{{ sourceMap[activeItem.source] || activeItem.source }}</a-descriptions-item>
          <a-descriptions-item label="风险等级">
            <a-tag :color="riskMap[activeItem.riskLevel]?.color">{{ riskMap[activeItem.riskLevel]?.label }}</a-tag>
          </a-descriptions-item>
          <a-descriptions-item label="关联工作流" :span="2">
            <span class="mono">{{ activeItem.workflowId || '人工申请' }}</span>
          </a-descriptions-item>
          <a-descriptions-item label="申请人">{{ activeItem.requesterName }}</a-descriptions-item>
          <a-descriptions-item label="状态">
            <a-tag :color="statusMap[activeItem.status]?.color">{{ statusMap[activeItem.status]?.label }}</a-tag>
          </a-descriptions-item>
          <a-descriptions-item label="申请原因" :span="2">{{ activeItem.reason || '—' }}</a-descriptions-item>
          <a-descriptions-item label="审批人">{{ activeItem.reviewerName || '—' }}</a-descriptions-item>
          <a-descriptions-item label="审批时间">{{ activeItem.reviewedAt || '—' }}</a-descriptions-item>
          <a-descriptions-item label="审批意见" :span="2">{{ activeItem.reviewComment || '—' }}</a-descriptions-item>
          <a-descriptions-item label="执行结果" :span="2">{{ activeItem.execResult || '—' }}</a-descriptions-item>
        </a-descriptions>
        <h4 class="sub-title">工作流参数载荷（Payload）</h4>
        <pre class="pre-block">{{ JSON.stringify(activeItem.payload || {}, null, 2) }}</pre>
        <div v-if="activeItem.status === 'pending' && auth.can('biz:approval:review')" class="drawer-actions">
          <a-space>
            <a-button type="primary" @click="handleReview(activeItem, 'approve')">通过并自动执行</a-button>
            <a-button danger @click="handleReview(activeItem, 'reject')">驳回</a-button>
          </a-space>
        </div>
      </template>
    </a-drawer>
  </div>
</template>

<style scoped>
.kpi-row {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 14px;
  margin-bottom: 14px;
}

.kpi-card {
  padding: 16px 20px;
}

.kpi-label {
  color: #64748b;
  font-size: 12px;
}

.kpi-value {
  margin-top: 4px;
  font-size: 26px;
  font-weight: 700;
}

.kpi-value.warn { color: #d97706; }
.kpi-value.ok { color: #16a34a; }
.kpi-value.bad { color: #dc2626; }

.sub-title {
  margin: 16px 0 8px;
  color: #334155;
  font-size: 13px;
  font-weight: 600;
}

.drawer-actions {
  margin-top: 16px;
}
</style>
