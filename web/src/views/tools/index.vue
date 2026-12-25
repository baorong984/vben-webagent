<script setup lang="ts">
import { ReloadOutlined } from '@ant-design/icons-vue';
import { onMounted, ref } from 'vue';

import type { ContractItem, ToolCatalog, ToolDef } from '@/api/control';
import { controlApi } from '@/api/control';
import toolsContractsModule from '@/agent/modules/tools-contracts.js';
import { selectorSuffix, useAgentRuntime } from '@/agent/runtime.js';
import { registerModule } from '@/agent/toolRegistry.js';

registerModule(toolsContractsModule);

const activeTab = ref<'tools' | 'contracts'>('tools');
const toolsLoading = ref(false);
const contractsLoading = ref(false);
const catalog = ref<ToolCatalog | null>(null);
const contracts = ref<ContractItem[]>([]);
const contractSource = ref('');

const toolDetailOpen = ref(false);
const toolDetail = ref<ToolDef | null>(null);

const contractDetailOpen = ref(false);
const contractDetail = ref<any>(null);
const contractMeta = ref<ContractItem | null>(null);
const contractDetailLoading = ref(false);

const toolColumns = [
  { title: '名称', dataIndex: 'name', key: 'name', width: 200 },
  { title: '标题', dataIndex: 'title', key: 'title', width: 170 },
  { title: '阶段', dataIndex: 'stage', key: 'stage', width: 80 },
  { title: '访问', dataIndex: 'access', key: 'access', width: 84 },
  { title: '需确认', dataIndex: 'requires_confirm', key: 'requires_confirm', width: 84 },
  { title: '结果帧', dataIndex: 'result_frame', key: 'result_frame', width: 110 },
  { title: '说明', dataIndex: 'description', key: 'description', ellipsis: true },
  { title: '操作', key: 'actions', width: 80 },
];

const outputColumns = [
  { title: '指标名', dataIndex: 'name', key: 'name', width: 160 },
  { title: '类型', dataIndex: 'type', key: 'type', width: 110 },
  { title: '单位', dataIndex: 'unit', key: 'unit', width: 80 },
  { title: '暴露级别', dataIndex: 'exposure', key: 'exposure', width: 110 },
  { title: '说明', dataIndex: 'description', key: 'description' },
];

const errorCodeColumns = [
  { title: '错误码', dataIndex: 'code', key: 'code', width: 190 },
  { title: '可重试', dataIndex: 'retryable', key: 'retryable', width: 80 },
  { title: '说明', dataIndex: 'description', key: 'description' },
];

const contractColumns = [
  { title: '契约', dataIndex: 'name', key: 'name', width: 180 },
  { title: '标题', dataIndex: 'title', key: 'title', ellipsis: true },
  { title: '版本', dataIndex: 'version', key: 'version', width: 84 },
  { title: '帧定义', dataIndex: 'frame_count', key: 'frame_count', width: 84 },
  { title: '来源', dataIndex: 'source', key: 'source', width: 150 },
  { title: '操作', key: 'actions', width: 80 },
];

async function loadTools() {
  toolsLoading.value = true;
  try {
    catalog.value = await controlApi.tools();
  } finally {
    toolsLoading.value = false;
  }
}

async function loadContracts() {
  contractsLoading.value = true;
  try {
    const res = await controlApi.contracts();
    contracts.value = res.items || [];
    contractSource.value = res.source;
  } finally {
    contractsLoading.value = false;
  }
}

function openTool(tool: ToolDef) {
  toolDetail.value = tool;
  toolDetailOpen.value = true;
}

async function openContract(item: ContractItem) {
  contractMeta.value = item;
  contractDetail.value = null;
  contractDetailOpen.value = true;
  contractDetailLoading.value = true;
  try {
    contractDetail.value = await controlApi.contract(item.name);
  } finally {
    contractDetailLoading.value = false;
  }
}

function onTabChange(key: string | number) {
  if (key === 'contracts' && !contracts.value.length) {
    void loadContracts();
  }
  if (key === 'tools' && !catalog.value) {
    void loadTools();
  }
}

useAgentRuntime('tools-contracts', {
  getContext: () => ({
    activeTab: activeTab.value,
    toolCount: catalog.value?.tools?.length || 0,
    contractCount: contracts.value.length,
    openedTool: toolDetailOpen.value ? toolDetail.value?.name || '' : '',
    openedContract: contractDetailOpen.value ? contractMeta.value?.name || '' : '',
  }),
  runStep: async (step: any) => {
    const params = step.params || {};
    if (step.type !== 'click') {
      return false;
    }
    if (params.text) {
      if (String(params.text).includes('契约')) {
        activeTab.value = 'contracts';
        if (!contracts.value.length) {
          await loadContracts();
        }
        return { handled: true };
      }
      if (String(params.text).includes('工具')) {
        activeTab.value = 'tools';
        if (!catalog.value) {
          await loadTools();
        }
        return { handled: true };
      }
      return false;
    }
    const toolName = selectorSuffix(params.selector, 'tool-view-');
    if (toolName !== null) {
      if (!catalog.value) {
        await loadTools();
      }
      const tools = catalog.value?.tools || [];
      const tool =
        tools.find((item) => item.name === toolName) ||
        tools.find((item) => item.name.startsWith(toolName) || toolName.startsWith(item.name));
      if (!tool) {
        throw new Error(`未找到工具「${toolName}」`);
      }
      activeTab.value = 'tools';
      openTool(tool);
      return { handled: true, message: `已打开工具「${tool.name}」详情` };
    }
    const contractName = selectorSuffix(params.selector, 'contract-view-');
    if (contractName !== null) {
      if (!contracts.value.length) {
        await loadContracts();
      }
      const item =
        contracts.value.find((entry) => entry.name === contractName) ||
        contracts.value.find((entry) => entry.name.startsWith(contractName));
      if (!item) {
        throw new Error(`未找到契约文档「${contractName}」`);
      }
      activeTab.value = 'contracts';
      await openContract(item);
      return { handled: true, message: `已打开契约「${item.name}」文档` };
    }
    return false;
  },
});

onMounted(() => {
  void loadTools();
  void loadContracts();
});
</script>

<template>
  <div class="page">
    <div class="page-header">
      <div>
        <h2 class="page-title">工具与契约</h2>
        <div class="page-subtitle">
          data_tool_catalog 工具目录与 webagent-lab 统一流契约文档（契约只增不改，作为前后端与运行时之间的单一事实源）
        </div>
      </div>
      <a-button
        :loading="toolsLoading || contractsLoading"
        @click="() => { loadTools(); loadContracts(); }"
      >
        <template #icon><ReloadOutlined /></template>
        刷新
      </a-button>
    </div>

    <div class="card card-pad">
      <a-tabs v-model:activeKey="activeTab" @change="onTabChange">
        <a-tab-pane key="tools" tab="工具目录">
          <template v-if="catalog">
            <a-descriptions :column="4" bordered class="meta-row" size="small">
              <a-descriptions-item label="目录版本">{{ catalog.catalog_version || '—' }}</a-descriptions-item>
              <a-descriptions-item label="句柄策略">{{ catalog.handle_policy || '—' }}</a-descriptions-item>
              <a-descriptions-item label="阶段">
                {{ (catalog.stages || []).join(' / ') || '—' }}
              </a-descriptions-item>
              <a-descriptions-item label="暴露级别">
                {{ (catalog.exposure_classes || []).join(' / ') || '—' }}
              </a-descriptions-item>
            </a-descriptions>
            <p v-if="catalog.description" class="muted catalog-desc">{{ catalog.description }}</p>
            <a-table
              :columns="toolColumns"
              :data-source="catalog.tools || []"
              :loading="toolsLoading"
              :pagination="false"
              row-key="name"
              size="middle"
            >
              <template #bodyCell="{ column, record }">
                <template v-if="column.key === 'stage'">
                  <a-tag :color="record.stage === 'P1' ? 'green' : 'orange'" :bordered="false">
                    {{ record.stage || '—' }}
                  </a-tag>
                </template>
                <template v-else-if="column.key === 'requires_confirm'">
                  <a-tag v-if="record.requires_confirm" color="red">需确认</a-tag>
                  <span v-else class="muted">否</span>
                </template>
                <template v-else-if="column.key === 'actions'">
                  <a-button :id="'tool-view-' + record.name" size="small" type="link" @click="openTool(record)">查看</a-button>
                </template>
              </template>
            </a-table>
          </template>
          <a-empty v-else-if="!toolsLoading" description="未找到 data_tool_catalog.json" />
        </a-tab-pane>

        <a-tab-pane key="contracts" tab="契约文档">
          <div class="toolbar">
            <a-tag :color="contractSource === 'lab' ? 'green' : 'default'" :bordered="false">
              来源：{{ contractSource === 'lab' ? 'LAB_ROOT 实时契约' : '仓库内置快照（assets/contracts）' }}
            </a-tag>
            <span class="muted contract-tip">
              配置 LAB_ROOT 后自动切换为 lab 实时契约文件
            </span>
          </div>
          <a-table
            :columns="contractColumns"
            :data-source="contracts"
            :loading="contractsLoading"
            :pagination="false"
            row-key="name"
            size="middle"
          >
            <template #bodyCell="{ column, record }">
              <template v-if="column.key === 'version'">
                <span class="code-inline">{{ record.version || '—' }}</span>
              </template>
              <template v-else-if="column.key === 'frame_count'">
                {{ record.frame_count ?? '—' }}
              </template>
              <template v-else-if="column.key === 'source'">
                <a-tag :bordered="false">{{ record.source === 'lab' ? 'live (lab)' : 'bundled' }}</a-tag>
              </template>
              <template v-else-if="column.key === 'actions'">
                <a-button :id="'contract-view-' + record.name" size="small" type="link" @click="openContract(record)">查看</a-button>
              </template>
            </template>
          </a-table>
        </a-tab-pane>
      </a-tabs>
    </div>

    <a-drawer v-model:open="toolDetailOpen" :title="`工具 · ${toolDetail?.name || ''}`" width="640">
      <template v-if="toolDetail">
        <a-descriptions :column="2" bordered size="small">
          <a-descriptions-item label="标题">{{ toolDetail.title || '—' }}</a-descriptions-item>
          <a-descriptions-item label="阶段 / 访问">
            {{ toolDetail.stage || '—' }} / {{ toolDetail.access || '—' }}
          </a-descriptions-item>
          <a-descriptions-item label="需人工确认">
            {{ toolDetail.requires_confirm ? '是' : '否' }}
          </a-descriptions-item>
          <a-descriptions-item label="结果帧">{{ toolDetail.result_frame || '—' }}</a-descriptions-item>
        </a-descriptions>
        <p class="detail-desc">{{ toolDetail.description }}</p>

        <h4 class="drawer-sub">入参 Schema（parameters）</h4>
        <pre class="pre-block">{{ JSON.stringify(toolDetail.parameters || {}, null, 2) }}</pre>

        <h4 class="drawer-sub">输出指标（outputs）</h4>
        <a-table
          :columns="outputColumns"
          :data-source="(toolDetail.outputs || []).map((o, i) => ({ ...o, key: o.name || i }))"
          :pagination="false"
          size="small"
        />

        <h4 class="drawer-sub">错误码（error_codes）</h4>
        <a-table
          v-if="toolDetail.error_codes?.length"
          :columns="errorCodeColumns"
          :data-source="toolDetail.error_codes.map((e, i) => ({ ...e, key: e.code || i }))"
          :pagination="false"
          size="small"
        />
        <span v-else class="muted">未声明</span>

        <template v-if="toolDetail.example_tool_call">
          <h4 class="drawer-sub">示例调用（example_tool_call）</h4>
          <pre class="pre-block">{{ JSON.stringify(toolDetail.example_tool_call, null, 2) }}</pre>
        </template>
      </template>
    </a-drawer>

    <a-drawer
      v-model:open="contractDetailOpen"
      :title="`契约 · ${contractMeta?.name || ''} ${contractMeta?.version ? 'v' + contractMeta.version : ''}`"
      width="700"
    >
      <a-spin :spinning="contractDetailLoading">
        <template v-if="contractMeta">
          <p class="detail-desc">{{ contractMeta.description }}</p>
          <div v-if="contractMeta.frames?.length" class="frames-section">
            <span class="frame-label">帧定义：</span>
            <div class="tag-list">
              <a-tag v-for="frame in contractMeta.frames" :key="frame" color="blue" :bordered="false">
                {{ frame }}
              </a-tag>
            </div>
          </div>
        </template>
        <pre v-if="contractDetail" class="pre-block contract-json">{{ JSON.stringify(contractDetail, null, 2) }}</pre>
      </a-spin>
    </a-drawer>
  </div>
</template>

<style scoped>
.meta-row {
  margin-bottom: 12px;
}

.catalog-desc {
  margin: 0 0 12px;
  font-size: 13px;
}

.contract-tip {
  font-size: 12px;
}

.detail-desc {
  margin: 12px 0;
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

.frames-section {
  margin-bottom: 12px;
}

.frame-label {
  display: block;
  margin-bottom: 6px;
  color: #475569;
  font-size: 12px;
  font-weight: 600;
}

.contract-json {
  max-height: 70vh;
}
</style>
