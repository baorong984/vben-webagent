<script setup lang="ts">
import { ReloadOutlined, SearchOutlined } from '@ant-design/icons-vue';
import * as echarts from 'echarts';
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref } from 'vue';

import type { WorkflowDef, WorkflowGroup } from '@/api/control';
import { controlApi } from '@/api/control';
import workflowManagementModule from '@/agent/modules/workflow-management.js';
import { selectorSuffix, useAgentRuntime } from '@/agent/runtime.js';
import { registerModule } from '@/agent/toolRegistry.js';

registerModule(workflowManagementModule);

const loading = ref(true);
const groups = ref<WorkflowGroup[]>([]);
const metadata = ref<Record<string, any>>({});
interface WorkflowFilter {
  module?: string;
  crud?: string;
  keyword: string;
}
const filter = reactive<WorkflowFilter>({ keyword: '' });
const applied = reactive<WorkflowFilter>({ keyword: '' });
const detailOpen = ref(false);
const detail = ref<{ module: string; routePath: string; workflow: WorkflowDef } | null>(null);

const moduleChartEl = ref<HTMLDivElement | null>(null);
const crudChartEl = ref<HTMLDivElement | null>(null);
let moduleChart: echarts.ECharts | null = null;
let crudChart: echarts.ECharts | null = null;

const crudMeta: Record<string, { label: string; color: string }> = {
  query: { label: '查询', color: 'blue' },
  create: { label: '新增', color: 'green' },
  update: { label: '修改', color: 'orange' },
  delete: { label: '删除', color: 'red' },
};

const allWorkflows = computed(() => groups.value.flatMap((g) => g.workflows));
const moduleOptions = computed(() => groups.value.map((g) => g.module));

const filteredGroups = computed(() => {
  const keyword = applied.keyword.trim().toLowerCase();
  return groups.value
    .filter((g) => !applied.module || g.module === applied.module)
    .map((g) => ({
      ...g,
      workflows: g.workflows.filter((wf) => {
        if (applied.crud && wf.crud !== applied.crud) {
          return false;
        }
        if (!keyword) {
          return true;
        }
        const haystack = [wf.id, wf.name, wf.description, ...(wf.keywords || [])]
          .join(' ')
          .toLowerCase();
        return haystack.includes(keyword);
      }),
    }))
    .filter((g) => g.workflows.length > 0);
});

const visibleCount = computed(() =>
  filteredGroups.value.reduce((sum, g) => sum + g.workflows.length, 0),
);

const workflowColumns = [
  { title: '工作流', dataIndex: 'name', key: 'name', ellipsis: true },
  { title: 'ID', dataIndex: 'id', key: 'id', width: 220, ellipsis: true },
  { title: 'CRUD', dataIndex: 'crud', key: 'crud', width: 82 },
  { title: '关键词', dataIndex: 'keywords', key: 'keywords', width: 220, ellipsis: true },
  { title: '步骤', key: 'steps', width: 70 },
  { title: '操作', key: 'actions', width: 80 },
];

const paramRows = computed(() => {
  const schema = detail.value?.workflow.params_schema || {};
  return Object.entries(schema).map(([key, value]) => ({
    key,
    type: value.type || '—',
    required: value.required ? '是' : '否',
    description: value.description || '',
    enum: (value.enum || []).join(' / '),
  }));
});

const paramColumns = [
  { title: '参数', dataIndex: 'key', key: 'key', width: 130 },
  { title: '类型', dataIndex: 'type', key: 'type', width: 84 },
  { title: '必填', dataIndex: 'required', key: 'required', width: 64 },
  { title: '说明', dataIndex: 'description', key: 'description' },
  { title: '枚举', dataIndex: 'enum', key: 'enum', width: 160 },
];

function applyFilter() {
  applied.module = filter.module;
  applied.crud = filter.crud;
  applied.keyword = filter.keyword;
}

function resetFilter() {
  filter.module = undefined;
  filter.crud = undefined;
  filter.keyword = '';
  applyFilter();
}

function openDetail(module: string, routePath: string, workflow: WorkflowDef) {
  detail.value = { module, routePath, workflow };
  detailOpen.value = true;
}

function renderCharts() {
  if (moduleChartEl.value) {
    moduleChart = moduleChart || echarts.init(moduleChartEl.value);
    moduleChart.setOption(
      {
        tooltip: { trigger: 'axis' },
        grid: { left: 16, right: 16, top: 20, bottom: 8, containLabel: true },
        xAxis: {
          type: 'category',
          data: groups.value.map((g) => g.module),
          axisLabel: { color: '#64748b', interval: 0, fontSize: 11 },
          axisLine: { lineStyle: { color: '#e2e8f0' } },
        },
        yAxis: {
          type: 'value',
          minInterval: 1,
          splitLine: { lineStyle: { color: '#eef2f7' } },
          axisLabel: { color: '#94a3b8' },
        },
        series: [
          {
            type: 'bar',
            barMaxWidth: 38,
            itemStyle: { color: '#3b82f6', borderRadius: [6, 6, 0, 0] },
            label: { show: true, position: 'top', color: '#475569', fontSize: 11 },
            data: groups.value.map((g) => g.workflows.length),
          },
        ],
      },
      true,
    );
    moduleChart.resize();
  }
  if (crudChartEl.value) {
    crudChart = crudChart || echarts.init(crudChartEl.value);
    const counts: Record<string, number> = { query: 0, create: 0, update: 0, delete: 0 };
    for (const wf of allWorkflows.value) {
      if (counts[wf.crud] !== undefined) {
        counts[wf.crud] += 1;
      }
    }
    crudChart.setOption(
      {
        tooltip: { trigger: 'item' },
        legend: { bottom: 0, textStyle: { color: '#64748b' } },
        color: ['#2563eb', '#10b981', '#f59e0b', '#ef4444'],
        series: [
          {
            type: 'pie',
            radius: ['42%', '68%'],
            center: ['50%', '44%'],
            itemStyle: { borderColor: '#fff', borderRadius: 6, borderWidth: 2 },
            label: { formatter: '{b}: {c}', color: '#475569' },
            data: [
              { name: crudMeta.query.label, value: counts.query },
              { name: crudMeta.create.label, value: counts.create },
              { name: crudMeta.update.label, value: counts.update },
              { name: crudMeta.delete.label, value: counts.delete },
            ],
          },
        ],
      },
      true,
    );
    crudChart.resize();
  }
}

async function load() {
  loading.value = true;
  try {
    const res = await controlApi.frontendWorkflows();
    groups.value = res.groups || [];
    metadata.value = res.metadata || {};
    await nextTick();
    renderCharts();
  } finally {
    loading.value = false;
  }
}

function handleResize() {
  moduleChart?.resize();
  crudChart?.resize();
}

function applyWorkflowFilterParams(params: Record<string, any>) {
  if ('module' in params) {
    filter.module = params.module ? String(params.module) : undefined;
  }
  if ('crud' in params) {
    filter.crud = params.crud ? String(params.crud) : undefined;
  }
  if ('keyword' in params) {
    filter.keyword = String(params.keyword ?? '');
  }
}

async function resolveWorkflow(keyword: string) {
  if (!groups.value.length) {
    await load();
  }
  const lower = keyword.trim().toLowerCase();
  const matches = () => {
    const items: Array<{ module: string; routePath: string; workflow: WorkflowDef }> = [];
    for (const group of filteredGroups.value) {
      for (const workflow of group.workflows) {
        items.push({ module: group.module, routePath: group.routePath, workflow });
      }
    }
    return items;
  };
  let found = matches().find((item) => item.workflow.id === keyword);
  if (!found) {
    found = matches().find(
      (item) =>
        item.workflow.name.toLowerCase().includes(lower) ||
        item.workflow.id.toLowerCase().includes(lower) ||
        (item.workflow.keywords || []).some((word) => String(word).toLowerCase().includes(lower)),
    );
  }
  if (!found) {
    filter.module = undefined;
    filter.crud = undefined;
    filter.keyword = keyword;
    applyFilter();
    found = matches().find(
      (item) =>
        item.workflow.id.toLowerCase().includes(lower) ||
        item.workflow.name.toLowerCase().includes(lower),
    );
  }
  if (!found) {
    throw new Error(`未找到匹配的工作流「${keyword}」`);
  }
  return found;
}

useAgentRuntime('workflow-management', {
  getContext: () => ({
    keyword: applied.keyword || '',
    module: applied.module || '',
    crud: applied.crud || '',
    moduleCount: groups.value.length,
    workflowCount: allWorkflows.value.length,
    filteredCount: visibleCount.value,
    detailOpen: detailOpen.value ? detail.value?.workflow?.id || '' : '',
  }),
  runStep: async (step: any, ctx: any) => {
    const params = step.params || {};
    const workflowParams = ctx?.params || {};
    if (step.type === 'form_fill') {
      if (params.form !== 'workflow-filter') {
        return false;
      }
      const value = String(params.value ?? '');
      if (params.field === 'keyword') {
        filter.keyword = value;
      } else if (params.field === 'module') {
        filter.module = value || undefined;
      } else if (params.field === 'crud') {
        filter.crud = value || undefined;
      } else {
        return false;
      }
      return { handled: true };
    }
    if (step.type === 'click') {
      if (params.selector === 'workflow-search') {
        if (!groups.value.length) {
          await load();
        }
        applyWorkflowFilterParams(workflowParams);
        applyFilter();
        return { handled: true, message: `已筛选工作流，共 ${visibleCount.value} 条` };
      }
      const keyword = selectorSuffix(params.selector, 'workflow-view-');
      if (keyword !== null) {
        if (!groups.value.length) {
          await load();
        }
        const found = await resolveWorkflow(keyword);
        openDetail(found.module, found.routePath, found.workflow);
        return { handled: true, message: `已打开工作流「${found.workflow.name}」详情` };
      }
      return false;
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
  moduleChart?.dispose();
  crudChart?.dispose();
});
</script>

<template>
  <div class="page">
    <div class="page-header">
      <div>
        <h2 class="page-title">工作流管理</h2>
        <div class="page-subtitle">
          浏览前端工作流知识库中的全部工作流定义（只读视图）：模块分组、CRUD 分布、步骤与参数
          schema
        </div>
      </div>
      <div class="header-right">
        <a-tag :bordered="false">KB v{{ metadata.version || '—' }}</a-tag>
        <a-tag :bordered="false">{{ groups.length }} 个模块</a-tag>
        <a-tag :bordered="false">{{ allWorkflows.length }} 条工作流</a-tag>
        <a-button :loading="loading" @click="load">
          <template #icon><ReloadOutlined /></template>
          刷新
        </a-button>
      </div>
    </div>

    <a-row :gutter="16" class="chart-row">
      <a-col :lg="14" :xs="24">
        <div class="card card-pad">
          <div class="section-title">各模块工作流数量</div>
          <div ref="moduleChartEl" class="chart-box" />
        </div>
      </a-col>
      <a-col :lg="10" :xs="24">
        <div class="card card-pad">
          <div class="section-title">CRUD 类型分布</div>
          <div ref="crudChartEl" class="chart-box" />
        </div>
      </a-col>
    </a-row>

    <div class="card card-pad">
      <div id="workflow-filter" class="toolbar">
        <a-select
          v-model:value="filter.module"
          allow-clear
          placeholder="模块"
          style="width: 210px"
        >
          <a-select-option v-for="name in moduleOptions" :key="name" :value="name">
            {{ name }}
          </a-select-option>
        </a-select>
        <a-select v-model:value="filter.crud" allow-clear placeholder="CRUD 类型" style="width: 140px">
          <a-select-option value="query">query · 查询</a-select-option>
          <a-select-option value="create">create · 新增</a-select-option>
          <a-select-option value="update">update · 修改</a-select-option>
          <a-select-option value="delete">delete · 删除</a-select-option>
        </a-select>
        <a-input
          id="workflow-filter-keyword"
          v-model:value="filter.keyword"
          allow-clear
          placeholder="按名称、ID、描述或关键词筛选"
          style="width: 280px"
          @press-enter="applyFilter"
        >
          <template #prefix><SearchOutlined style="color: #94a3b8" /></template>
        </a-input>
        <a-button id="workflow-search" type="primary" @click="applyFilter">查询</a-button>
        <a-button @click="resetFilter">重置</a-button>
        <span class="muted result-count">当前显示 {{ visibleCount }} 条</span>
      </div>

      <a-spin :spinning="loading">
        <a-empty v-if="!loading && !filteredGroups.length" description="没有符合条件的工作流" />
        <div v-for="group in filteredGroups" :key="group.module" class="group-block">
          <div class="group-head">
            <div>
              <div class="group-title">
                {{ group.module }}
                <a-tag :bordered="false">{{ group.routePath || '—' }}</a-tag>
              </div>
              <div class="group-desc">{{ group.description }}</div>
            </div>
            <a-tag :bordered="false">{{ group.workflows.length }} 条</a-tag>
          </div>
          <a-table
            :columns="workflowColumns"
            :data-source="group.workflows"
            :pagination="false"
            row-key="id"
            size="small"
          >
            <template #bodyCell="{ column, record }">
              <template v-if="column.key === 'crud'">
                <a-tag :color="crudMeta[record.crud]?.color" :bordered="false">
                  {{ crudMeta[record.crud]?.label || record.crud }}
                </a-tag>
              </template>
              <template v-else-if="column.key === 'keywords'">
                <span class="muted">{{ (record.keywords || []).join('、') || '—' }}</span>
              </template>
              <template v-else-if="column.key === 'steps'">
                {{ record.steps?.length || 0 }}
              </template>
              <template v-else-if="column.key === 'actions'">
                <a-button
                  :id="'workflow-view-' + record.id"
                  size="small"
                  type="link"
                  @click="openDetail(group.module, group.routePath, record)"
                >
                  查看
                </a-button>
              </template>
            </template>
          </a-table>
        </div>
      </a-spin>
    </div>

    <a-drawer v-model:open="detailOpen" :title="detail?.workflow.name || '工作流详情'" width="640">
      <template v-if="detail">
        <div class="detail-head">
          <a-tag color="blue">{{ detail.module }}</a-tag>
          <a-tag :color="crudMeta[detail.workflow.crud]?.color">
            {{ crudMeta[detail.workflow.crud]?.label || detail.workflow.crud }}
          </a-tag>
          <span class="mono muted">{{ detail.workflow.id }}</span>
        </div>
        <p class="detail-desc">{{ detail.workflow.description }}</p>

        <h4 class="drawer-sub">触发关键词</h4>
        <div v-if="detail.workflow.keywords?.length" class="tag-list">
          <a-tag v-for="kw in detail.workflow.keywords" :key="kw">{{ kw }}</a-tag>
        </div>
        <span v-else class="muted">无</span>

        <h4 class="drawer-sub">参数定义（params_schema）</h4>
        <a-table
          v-if="paramRows.length"
          :columns="paramColumns"
          :data-source="paramRows"
          :pagination="false"
          row-key="key"
          size="small"
        />
        <span v-else class="muted">该工作流未声明参数</span>

        <h4 class="drawer-sub">执行步骤（{{ detail.workflow.steps?.length || 0 }}）</h4>
        <div class="steps">
          <div v-for="(step, idx) in detail.workflow.steps || []" :key="idx" class="step-item">
            <div class="step-index">{{ idx + 1 }}</div>
            <div class="step-body">
              <div class="step-head">
                <a-tag :bordered="false" color="geekblue">{{ step.type }}</a-tag>
                <span class="step-desc">{{ step.description }}</span>
              </div>
              <pre v-if="step.params && Object.keys(step.params).length" class="pre-block step-params">{{
                JSON.stringify(step.params, null, 2)
              }}</pre>
            </div>
          </div>
        </div>

        <a-collapse class="raw-collapse" ghost>
          <a-collapse-panel key="raw" header="查看原始 JSON">
            <pre class="pre-block">{{ JSON.stringify(detail.workflow, null, 2) }}</pre>
          </a-collapse-panel>
        </a-collapse>
      </template>
    </a-drawer>
  </div>
</template>

<style scoped>
.header-right {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}

.header-right .ant-tag {
  margin-inline-end: 0;
}

.chart-row {
  margin-bottom: 16px;
}

.chart-box {
  height: 240px;
}

.result-count {
  margin-left: auto;
  font-size: 12px;
}

.group-block {
  margin-bottom: 18px;
  padding: 14px 14px 4px;
  border: 1px solid #e8eef7;
  border-radius: 12px;
  background: #fbfdff;
}

.group-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 10px;
}

.group-title {
  display: flex;
  align-items: center;
  gap: 8px;
  color: #0f172a;
  font-size: 14px;
  font-weight: 600;
}

.group-desc {
  margin-top: 4px;
  color: #64748b;
  font-size: 12px;
  line-height: 1.55;
}

.detail-head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}

.detail-desc {
  margin: 10px 0 0;
  color: #475569;
  font-size: 13px;
  line-height: 1.7;
}

.drawer-sub {
  margin: 18px 0 8px;
  color: #334155;
  font-size: 13px;
  font-weight: 600;
}

.steps {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.step-item {
  display: flex;
  gap: 10px;
}

.step-index {
  display: flex;
  width: 24px;
  height: 24px;
  flex: 0 0 24px;
  align-items: center;
  justify-content: center;
  border-radius: 50%;
  background: #e0e7ff;
  color: #4338ca;
  font-size: 12px;
  font-weight: 600;
}

.step-body {
  min-width: 0;
  flex: 1;
  padding: 9px 11px;
  border: 1px solid #e8eef7;
  border-radius: 9px;
  background: #fbfdff;
}

.step-head {
  display: flex;
  align-items: flex-start;
  gap: 8px;
}

.step-desc {
  color: #334155;
  font-size: 13px;
  line-height: 1.6;
}

.step-params {
  margin-top: 8px;
  max-height: 180px;
}

.raw-collapse {
  margin-top: 14px;
}
</style>
