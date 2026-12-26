<script setup lang="ts">
import { KeyOutlined, PlayCircleOutlined, ReloadOutlined } from '@ant-design/icons-vue';
import { Modal, message } from 'ant-design-vue';
import { computed, onMounted, reactive, ref } from 'vue';

import type { MCPCallLogItem, MCPOverview, MCPTokenItem, MCPToolDef } from '@/api/governance';
import { governanceApi } from '@/api/governance';
import mcpModule from '@/agent/modules/mcp.js';
import { useAgentRuntime } from '@/agent/runtime.js';
import { registerModule } from '@/agent/toolRegistry.js';
import { useAuthStore } from '@/store/auth';

registerModule(mcpModule);

const auth = useAuthStore();
const activeTab = ref<'tools' | 'resources' | 'tokens' | 'playground' | 'logs'>('tools');
const loading = ref(false);
const overview = ref<MCPOverview | null>(null);
const tokens = ref<MCPTokenItem[]>([]);
const logs = ref<MCPCallLogItem[]>([]);
const logsTotal = ref(0);
const categoryFilter = ref<string>('all');

const tokenModalOpen = ref(false);
const createdPlainToken = ref('');
const tokenForm = reactive({ name: '', expiresInDays: 90 });

const rpcPreset = ref('tools/list');
const rpcBody = ref(JSON.stringify({ jsonrpc: '2.0', id: 1, method: 'tools/list', params: {} }, null, 2));
const rpcRunning = ref(false);
const rpcResponse = ref('');

const selectedTool = ref<MCPToolDef | null>(null);
const toolDrawerOpen = ref(false);

const filteredTools = computed(() => {
  const list = overview.value?.tools || [];
  if (categoryFilter.value === 'all') return list;
  return list.filter((t) => t.category === categoryFilter.value);
});

const toolColumns = [
  { title: 'MCP 工具名', dataIndex: 'name', key: 'name', width: 250 },
  { title: '类别', dataIndex: 'category', key: 'category', width: 96 },
  { title: '只读/破坏', key: 'hints', width: 120 },
  { title: '描述', dataIndex: 'description', key: 'description', ellipsis: true },
  { title: '操作', key: 'actions', width: 80 },
];

const tokenColumns = [
  { title: '名称', dataIndex: 'name', key: 'name', width: 160 },
  { title: '令牌前缀', dataIndex: 'tokenPrefix', key: 'tokenPrefix', width: 150 },
  { title: '绑定账号', dataIndex: 'username', key: 'username', width: 110 },
  { title: '角色', dataIndex: 'roleName', key: 'roleName', width: 110 },
  { title: '调用次数', dataIndex: 'callCount', key: 'callCount', width: 90 },
  { title: '过期时间', dataIndex: 'expiresAt', key: 'expiresAt', width: 158 },
  { title: '操作', key: 'actions', width: 80 },
];

const logColumns = [
  { title: '时间', dataIndex: 'createdAt', key: 'createdAt', width: 158 },
  { title: '调用方', dataIndex: 'username', key: 'username', width: 100 },
  { title: '鉴权', dataIndex: 'authMode', key: 'authMode', width: 90 },
  { title: '方法', dataIndex: 'method', key: 'method', width: 118 },
  { title: '目标工具/资源', dataIndex: 'toolName', key: 'toolName', width: 210, ellipsis: true },
  { title: '状态', dataIndex: 'status', key: 'status', width: 108 },
  { title: '耗时(ms)', dataIndex: 'durationMs', key: 'durationMs', width: 84 },
  { title: '摘要', dataIndex: 'summary', key: 'summary', ellipsis: true },
];

async function loadOverview() {
  loading.value = true;
  try {
    overview.value = await governanceApi.mcpOverview();
  } finally {
    loading.value = false;
  }
}

async function loadTokens() {
  const res = await governanceApi.mcpTokens();
  tokens.value = res.items || [];
}

async function loadLogs(page = 1) {
  const res = await governanceApi.mcpLogs({ page, pageSize: 15 });
  logs.value = res.items || [];
  logsTotal.value = res.total || 0;
}

function onTabChange(key: string | number) {
  if (key === 'tokens') void loadTokens();
  if (key === 'logs') void loadLogs(1);
}

function openCreateToken() {
  tokenForm.name = '';
  tokenForm.expiresInDays = 90;
  createdPlainToken.value = '';
  tokenModalOpen.value = true;
}

async function submitToken() {
  if (!tokenForm.name.trim()) {
    message.warning('请填写令牌名称');
    return;
  }
  const res = await governanceApi.createMCPToken({
    name: tokenForm.name.trim(),
    expiresInDays: Number(tokenForm.expiresInDays) || 0,
  });
  createdPlainToken.value = res.token;
  message.success('MCP 令牌已签发，请立即复制保存');
  await Promise.all([loadTokens(), loadOverview()]);
}

function revokeToken(item: MCPTokenItem) {
  Modal.confirm({
    title: '吊销 MCP 令牌',
    content: `确认吊销令牌「${item.name}」（${item.tokenPrefix}）？使用该令牌的外部客户端将立即失去访问权限。`,
    okText: '吊销',
    okType: 'danger',
    cancelText: '取消',
    onOk: async () => {
      await governanceApi.deleteMCPToken(item.id);
      message.success('令牌已吊销');
      await Promise.all([loadTokens(), loadOverview()]);
    },
  });
}

function applyPreset(preset: string) {
  rpcPreset.value = preset;
  const presets: Record<string, any> = {
    initialize: { jsonrpc: '2.0', id: 1, method: 'initialize', params: { protocolVersion: '2025-03-26' } },
    'tools/list': { jsonrpc: '2.0', id: 1, method: 'tools/list', params: {} },
    'datatool__demo_order_summary': {
      jsonrpc: '2.0',
      id: 2,
      method: 'tools/call',
      params: { name: 'datatool__demo_order_summary', arguments: {} },
    },
    'datatool__demo_customer_region_stats': {
      jsonrpc: '2.0',
      id: 3,
      method: 'tools/call',
      params: { name: 'datatool__demo_customer_region_stats', arguments: {} },
    },
    'resources/read': {
      jsonrpc: '2.0',
      id: 4,
      method: 'resources/read',
      params: { uri: 'webagent://kb/backend/schema' },
    },
    'kb__search_workflows': {
      jsonrpc: '2.0',
      id: 5,
      method: 'tools/call',
      params: { name: 'kb__search_workflows', arguments: { query: '订单' } },
    },
  };
  rpcBody.value = JSON.stringify(presets[preset] || presets['tools/list'], null, 2);
}

async function runRpc() {
  let payload: any;
  try {
    payload = JSON.parse(rpcBody.value);
  } catch {
    message.warning('JSON-RPC 请求体不是合法 JSON');
    return;
  }
  rpcRunning.value = true;
  try {
    const resp = await fetch('/api/mcp', {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        Authorization: `Bearer ${auth.token}`,
      },
      body: JSON.stringify(payload),
    });
    const text = await resp.text();
    try {
      rpcResponse.value = JSON.stringify(JSON.parse(text), null, 2);
    } catch {
      rpcResponse.value = text;
    }
    void loadOverview();
  } finally {
    rpcRunning.value = false;
  }
}

const configSnippet = computed(() =>
  JSON.stringify(
    {
      mcpServers: {
        'webagent-console': {
          command: 'python3',
          args: ['scripts/mcp_stdio_bridge.py'],
          env: {
            WEBAGENT_MCP_URL: `${window.location.origin}/api/mcp`,
            WEBAGENT_MCP_TOKEN: '<在此填入签发的 wamcp_ 令牌>',
          },
        },
      },
    },
    null,
    2,
  ),
);

useAgentRuntime('mcp', {
  getContext: () => ({
    activeTab: activeTab.value,
    totalTools: overview.value?.counts.totalTools || 0,
    enabled: overview.value?.enabled ?? true,
  }),
  runStep: async (step: any) => {
    if (step.type === 'click' && step.params?.text) {
      const text = String(step.params.text);
      if (text.includes('令牌')) {
        activeTab.value = 'tokens';
        await loadTokens();
        return { handled: true };
      }
      if (text.includes('调试')) {
        activeTab.value = 'playground';
        return { handled: true };
      }
    }
    return false;
  },
});

onMounted(() => {
  void loadOverview();
});
</script>

<template>
  <div class="page">
    <div class="page-header">
      <div>
        <h2 class="page-title">MCP 服务</h2>
        <div class="page-subtitle">
          基于双知识库与 P1 只读数据工具自动生成的 Streamable HTTP MCP Server（<span class="mono">POST /api/mcp</span>），所有调用受 RBAC、SQL 守卫与审批策略约束
        </div>
      </div>
      <a-space>
        <a-tag :color="overview?.enabled ? 'green' : 'red'">
          {{ overview?.enabled ? '运行中' : '已停用' }}
        </a-tag>
        <a-button @click="() => { loadOverview(); if (activeTab === 'tokens') loadTokens(); if (activeTab === 'logs') loadLogs(1); }">
          <template #icon><ReloadOutlined /></template>
          刷新
        </a-button>
      </a-space>
    </div>

    <div v-if="overview" class="kpi-row">
      <div class="card kpi-card">
        <div class="kpi-label">已授权 MCP 工具</div>
        <div class="kpi-value">{{ overview.counts.totalTools }}</div>
        <div class="kpi-sub">内置 {{ overview.counts.builtinTools }} · 数据工具 {{ overview.counts.dataTools }} · 工作流 {{ overview.counts.workflowTools }}</div>
      </div>
      <div class="card kpi-card">
        <div class="kpi-label">Resources / Prompts</div>
        <div class="kpi-value">{{ overview.counts.resources }} / {{ overview.counts.prompts }}</div>
        <div class="kpi-sub">协议版本 {{ overview.protocolVersion }}</div>
      </div>
      <div class="card kpi-card">
        <div class="kpi-label">有效访问令牌</div>
        <div class="kpi-value">{{ overview.counts.activeTokens }}</div>
        <div class="kpi-sub">写策略：{{ overview.writeMode }}</div>
      </div>
      <div class="card kpi-card">
        <div class="kpi-label">累计调用审计</div>
        <div class="kpi-value">{{ overview.counts.totalCalls }}</div>
        <div class="kpi-sub">支持 JWT 与 wamcp_ 令牌</div>
      </div>
    </div>

    <div class="card card-pad">
      <a-tabs v-model:activeKey="activeTab" @change="onTabChange">
        <a-tab-pane key="tools" tab="暴露工具">
          <div class="toolbar">
            <a-radio-group v-model:value="categoryFilter" button-style="solid" size="small">
              <a-radio-button value="all">全部 ({{ overview?.counts.totalTools || 0 }})</a-radio-button>
              <a-radio-button value="builtin">内置 ({{ overview?.counts.builtinTools || 0 }})</a-radio-button>
              <a-radio-button value="data_tool">P1 数据工具 ({{ overview?.counts.dataTools || 0 }})</a-radio-button>
              <a-radio-button value="workflow">工作流 ({{ overview?.counts.workflowTools || 0 }})</a-radio-button>
            </a-radio-group>
          </div>
          <a-table :columns="toolColumns" :data-source="filteredTools" :loading="loading" :pagination="{ pageSize: 12, size: 'small' }" row-key="name" size="middle">
            <template #bodyCell="{ column, record }">
              <template v-if="column.key === 'name'"><span class="mono">{{ record.name }}</span></template>
              <template v-else-if="column.key === 'category'">
                <a-tag :color="record.category === 'data_tool' ? 'green' : record.category === 'builtin' ? 'purple' : 'blue'" :bordered="false">
                  {{ record.category === 'data_tool' ? '数据工具' : record.category === 'builtin' ? '内置' : '工作流' }}
                </a-tag>
              </template>
              <template v-else-if="column.key === 'hints'">
                <a-tag v-if="record.annotations?.readOnlyHint" color="green" :bordered="false">只读</a-tag>
                <a-tag v-else-if="record.annotations?.destructiveHint" color="red" :bordered="false">高危删除</a-tag>
                <a-tag v-else color="orange" :bordered="false">写操作</a-tag>
              </template>
              <template v-else-if="column.key === 'actions'">
                <a-button size="small" type="link" @click="selectedTool = record; toolDrawerOpen = true">Schema</a-button>
              </template>
            </template>
          </a-table>
        </a-tab-pane>

        <a-tab-pane key="resources" tab="资源与提示词">
          <h4 class="sec-title">MCP Resources</h4>
          <a-list :data-source="overview?.resources || []" bordered size="small" style="margin-bottom: 16px">
            <template #renderItem="{ item }">
              <a-list-item>
                <a-list-item-meta :description="item.description">
                  <template #title>
                    <span class="mono">{{ item.uri }}</span>
                    <span style="margin-left: 8px; font-weight: 500">{{ item.name }}</span>
                  </template>
                </a-list-item-meta>
              </a-list-item>
            </template>
          </a-list>
          <h4 class="sec-title">MCP Prompts</h4>
          <a-list :data-source="overview?.prompts || []" bordered size="small">
            <template #renderItem="{ item }">
              <a-list-item>
                <a-list-item-meta :description="item.description">
                  <template #title><span class="mono">{{ item.name }}</span></template>
                </a-list-item-meta>
              </a-list-item>
            </template>
          </a-list>
          <h4 class="sec-title">外部宿主客户端配置（Claude Desktop / Cursor / Antigravity）</h4>
          <pre class="pre-block">{{ configSnippet }}</pre>
        </a-tab-pane>

        <a-tab-pane key="tokens" tab="访问令牌">
          <div class="toolbar">
            <a-button v-if="auth.can('mcp:manage')" type="primary" @click="openCreateToken">
              <template #icon><KeyOutlined /></template>
              签发个人令牌
            </a-button>
            <span class="muted" style="font-size: 12px">令牌仅存 SHA-256 哈希，明文只在签发瞬间展示一次；外部调用自动继承绑定账号的 RBAC 权限。</span>
          </div>
          <a-table :columns="tokenColumns" :data-source="tokens" :pagination="false" row-key="id" size="middle">
            <template #bodyCell="{ column, record }">
              <template v-if="column.key === 'tokenPrefix'"><span class="mono">{{ record.tokenPrefix }}</span></template>
              <template v-else-if="column.key === 'expiresAt'">{{ record.expiresAt || '永久有效' }}</template>
              <template v-else-if="column.key === 'actions'">
                <a-button v-if="auth.can('mcp:manage')" danger size="small" type="link" @click="revokeToken(record)">吊销</a-button>
              </template>
            </template>
          </a-table>
        </a-tab-pane>

        <a-tab-pane key="playground" tab="在线调试">
          <div class="toolbar">
            <a-select :value="rpcPreset" style="width: 260px" @change="applyPreset">
              <a-select-option value="initialize">initialize（协议握手）</a-select-option>
              <a-select-option value="tools/list">tools/list（列出授权工具）</a-select-option>
              <a-select-option value="datatool__demo_order_summary">调用 P1 工具：合同订单汇总</a-select-option>
              <a-select-option value="datatool__demo_customer_region_stats">调用 P1 工具：区域签约分布</a-select-option>
              <a-select-option value="kb__search_workflows">调用内置工具：检索工作流</a-select-option>
              <a-select-option value="resources/read">resources/read：后端 Schema</a-select-option>
            </a-select>
            <a-button :loading="rpcRunning" type="primary" @click="runRpc">
              <template #icon><PlayCircleOutlined /></template>
              发送 JSON-RPC 请求
            </a-button>
          </div>
          <div class="rpc-grid">
            <div>
              <div class="rpc-label">请求体（POST /api/mcp）</div>
              <a-textarea v-model:value="rpcBody" :rows="14" class="mono-area" />
            </div>
            <div>
              <div class="rpc-label">响应结果</div>
              <pre class="pre-block rpc-resp">{{ rpcResponse || '点击「发送 JSON-RPC 请求」查看实时响应…' }}</pre>
            </div>
          </div>
        </a-tab-pane>

        <a-tab-pane key="logs" tab="调用日志">
          <a-table :columns="logColumns" :data-source="logs" :pagination="{ total: logsTotal, pageSize: 15, size: 'small' }" row-key="id" size="middle" @change="(p: any) => loadLogs(p.current)">
            <template #bodyCell="{ column, record }">
              <template v-if="column.key === 'status'">
                <a-tag :color="record.status === 'ok' ? 'green' : record.status === 'approval_queued' ? 'gold' : 'red'" :bordered="false">
                  {{ record.status }}
                </a-tag>
              </template>
            </template>
          </a-table>
        </a-tab-pane>
      </a-tabs>
    </div>

    <a-drawer v-model:open="toolDrawerOpen" :title="`工具 Schema · ${selectedTool?.name || ''}`" width="560">
      <template v-if="selectedTool">
        <p style="color: #475569">{{ selectedTool.description }}</p>
        <pre class="pre-block">{{ JSON.stringify(selectedTool.inputSchema, null, 2) }}</pre>
      </template>
    </a-drawer>

    <a-modal v-model:open="tokenModalOpen" :footer="createdPlainToken ? null : undefined" ok-text="签发" cancel-text="取消" title="签发 MCP 访问令牌" @ok="submitToken">
      <template v-if="!createdPlainToken">
        <div class="token-form">
          <label>
            <span>令牌名称</span>
            <a-input v-model:value="tokenForm.name" placeholder="例如 Claude Desktop 本地调试" />
          </label>
          <label>
            <span>有效期（天，0 表示永久）</span>
            <a-input-number v-model:value="tokenForm.expiresInDays" :min="0" :max="3650" style="width: 100%" />
          </label>
        </div>
      </template>
      <template v-else>
        <a-alert type="warning" show-icon message="明文令牌仅显示这一次，请立即复制保存到客户端配置中" style="margin-bottom: 12px" />
        <pre class="pre-block" style="user-select: all">{{ createdPlainToken }}</pre>
        <a-button block type="primary" style="margin-top: 12px" @click="tokenModalOpen = false">我已保存</a-button>
      </template>
    </a-modal>
  </div>
</template>

<style scoped>
.kpi-row {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 14px;
  margin-bottom: 14px;
}

.kpi-card {
  padding: 14px 18px;
}

.kpi-label {
  color: #64748b;
  font-size: 12px;
}

.kpi-value {
  margin-top: 4px;
  color: #0f172a;
  font-size: 24px;
  font-weight: 700;
}

.kpi-sub {
  margin-top: 4px;
  color: #94a3b8;
  font-size: 11px;
}

.sec-title {
  margin: 14px 0 8px;
  color: #334155;
  font-size: 13px;
  font-weight: 600;
}

.rpc-grid {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 14px;
}

.rpc-label {
  margin-bottom: 6px;
  color: #475569;
  font-size: 12px;
  font-weight: 600;
}

.mono-area {
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
  font-size: 12px;
}

.rpc-resp {
  min-height: 294px;
  max-height: 460px;
  margin: 0;
  overflow: auto;
}

.token-form {
  display: flex;
  flex-direction: column;
  gap: 12px;
  padding-top: 6px;
}

.token-form label {
  display: flex;
  flex-direction: column;
  gap: 5px;
  color: #475569;
  font-size: 12px;
  font-weight: 500;
}
</style>
