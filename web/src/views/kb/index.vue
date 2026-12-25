<script setup lang="ts">
import { ReloadOutlined } from '@ant-design/icons-vue';
import { computed, onMounted, ref } from 'vue';

import type { BackendKbOverview, FrontendKbOverview, KbStatus } from '@/api/control';
import { controlApi } from '@/api/control';
import knowledgeBaseModule from '@/agent/modules/knowledge-base.js';
import { selectorSuffix, useAgentRuntime } from '@/agent/runtime.js';
import { registerModule } from '@/agent/toolRegistry.js';

registerModule(knowledgeBaseModule);

const loading = ref(true);
const activeTab = ref<'frontend' | 'backend'>('frontend');
const status = ref<KbStatus | null>(null);
const frontend = ref<FrontendKbOverview | null>(null);
const backend = ref<BackendKbOverview | null>(null);

const frontendDetailOpen = ref(false);
const frontendDetail = ref<any>(null);
const backendDetailOpen = ref(false);
const backendDetail = ref<any>(null);

const frontendColumns = [
  { title: '模块', dataIndex: 'name', key: 'name', width: 190 },
  { title: '路由', dataIndex: 'routePath', key: 'routePath', width: 130 },
  { title: '说明', dataIndex: 'description', key: 'description', ellipsis: true },
  { title: '工作流', dataIndex: 'workflowCount', key: 'workflowCount', width: 80 },
  { title: '操作数', dataIndex: 'actionCount', key: 'actionCount', width: 80 },
  { title: '操作', key: 'actions', width: 80 },
];

const backendColumns = [
  { title: '模块', dataIndex: 'name', key: 'name', width: 170 },
  { title: '说明', dataIndex: 'description', key: 'description', ellipsis: true },
  { title: '表数', dataIndex: 'tableCount', key: 'tableCount', width: 74 },
  { title: '列数', dataIndex: 'columnCount', key: 'columnCount', width: 74 },
  { title: '接口数', key: 'endpointCount', width: 80 },
  { title: '操作', key: 'actions', width: 80 },
];

const frontendWorkflows = computed<any[]>(() => frontendDetail.value?.workflows || []);
const backendTables = computed<any[]>(() => backendDetail.value?.tables || []);
const backendColumnDefs = [
  { title: '列名', dataIndex: 'name', key: 'name', width: 150 },
  { title: '类型', dataIndex: 'type', key: 'type', width: 130 },
  { title: '可空', key: 'nullable', width: 64 },
  { title: '默认值', dataIndex: 'default', key: 'default', width: 100 },
  { title: '注释', dataIndex: 'comment', key: 'comment' },
];

async function load() {
  loading.value = true;
  try {
    const [statusRes, feRes, beRes] = await Promise.all([
      controlApi.kbStatus().catch(() => null),
      controlApi.frontendKb().catch(() => null),
      controlApi.backendKb().catch(() => null),
    ]);
    status.value = statusRes;
    frontend.value = feRes;
    backend.value = beRes;
  } finally {
    loading.value = false;
  }
}

async function openFrontendModule(name: string) {
  frontendDetail.value = await controlApi.frontendModule(name);
  frontendDetailOpen.value = true;
}

async function openBackendModule(name: string) {
  backendDetail.value = await controlApi.backendModule(name);
  backendDetailOpen.value = true;
}

useAgentRuntime('knowledge-base', {
  getContext: () => ({
    activeTab: activeTab.value,
    ok: status.value?.ok,
    frontendVersion: status.value?.frontend?.version || '',
    backendVersion: status.value?.backend?.version || '',
    moduleCount: frontend.value?.modules?.length || 0,
    backendTableCount: backend.value?.modules?.reduce((sum: number, item: any) => sum + (item.tableCount || 0), 0) || 0,
    openedFrontendModule: frontendDetailOpen.value ? frontendDetail.value?.module || '' : '',
    openedBackendModule: backendDetailOpen.value ? backendDetail.value?.name || '' : '',
  }),
  runStep: async (step: any) => {
    const params = step.params || {};
    if (step.type !== 'click') {
      return false;
    }
    const frontendName = selectorSuffix(params.selector, 'frontend-module-view-');
    if (frontendName !== null) {
      if (!frontend.value) {
        await load();
      }
      const exists = ((frontend.value as any)?.modules || []).some((item: any) => item.name === frontendName);
      if (!exists) {
        throw new Error(`未找到前端知识库模块「${frontendName}」`);
      }
      activeTab.value = 'frontend';
      await openFrontendModule(frontendName);
      return { handled: true, message: `已打开前端模块「${frontendName}」详情` };
    }
    const backendName = selectorSuffix(params.selector, 'backend-module-view-');
    if (backendName !== null) {
      if (!backend.value) {
        await load();
      }
      const exists = ((backend.value as any)?.modules || []).some((item: any) => item.name === backendName);
      if (!exists) {
        throw new Error(`未找到后端知识库模块「${backendName}」`);
      }
      activeTab.value = 'backend';
      await openBackendModule(backendName);
      return { handled: true, message: `已打开后端模块「${backendName}」详情` };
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
        <h2 class="page-title">知识库</h2>
        <div class="page-subtitle">
          双知识库资产总览与校验：前端工作流 KB（能力 / 操作 / 动作 / 工作流）与后端数据库 KB（表 /
          列 / 接口 / 权限码 / 关联边）
        </div>
      </div>
      <a-button :loading="loading" @click="load">
        <template #icon><ReloadOutlined /></template>
        刷新
      </a-button>
    </div>

    <a-alert
      v-if="status"
      :description="status.ok ? undefined : status.issues.slice(0, 6).join('；')"
      :message="
        status.ok
          ? `知识库校验通过 · 前端 v${status.frontend.version || '—'} · 后端 v${status.backend.version || '—'}`
          : `知识库校验发现 ${status.issues.length} 个问题`
      "
      :type="status.ok ? 'success' : 'warning'"
      class="kb-alert"
      show-icon
    />

    <div class="card card-pad">
      <a-tabs v-model:activeKey="activeTab">
        <a-tab-pane key="frontend" tab="前端工作流 KB">
          <template v-if="frontend">
            <a-descriptions :column="4" bordered size="small" class="kb-meta">
              <a-descriptions-item label="项目">{{ frontend.metadata.project || '—' }}</a-descriptions-item>
              <a-descriptions-item label="版本">
                <span class="code-inline">{{ frontend.metadata.version || '—' }}</span>
              </a-descriptions-item>
              <a-descriptions-item label="模块数">
                {{ frontend.metadata.totalModules ?? frontend.modules.length }}
              </a-descriptions-item>
              <a-descriptions-item label="生成时间">
                {{ frontend.metadata.generatedAt || '—' }}
              </a-descriptions-item>
            </a-descriptions>
            <a-table
              :columns="frontendColumns"
              :data-source="frontend.modules"
              :loading="loading"
              :pagination="false"
              row-key="name"
              size="middle"
            >
              <template #bodyCell="{ column, record }">
                <template v-if="column.key === 'routePath'">
                  <span class="code-inline">{{ record.routePath || '—' }}</span>
                </template>
                <template v-else-if="column.key === 'actions'">
                  <a-button :id="'frontend-module-view-' + record.name" size="small" type="link" @click="openFrontendModule(record.name)">
                    查看
                  </a-button>
                </template>
              </template>
            </a-table>
          </template>
          <a-empty v-else-if="!loading" description="未找到前端知识库资产" />
        </a-tab-pane>

        <a-tab-pane key="backend" tab="后端数据库 KB">
          <template v-if="backend">
            <a-descriptions :column="4" bordered size="small" class="kb-meta">
              <a-descriptions-item label="项目">{{ backend.metadata.project || '—' }}</a-descriptions-item>
              <a-descriptions-item label="版本">
                <span class="code-inline">{{ backend.metadata.version || '—' }}</span>
              </a-descriptions-item>
              <a-descriptions-item label="方言 / 基线">
                {{ backend.metadata.dialect || '—' }} / {{ backend.metadata.migrationBaseline || '—' }}
              </a-descriptions-item>
              <a-descriptions-item label="模块 / 表">
                {{ backend.metadata.totalModules ?? backend.modules.length }} / {{ backend.metadata.totalTables ?? '—' }}
              </a-descriptions-item>
            </a-descriptions>

            <div v-if="backend.metadata.forbidden_tables?.length" class="kb-section">
              <span class="kb-label">禁止问数的表（forbidden_tables）</span>
              <div class="tag-list">
                <a-tag v-for="tbl in backend.metadata.forbidden_tables" :key="tbl" color="red" :bordered="false">
                  {{ tbl }}
                </a-tag>
              </div>
            </div>

            <div v-if="backend.metadata.join_edges?.length" class="kb-section">
              <span class="kb-label">合法关联边（join_edges，{{ backend.metadata.join_edges.length }} 条）</span>
              <div class="tag-list">
                <span v-for="(edge, idx) in backend.metadata.join_edges" :key="idx" class="edge-chip">
                  {{ edge.from_table }}.{{ edge.from_column }} → {{ edge.to_table }}.{{ edge.to_column }}
                  <em v-if="edge.cardinality">{{ edge.cardinality }}</em>
                </span>
              </div>
            </div>

            <a-table
              :columns="backendColumns"
              :data-source="backend.modules"
              :loading="loading"
              :pagination="false"
              row-key="name"
              size="middle"
            >
              <template #bodyCell="{ column, record }">
                <template v-if="column.key === 'endpointCount'">
                  {{ record.endpoints?.length || 0 }}
                </template>
                <template v-else-if="column.key === 'actions'">
                  <a-button :id="'backend-module-view-' + record.name" size="small" type="link" @click="openBackendModule(record.name)">
                    查看
                  </a-button>
                </template>
              </template>
            </a-table>
          </template>
          <a-empty v-else-if="!loading" description="未找到后端知识库资产" />
        </a-tab-pane>
      </a-tabs>
    </div>

    <a-drawer
      v-model:open="frontendDetailOpen"
      :title="`前端模块 · ${frontendDetail?.module || ''}`"
      width="660"
    >
      <template v-if="frontendDetail">
        <p class="detail-desc">{{ frontendDetail.description }}</p>
        <div class="tag-list detail-tags">
          <a-tag :bordered="false" color="blue">{{ frontendDetail.routePath || '—' }}</a-tag>
          <a-tag v-for="api in frontendDetail.apis || []" :key="api" :bordered="false">{{ api }}</a-tag>
        </div>

        <h4 class="drawer-sub">能力（capabilities）</h4>
        <ul class="cap-list">
          <li v-for="cap in frontendDetail.capabilities || []" :key="cap">{{ cap }}</li>
        </ul>

        <h4 class="drawer-sub">动作（actions）</h4>
        <div v-if="frontendDetail.actions?.length" class="tag-list">
          <span v-for="action in frontendDetail.actions" :key="action.name" class="edge-chip">
            {{ action.name }}
            <em>{{ (action.params || []).join(', ') }}</em>
          </span>
        </div>
        <span v-else class="muted">无</span>

        <h4 class="drawer-sub">工作流（{{ frontendWorkflows.length }}）</h4>
        <div v-for="wf in frontendWorkflows" :key="wf.id" class="wf-item">
          <div class="wf-head">
            <span class="wf-name">{{ wf.name }}</span>
            <a-tag :bordered="false">{{ wf.crud }}</a-tag>
          </div>
          <div class="mono muted">{{ wf.id }}</div>
          <div class="wf-desc">{{ wf.description }}</div>
          <div class="wf-steps">
            <span v-for="(step, idx) in wf.steps || []" :key="idx" class="step-pill">
              {{ Number(idx) + 1 }}. {{ step.type }}
            </span>
          </div>
        </div>

        <a-collapse class="raw-collapse" ghost>
          <a-collapse-panel key="raw" header="查看模块原始 JSON">
            <pre class="pre-block">{{ JSON.stringify(frontendDetail, null, 2) }}</pre>
          </a-collapse-panel>
        </a-collapse>
      </template>
    </a-drawer>

    <a-drawer
      v-model:open="backendDetailOpen"
      :title="`后端模块 · ${backendDetail?.name || ''}`"
      width="760"
    >
      <template v-if="backendDetail">
        <p class="detail-desc">{{ backendDetail.description }}</p>
        <div class="tag-list detail-tags">
          <a-tag v-for="code in backendDetail.permission_codes || []" :key="code" color="purple" :bordered="false">
            {{ code }}
          </a-tag>
          <a-tag v-for="tbl in backendDetail.fact_tables || []" :key="tbl" color="blue" :bordered="false">
            事实表 {{ tbl }}
          </a-tag>
        </div>

        <h4 class="drawer-sub">接口（endpoints）</h4>
        <div v-if="backendDetail.endpoints?.length" class="tag-list">
          <span v-for="ep in backendDetail.endpoints" :key="ep" class="edge-chip mono">{{ ep }}</span>
        </div>
        <span v-else class="muted">无</span>

        <h4 class="drawer-sub">表结构（{{ backendTables.length }} 张表）</h4>
        <a-collapse :default-active-key="backendTables.map((t: any) => t.name)" class="table-collapse">
          <a-collapse-panel v-for="table in backendTables" :key="table.name" :header="`${table.name} · ${table.comment || ''}`">
            <div class="table-meta">
              <span>主键：<span class="code-inline">{{ (table.primary_key || []).join(', ') || '—' }}</span></span>
              <span v-if="table.indexes?.length">索引：{{ table.indexes.map((i: any) => i.name).join('、') }}</span>
            </div>
            <a-table
              :columns="backendColumnDefs"
              :data-source="(table.columns || []).map((c: any, idx: number) => ({ ...c, key: c.name || idx }))"
              :pagination="false"
              size="small"
            >
              <template #bodyCell="{ column, record }">
                <template v-if="column.key === 'nullable'">
                  {{ record.nullable ? '是' : '否' }}
                </template>
                <template v-else-if="column.key === 'default'">
                  <span class="muted">{{ record.default ?? '—' }}</span>
                </template>
              </template>
            </a-table>
          </a-collapse-panel>
        </a-collapse>

        <a-collapse class="raw-collapse" ghost>
          <a-collapse-panel key="raw" header="查看模块原始 JSON">
            <pre class="pre-block">{{ JSON.stringify(backendDetail, null, 2) }}</pre>
          </a-collapse-panel>
        </a-collapse>
      </template>
    </a-drawer>
  </div>
</template>

<style scoped>
.kb-alert {
  margin-bottom: 14px;
}

.kb-meta {
  margin-bottom: 14px;
}

.kb-section {
  margin-bottom: 14px;
}

.kb-label {
  display: block;
  margin-bottom: 6px;
  color: #475569;
  font-size: 12px;
  font-weight: 600;
}

.edge-chip {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 3px 9px;
  border-radius: 7px;
  background: #f1f5f9;
  color: #334155;
  font-size: 12px;
}

.edge-chip em {
  color: #94a3b8;
  font-style: normal;
  font-size: 11px;
}

.detail-desc {
  margin: 0 0 10px;
  color: #475569;
  font-size: 13px;
  line-height: 1.7;
}

.detail-tags {
  margin-bottom: 6px;
}

.drawer-sub {
  margin: 18px 0 8px;
  color: #334155;
  font-size: 13px;
  font-weight: 600;
}

.cap-list {
  margin: 0;
  padding-left: 18px;
  color: #334155;
  font-size: 13px;
  line-height: 1.85;
}

.wf-item {
  margin-bottom: 10px;
  padding: 10px 12px;
  border: 1px solid #e8eef7;
  border-radius: 9px;
  background: #fbfdff;
}

.wf-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.wf-name {
  color: #0f172a;
  font-size: 13px;
  font-weight: 600;
}

.wf-desc {
  margin-top: 4px;
  color: #64748b;
  font-size: 12px;
  line-height: 1.55;
}

.wf-steps {
  display: flex;
  flex-wrap: wrap;
  gap: 5px;
  margin-top: 7px;
}

.step-pill {
  padding: 2px 8px;
  border-radius: 999px;
  background: #eef2ff;
  color: #4338ca;
  font-size: 11px;
}

.table-meta {
  display: flex;
  flex-wrap: wrap;
  gap: 14px;
  margin-bottom: 8px;
  color: #64748b;
  font-size: 12px;
}

.table-collapse {
  background: transparent;
}

.raw-collapse {
  margin-top: 14px;
}
</style>
