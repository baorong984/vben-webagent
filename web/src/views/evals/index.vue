<script setup lang="ts">
import { ReloadOutlined } from '@ant-design/icons-vue';
import { computed, onMounted, ref } from 'vue';

import type { EvalResultItem, EvalsOverview, TraceDetail, TraceItem } from '@/api/control';
import { controlApi } from '@/api/control';
import evaluationsTracesModule from '@/agent/modules/evaluations-traces.js';
import { selectorSuffix, useAgentRuntime } from '@/agent/runtime.js';
import { registerModule } from '@/agent/toolRegistry.js';
import { formatLocal } from '@/utils/time';

registerModule(evaluationsTracesModule);

const loading = ref(false);
const overview = ref<EvalsOverview | null>(null);
const activeTab = ref<'results' | 'traces' | 'tests'>('results');

const resultDrawerOpen = ref(false);
const resultLoading = ref(false);
const resultFile = ref('');
const resultDetail = ref<any>(null);

const traceDrawerOpen = ref(false);
const traceLoading = ref(false);
const traceDetail = ref<TraceDetail | null>(null);
const expandedTraces = ref<Set<number>>(new Set());

const resultColumns = [
  { title: '结果文件', dataIndex: 'file', key: 'file', width: 200 },
  { title: '任务', dataIndex: 'task', key: 'task', ellipsis: true },
  { title: '状态', dataIndex: 'status', key: 'status', width: 90 },
  { title: '完成时间', dataIndex: 'finished_at', key: 'finished_at', width: 170 },
  { title: '指标摘要', key: 'metrics', ellipsis: true },
  { title: '操作', key: 'actions', width: 80 },
];

const traceColumns = [
  { title: 'Trace 文件', dataIndex: 'file', key: 'file', ellipsis: true },
  { title: '大小', dataIndex: 'size', key: 'size', width: 100 },
  { title: '修改时间', dataIndex: 'modified_at', key: 'modified_at', width: 190 },
  { title: '操作', key: 'actions', width: 80 },
];

const metricsSummary = computed<Record<string, string>>(() => {
  const map: Record<string, string> = {};
  for (const item of overview.value?.results || []) {
    if (item.metrics && typeof item.metrics === 'object') {
      map[item.file] = Object.entries(item.metrics)
        .slice(0, 4)
        .map(([k, v]) => `${k}=${typeof v === 'object' ? JSON.stringify(v) : v}`)
        .join(' · ');
    }
  }
  return map;
});

function formatSize(bytes: number) {
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${(bytes / 1024 / 1024).toFixed(2)} MB`;
}

function formatTime(value?: string) {
  return formatLocal(value, 'YYYY-MM-DD HH:mm:ss');
}

function statusColor(status?: string) {
  if (!status) return 'default';
  const upper = status.toUpperCase();
  if (upper === 'PASS' || upper === 'OK' || upper === 'SUCCESS') return 'green';
  if (upper === 'FAIL' || upper === 'ERROR') return 'red';
  return 'blue';
}

async function load() {
  loading.value = true;
  try {
    overview.value = await controlApi.evalsOverview();
  } finally {
    loading.value = false;
  }
}

async function openResult(item: EvalResultItem) {
  resultFile.value = item.file;
  resultDetail.value = null;
  resultDrawerOpen.value = true;
  resultLoading.value = true;
  try {
    resultDetail.value = await controlApi.evalResult(item.file);
  } finally {
    resultLoading.value = false;
  }
}

async function openTrace(item: TraceItem) {
  traceDrawerOpen.value = true;
  traceLoading.value = true;
  traceDetail.value = null;
  expandedTraces.value = new Set();
  try {
    traceDetail.value = await controlApi.trace(item.file);
  } finally {
    traceLoading.value = false;
  }
}

function toggleTraceEntry(index: number) {
  const next = new Set(expandedTraces.value);
  if (next.has(index)) {
    next.delete(index);
  } else {
    next.add(index);
  }
  expandedTraces.value = next;
}

useAgentRuntime('evaluations-traces', {
  getContext: () => ({
    configured: overview.value?.configured,
    activeTab: activeTab.value,
    resultCount: overview.value?.results?.length || 0,
    traceCount: overview.value?.traces?.length || 0,
    testCount: overview.value?.tests?.length || 0,
    openedResult: resultDrawerOpen.value ? resultFile.value : '',
    openedTrace: traceDrawerOpen.value ? traceDetail.value?.file || '' : '',
  }),
  runStep: async (step: any) => {
    const params = step.params || {};
    if (step.type !== 'click') {
      return false;
    }
    if (params.text) {
      const text = String(params.text);
      if (text.toLowerCase().includes('trace')) {
        activeTab.value = 'traces';
        return { handled: true };
      }
      if (text.includes('测试')) {
        activeTab.value = 'tests';
        return { handled: true };
      }
      if (text.includes('结果')) {
        activeTab.value = 'results';
        return { handled: true };
      }
      return false;
    }
    const resultFile = selectorSuffix(params.selector, 'eval-result-view-');
    if (resultFile !== null) {
      if (!overview.value) {
        await load();
      }
      if (!overview.value?.configured) {
        throw new Error('未接入 lab，无法查看评测结果');
      }
      const file = overview.value.results.find(
        (item) => item.file === resultFile || item.file.includes(resultFile),
      );
      if (!file) {
        throw new Error(`未找到评测结果「${resultFile}」`);
      }
      activeTab.value = 'results';
      await openResult(file);
      return { handled: true, message: `已打开评测结果「${file.file}」` };
    }
    const traceFile = selectorSuffix(params.selector, 'trace-view-');
    if (traceFile !== null) {
      if (!overview.value) {
        await load();
      }
      if (!overview.value?.configured) {
        throw new Error('未接入 lab，无法查看 Trace');
      }
      const file = overview.value.traces.find(
        (item) => item.file === traceFile || item.file.includes(traceFile),
      );
      if (!file) {
        throw new Error(`未找到 Trace 文件「${traceFile}」`);
      }
      activeTab.value = 'traces';
      await openTrace(file);
      return { handled: true, message: `已打开 Trace「${file.file}」` };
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
        <h2 class="page-title">评测与追踪</h2>
        <div class="page-subtitle">
          接入 webagent-lab 的离线评测结果（evals/results）、测试文件与运行 Trace（logs/runs/*.jsonl）
        </div>
      </div>
      <a-button :loading="loading" @click="load">
        <template #icon><ReloadOutlined /></template>
        刷新
      </a-button>
    </div>

    <a-alert
      v-if="overview && !overview.configured"
      class="config-alert"
      message="未接入 lab：LAB_ROOT 尚未配置"
      show-icon
      type="warning"
    >
      <template #description>
        <div>
          在仓库根目录 <span class="code-inline">.env</span> 中设置
          <span class="code-inline">LAB_ROOT=/path/to/webagent-lab</span>
          并重启控制面，即可浏览评测结果与 Trace 文件。当前目录结构：
          <span class="code-inline">evals/results/*.json</span>、
          <span class="code-inline">logs/runs/*.jsonl</span>。
        </div>
      </template>
    </a-alert>

    <template v-if="overview?.configured">
      <div class="stat-grid">
        <div class="stat-card">
          <div class="stat-label">测试文件</div>
          <div class="stat-value">{{ overview.tests.length }}</div>
          <div class="stat-hint">evals/test_*.py</div>
        </div>
        <div class="stat-card">
          <div class="stat-label">评测结果</div>
          <div class="stat-value">{{ overview.results.length }}</div>
          <div class="stat-hint">evals/results/*.json（最多展示 50 份）</div>
        </div>
        <div class="stat-card">
          <div class="stat-label">Trace 记录</div>
          <div class="stat-value">{{ overview.traces.length }}</div>
          <div class="stat-hint">logs/runs/*.jsonl（最多展示 50 份）</div>
        </div>
      </div>

      <div class="card card-pad">
        <a-tabs v-model:activeKey="activeTab">
          <a-tab-pane key="results" tab="评测结果">
            <a-table
              :columns="resultColumns"
              :data-source="overview.results"
              :loading="loading"
              :pagination="false"
              :scroll="{ x: 980 }"
              row-key="file"
              size="middle"
            >
              <template #bodyCell="{ column, record }">
                <template v-if="column.key === 'status'">
                  <a-tag :color="statusColor(record.status)">{{ record.status || '未知' }}</a-tag>
                </template>
                <template v-else-if="column.key === 'finished_at'">
                  <span class="muted">{{ formatTime(record.finished_at) }}</span>
                </template>
                <template v-else-if="column.key === 'metrics'">
                  <span v-if="record.error" class="trace-err">{{ record.error }}</span>
                  <span v-else class="muted mono">{{ metricsSummary[record.file] || '—' }}</span>
                </template>
                <template v-else-if="column.key === 'actions'">
                  <a-button :id="'eval-result-view-' + record.file" size="small" type="link" @click="openResult(record)">查看</a-button>
                </template>
              </template>
            </a-table>
          </a-tab-pane>

          <a-tab-pane key="traces" tab="Trace 运行记录">
            <a-table
              :columns="traceColumns"
              :data-source="overview.traces"
              :loading="loading"
              :pagination="false"
              row-key="file"
              size="middle"
            >
              <template #bodyCell="{ column, record }">
                <template v-if="column.key === 'size'">
                  <span class="muted">{{ formatSize(record.size) }}</span>
                </template>
                <template v-else-if="column.key === 'modified_at'">
                  <span class="muted">{{ formatTime(record.modified_at) }}</span>
                </template>
                <template v-else-if="column.key === 'actions'">
                  <a-button :id="'trace-view-' + record.file" size="small" type="link" @click="openTrace(record)">查看</a-button>
                </template>
              </template>
            </a-table>
          </a-tab-pane>

          <a-tab-pane key="tests" tab="测试文件">
            <a-empty v-if="!overview.tests.length" description="未发现 evals/test_*.py" />
            <div v-else class="tag-list">
              <span v-for="name in overview.tests" :key="name" class="test-chip mono">{{ name }}</span>
            </div>
          </a-tab-pane>
        </a-tabs>
      </div>
    </template>

    <a-drawer v-model:open="resultDrawerOpen" :title="`评测结果 · ${resultFile}`" width="700">
      <a-spin :spinning="resultLoading">
        <pre v-if="resultDetail" class="pre-block result-json">{{ JSON.stringify(resultDetail, null, 2) }}</pre>
      </a-spin>
    </a-drawer>

    <a-drawer
      v-model:open="traceDrawerOpen"
      :title="`Trace · ${traceDetail?.file || ''}`"
      width="760"
    >
      <a-spin :spinning="traceLoading">
        <template v-if="traceDetail">
          <a-alert
            v-if="traceDetail.truncated"
            :message="`共 ${traceDetail.total_lines} 行，仅展示前 ${traceDetail.entries.length} 条；完整内容请查看 lab 日志`"
            class="trace-alert"
            show-icon
            type="info"
          />
          <a-empty v-if="!traceDetail.entries.length" description="Trace 为空" />
          <div v-for="(entry, idx) in traceDetail.entries" :key="idx" class="trace-entry">
            <button class="trace-line" type="button" @click="toggleTraceEntry(idx)">
              <span class="trace-idx">#{{ idx + 1 }}</span>
              <a-tag v-if="entry?.event" :bordered="false">{{ entry.event }}</a-tag>
              <span v-if="entry?.tool_name" class="mono">{{ entry.tool_name }}</span>
              <span v-if="entry?.model" class="muted">{{ entry.model }}</span>
              <span v-if="entry?.duration_ms !== null && entry?.duration_ms !== undefined" class="muted">
                {{ entry.duration_ms }} ms
              </span>
              <span v-if="entry?.error" class="trace-err">{{ entry.error }}</span>
              <span class="trace-expand">{{ expandedTraces.has(idx) ? '收起' : '展开' }}</span>
            </button>
            <pre v-if="expandedTraces.has(idx)" class="pre-block trace-json">{{ JSON.stringify(entry, null, 2) }}</pre>
          </div>
        </template>
      </a-spin>
    </a-drawer>
  </div>
</template>

<style scoped>
.config-alert {
  margin-bottom: 14px;
}

.trace-alert {
  margin-bottom: 12px;
}

.test-chip {
  padding: 5px 10px;
  border-radius: 8px;
  background: #f1f5f9;
  color: #334155;
}

.trace-entry {
  margin-bottom: 6px;
  border: 1px solid #e8eef7;
  border-radius: 8px;
  background: #fbfdff;
  overflow: hidden;
}

.trace-line {
  display: flex;
  width: 100%;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  padding: 8px 10px;
  border: none;
  background: transparent;
  color: #334155;
  font-size: 12px;
  text-align: left;
  cursor: pointer;
}

.trace-line:hover {
  background: #f1f5f9;
}

.trace-idx {
  color: #94a3b8;
  font-family: monospace;
}

.trace-err {
  color: #dc2626;
}

.trace-expand {
  margin-left: auto;
  color: #2563eb;
}

.trace-json {
  margin: 0 10px 10px;
  max-height: 260px;
}

.result-json {
  max-height: 74vh;
}
</style>
