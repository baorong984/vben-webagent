<script setup lang="ts">
import { DeleteOutlined, EyeOutlined, ReloadOutlined, SearchOutlined } from '@ant-design/icons-vue';
import { Modal } from 'ant-design-vue';
import { computed, onMounted, reactive, ref } from 'vue';

import type { AuditItem, ChatRecordItem, ConversationItem } from '@/api/conversations';
import { conversationApi } from '@/api/conversations';
import conversationRecordsModule from '@/agent/modules/conversation-records.js';
import { selectorSuffix, useAgentRuntime } from '@/agent/runtime.js';
import { registerModule } from '@/agent/toolRegistry.js';
import { useAuthStore } from '@/store/auth';
import { formatLocal } from '@/utils/time';

registerModule(conversationRecordsModule);

const auth = useAuthStore();
const activeTab = ref<'conversations' | 'records' | 'audits'>('conversations');

const sceneLabels: Record<string, string> = {
  chat: '对话',
  workflow: '工作流',
  data_query: '问数',
  chatStream: '流式',
};
const statusMeta: Record<string, { label: string; color: string }> = {
  ok: { label: '成功', color: 'green' },
  error: { label: '异常', color: 'red' },
  interrupted: { label: '中断', color: 'orange' },
};
const guardMeta: Record<string, { label: string; color: string }> = {
  ok: { label: '通过', color: 'green' },
  rejected: { label: '守卫拒绝', color: 'red' },
  error: { label: '执行失败', color: 'orange' },
  skipped: { label: '跳过', color: 'default' },
};

function formatTime(value?: string) {
  return value ? formatLocal(value, 'YYYY-MM-DD HH:mm') : '—';
}

function paginationConfig(current: number, pageSize: number, total: number, onChange: (page: number, size: number) => void) {
  return {
    current,
    pageSize,
    total,
    size: 'small' as const,
    showSizeChanger: true,
    showTotal: (t: number) => `共 ${t} 条`,
    onChange,
  };
}

// ── Conversations ────────────────────────────────────────────────
const convLoading = ref(false);
const convKeyword = ref('');
const convList = ref<ConversationItem[]>([]);
const convPage = ref(1);
const convPageSize = ref(10);
const convTotal = ref(0);
const selectedIds = ref<number[]>([]);

const rowSelection = computed(() => ({
  selectedRowKeys: selectedIds.value,
  onChange: (keys: (number | string)[]) => {
    selectedIds.value = keys.map((k) => Number(k));
  },
}));

const convColumns = [
  { title: 'ID', dataIndex: 'id', key: 'id', width: 70 },
  { title: '标题', dataIndex: 'title', key: 'title', ellipsis: true },
  { title: '场景', dataIndex: 'scene', key: 'scene', width: 90 },
  { title: '消息数', dataIndex: 'recordCount', key: 'recordCount', width: 88 },
  { title: '最近活跃', dataIndex: 'updatedAt', key: 'updatedAt', width: 150 },
  { title: '操作', key: 'actions', width: 150 },
];

async function loadConversations(page = convPage.value) {
  convLoading.value = true;
  try {
    const res = await conversationApi.list({
      page,
      pageSize: convPageSize.value,
      keyword: convKeyword.value.trim() || undefined,
    });
    convList.value = res.items || [];
    convTotal.value = res.total || 0;
    convPage.value = res.page || page;
  } finally {
    convLoading.value = false;
  }
}

function onConvPage(page: number, size: number) {
  convPageSize.value = size;
  void loadConversations(page);
}

async function searchConversations() {
  convPage.value = 1;
  selectedIds.value = [];
  await loadConversations(1);
}

const msgDrawerOpen = ref(false);
const msgLoading = ref(false);
const msgItems = ref<ChatRecordItem[]>([]);
const msgConv = ref<ConversationItem | null>(null);

async function openMessages(conv: ConversationItem) {
  msgConv.value = conv;
  msgDrawerOpen.value = true;
  msgLoading.value = true;
  msgItems.value = [];
  try {
    const res = await conversationApi.messages(conv.id, 100);
    msgItems.value = res.items || [];
  } finally {
    msgLoading.value = false;
  }
}

function removeConversation(conv: ConversationItem) {
  Modal.confirm({
    title: '删除会话',
    content: `确认删除会话「${conv.title}」？会话内消息将一并隐藏。`,
    okText: '删除',
    okType: 'danger',
    cancelText: '取消',
    onOk: async () => {
      await conversationApi.remove(conv.id);
      await loadConversations();
      void loadRecords();
      void loadAudits();
    },
  });
}

function batchRemove() {
  if (!selectedIds.value.length) {
    return;
  }
  Modal.confirm({
    title: '批量删除会话',
    content: `确认删除选中的 ${selectedIds.value.length} 个会话？`,
    okText: '删除',
    okType: 'danger',
    cancelText: '取消',
    onOk: async () => {
      await conversationApi.batchRemove(selectedIds.value);
      selectedIds.value = [];
      await loadConversations();
    },
  });
}

// ── Chat records ─────────────────────────────────────────────────
const recLoading = ref(false);
const recList = ref<ChatRecordItem[]>([]);
const recPage = ref(1);
const recPageSize = ref(10);
const recTotal = ref(0);
const recFilter = reactive<{ keyword: string; status?: string; scene?: string }>({ keyword: '' });
const recDrawerOpen = ref(false);
const recCurrent = ref<ChatRecordItem | null>(null);

const recColumns = [
  { title: '时间', dataIndex: 'createdAt', key: 'createdAt', width: 140 },
  { title: '问题', dataIndex: 'question', key: 'question', ellipsis: true },
  { title: '场景', dataIndex: 'scene', key: 'scene', width: 86 },
  { title: '状态', dataIndex: 'status', key: 'status', width: 84 },
  { title: '耗时', dataIndex: 'durationMs', key: 'durationMs', width: 90 },
  { title: '模型', dataIndex: 'model', key: 'model', width: 110, ellipsis: true },
  { title: '操作', key: 'actions', width: 80 },
];

async function loadRecords(page = recPage.value) {
  recLoading.value = true;
  try {
    const res = await conversationApi.records({
      page,
      pageSize: recPageSize.value,
      keyword: recFilter.keyword.trim() || undefined,
      status: recFilter.status || undefined,
      scene: recFilter.scene || undefined,
    });
    recList.value = res.items || [];
    recTotal.value = res.total || 0;
    recPage.value = res.page || page;
  } finally {
    recLoading.value = false;
  }
}

async function searchRecords() {
  recPage.value = 1;
  await loadRecords(1);
}

function applyRecordFilterParams(params: Record<string, any>) {
  if ('keyword' in params) {
    recFilter.keyword = String(params.keyword ?? '');
  }
  if ('scene' in params) {
    recFilter.scene = params.scene ? String(params.scene) : undefined;
  }
  if ('status' in params) {
    recFilter.status = params.status ? String(params.status) : undefined;
  }
}

async function findConversationByTitle(title: string) {
  await loadConversations(1);
  const exact = convList.value.find((item) => item.title === title);
  if (exact) {
    return exact;
  }
  let matches = convList.value.filter((item) => item.title.includes(title) || title.includes(item.title));
  if (!matches.length) {
    convKeyword.value = title;
    await loadConversations(1);
    matches = convList.value.filter((item) => item.title.includes(title) || title.includes(item.title));
  }
  if (matches.length === 1) {
    return matches[0];
  }
  if (matches.length > 1) {
    const names = matches.slice(0, 5).map((item) => `「${item.title}」`).join('、');
    throw new Error(`匹配到多个会话：${names}，请提供更完整的标题`);
  }
  throw new Error(`未找到标题包含「${title}」的会话`);
}

function resetRecords() {
  recFilter.keyword = '';
  recFilter.status = undefined;
  recFilter.scene = undefined;
  recPage.value = 1;
  void loadRecords(1);
}

function onAuditStatusChange() {
  auditPage.value = 1;
  void loadAudits(1);
}

function onRecPage(page: number, size: number) {
  recPageSize.value = size;
  void loadRecords(page);
}

// ── Audits ───────────────────────────────────────────────────────
const auditLoading = ref(false);
const auditList = ref<AuditItem[]>([]);
const auditPage = ref(1);
const auditPageSize = ref(10);
const auditTotal = ref(0);
const auditStatus = ref<string | undefined>(undefined);
const auditDrawerOpen = ref(false);
const auditCurrent = ref<AuditItem | null>(null);

const auditColumns = [
  { title: '时间', dataIndex: 'createdAt', key: 'createdAt', width: 140 },
  { title: '问题', dataIndex: 'question', key: 'question', ellipsis: true },
  { title: '守卫结果', dataIndex: 'guardStatus', key: 'guardStatus', width: 100 },
  { title: '返回行数', dataIndex: 'rowCount', key: 'rowCount', width: 90 },
  { title: '截断', dataIndex: 'truncated', key: 'truncated', width: 72 },
  { title: '耗时', dataIndex: 'durationMs', key: 'durationMs', width: 90 },
  { title: '操作', key: 'actions', width: 80 },
];

async function loadAudits(page = auditPage.value) {
  auditLoading.value = true;
  try {
    const res = await conversationApi.audits({
      page,
      pageSize: auditPageSize.value,
      guardStatus: auditStatus.value || undefined,
    });
    auditList.value = res.items || [];
    auditTotal.value = res.total || 0;
    auditPage.value = res.page || page;
  } finally {
    auditLoading.value = false;
  }
}

function onAuditPage(page: number, size: number) {
  auditPageSize.value = size;
  void loadAudits(page);
}

function openAudit(audit: AuditItem) {
  auditCurrent.value = audit;
  auditDrawerOpen.value = true;
}

function reloadAll() {
  void loadConversations();
  void loadRecords();
  void loadAudits();
}

useAgentRuntime('conversation-records', {
  getContext: () => ({
    activeTab: activeTab.value,
    conversationKeyword: convKeyword.value || '',
    conversationTotal: convTotal.value,
    recordTotal: recTotal.value,
    recordFilter: {
      keyword: recFilter.keyword || '',
      scene: recFilter.scene || '',
      status: recFilter.status || '',
    },
    visibleConversations: convList.value.slice(0, 5).map((item) => ({
      title: item.title,
      scene: item.scene,
      recordCount: item.recordCount,
    })),
  }),
  runStep: async (step: any, ctx: any) => {
    const params = step.params || {};
    const workflowParams = ctx?.params || {};
    if (step.type === 'form_fill') {
      if (params.form === 'record-filter') {
        const value = String(params.value ?? '');
        if (params.field === 'keyword') {
          recFilter.keyword = value;
        } else if (params.field === 'scene') {
          recFilter.scene = value || undefined;
        } else if (params.field === 'status') {
          recFilter.status = value || undefined;
        } else {
          return false;
        }
        return { handled: true };
      }
      if (params.form === 'conversation-filter') {
        if (params.field === 'keyword') {
          convKeyword.value = String(params.value ?? '');
          return { handled: true };
        }
        return false;
      }
      return false;
    }
    if (step.type === 'click') {
      if (params.text) {
        const text = String(params.text);
        if (text.includes('问答记录')) {
          activeTab.value = 'records';
          return { handled: true };
        }
        if (text.includes('问数审计')) {
          activeTab.value = 'audits';
          return { handled: true };
        }
        if (text.includes('会话')) {
          activeTab.value = 'conversations';
          return { handled: true };
        }
        return false;
      }
      if (params.selector === 'record-search') {
        applyRecordFilterParams(workflowParams);
        activeTab.value = 'records';
        await searchRecords();
        return { handled: true, message: `已筛选问答记录，共 ${recTotal.value} 条` };
      }
      if (params.selector === 'conversation-search') {
        if ('conversation_title' in workflowParams) {
          convKeyword.value = String(workflowParams.conversation_title ?? '');
        }
        activeTab.value = 'conversations';
        await searchConversations();
        return { handled: true, message: `已筛选会话，共 ${convTotal.value} 个` };
      }
      return false;
    }
    if (step.type === 'confirm') {
      const titleKeyword = selectorSuffix(params.selector, 'conversation-delete-');
      if (titleKeyword !== null) {
        activeTab.value = 'conversations';
        const record = await findConversationByTitle(titleKeyword);
        await conversationApi.remove(record.id);
        await Promise.all([loadConversations(1), loadRecords(), loadAudits()]);
        return { handled: true, message: `已删除会话「${record.title}」` };
      }
      return false;
    }
    return false;
  },
});

onMounted(() => {
  reloadAll();
});
</script>

<template>
  <div class="page">
    <div class="page-header">
      <div>
        <h2 class="page-title">会话与记录</h2>
        <div class="page-subtitle">会话历史、问答留痕与问数审计（仅展示当前登录账号的数据）</div>
      </div>
      <a-button @click="reloadAll">
        <template #icon><ReloadOutlined /></template>
        刷新
      </a-button>
    </div>

    <div class="card card-pad">
      <a-tabs v-model:activeKey="activeTab">
        <a-tab-pane key="conversations" tab="会话">
          <div id="conversation-filter" class="toolbar">
            <a-input
              id="conversation-filter-keyword"
              v-model:value="convKeyword"
              allow-clear
              placeholder="按会话标题搜索"
              style="width: 260px"
              @press-enter="searchConversations"
            >
              <template #prefix><SearchOutlined style="color: #94a3b8" /></template>
            </a-input>
            <a-button id="conversation-search" type="primary" @click="searchConversations">查询</a-button>
            <a-button
              v-if="auth.can('conversations:delete')"
              :disabled="!selectedIds.length"
              danger
              @click="batchRemove"
            >
              <template #icon><DeleteOutlined /></template>
              批量删除{{ selectedIds.length ? `（${selectedIds.length}）` : '' }}
            </a-button>
          </div>
          <a-table
            :columns="convColumns"
            :data-source="convList"
            :loading="convLoading"
            :pagination="paginationConfig(convPage, convPageSize, convTotal, onConvPage)"
            :row-selection="auth.can('conversations:delete') ? rowSelection : undefined"
            row-key="id"
            size="middle"
          >
            <template #bodyCell="{ column, record }">
              <template v-if="column.key === 'scene'">
                <a-tag :bordered="false">{{ sceneLabels[record.scene] || record.scene }}</a-tag>
              </template>
              <template v-else-if="column.key === 'updatedAt'">
                <span class="muted">{{ formatTime(record.updatedAt) }}</span>
              </template>
              <template v-else-if="column.key === 'actions'">
                <a-space>
                  <a-button size="small" type="link" @click="openMessages(record)">
                    <EyeOutlined /> 消息
                  </a-button>
                  <a-button
                    v-if="auth.can('conversations:delete')"
                    :id="'conversation-delete-' + record.id"
                    danger
                    size="small"
                    type="link"
                    @click="removeConversation(record)"
                  >
                    删除
                  </a-button>
                </a-space>
              </template>
            </template>
          </a-table>
        </a-tab-pane>

        <a-tab-pane key="records" tab="问答记录">
          <div id="record-filter" class="toolbar">
            <a-input
              id="record-filter-keyword"
              v-model:value="recFilter.keyword"
              allow-clear
              placeholder="按问题关键字搜索"
              style="width: 240px"
              @press-enter="searchRecords"
            />
            <a-select
              v-model:value="recFilter.scene"
              allow-clear
              placeholder="场景"
              style="width: 130px"
            >
              <a-select-option value="chat">对话</a-select-option>
              <a-select-option value="workflow">工作流</a-select-option>
              <a-select-option value="data_query">问数</a-select-option>
              <a-select-option value="chatStream">流式</a-select-option>
            </a-select>
            <a-select
              v-model:value="recFilter.status"
              allow-clear
              placeholder="状态"
              style="width: 130px"
            >
              <a-select-option value="ok">成功</a-select-option>
              <a-select-option value="error">异常</a-select-option>
              <a-select-option value="interrupted">中断</a-select-option>
            </a-select>
            <a-button id="record-search" type="primary" @click="searchRecords">查询</a-button>
            <a-button @click="resetRecords">重置</a-button>
          </div>
          <a-table
            :columns="recColumns"
            :data-source="recList"
            :loading="recLoading"
            :pagination="paginationConfig(recPage, recPageSize, recTotal, onRecPage)"
            row-key="id"
            size="middle"
          >
            <template #bodyCell="{ column, record }">
              <template v-if="column.key === 'createdAt'">
                <span class="muted">{{ formatTime(record.createdAt) }}</span>
              </template>
              <template v-else-if="column.key === 'scene'">
                <a-tag :bordered="false">{{ sceneLabels[record.scene] || record.scene }}</a-tag>
              </template>
              <template v-else-if="column.key === 'status'">
                <a-tag :color="statusMeta[record.status]?.color">
                  {{ statusMeta[record.status]?.label || record.status }}
                </a-tag>
              </template>
              <template v-else-if="column.key === 'durationMs'">
                <span class="muted">{{ record.durationMs }} ms</span>
              </template>
              <template v-else-if="column.key === 'actions'">
                <a-button size="small" type="link" @click="recCurrent = record; recDrawerOpen = true">
                  查看
                </a-button>
              </template>
            </template>
          </a-table>
        </a-tab-pane>

        <a-tab-pane key="audits" tab="问数审计">
          <div class="toolbar">
            <a-select
              v-model:value="auditStatus"
              allow-clear
              placeholder="守卫结果"
              style="width: 150px"
              @change="onAuditStatusChange"
            >
              <a-select-option value="ok">通过</a-select-option>
              <a-select-option value="rejected">守卫拒绝</a-select-option>
              <a-select-option value="error">执行失败</a-select-option>
            </a-select>
            <a-button :loading="auditLoading" @click="loadAudits()">查询</a-button>
            <span class="muted audit-tip">
              问数轮次由网关就地执行通用只读守卫并落审计，SQL 结果行不落库
            </span>
          </div>
          <a-table
            :columns="auditColumns"
            :data-source="auditList"
            :loading="auditLoading"
            :pagination="paginationConfig(auditPage, auditPageSize, auditTotal, onAuditPage)"
            row-key="id"
            size="middle"
          >
            <template #bodyCell="{ column, record }">
              <template v-if="column.key === 'createdAt'">
                <span class="muted">{{ formatTime(record.createdAt) }}</span>
              </template>
              <template v-else-if="column.key === 'guardStatus'">
                <a-tag :color="guardMeta[record.guardStatus]?.color">
                  {{ guardMeta[record.guardStatus]?.label || record.guardStatus }}
                </a-tag>
              </template>
              <template v-else-if="column.key === 'truncated'">
                <a-tag v-if="record.truncated" color="orange">是</a-tag>
                <span v-else class="muted">否</span>
              </template>
              <template v-else-if="column.key === 'durationMs'">
                <span class="muted">{{ record.durationMs }} ms</span>
              </template>
              <template v-else-if="column.key === 'actions'">
                <a-button size="small" type="link" @click="openAudit(record)">查看</a-button>
              </template>
            </template>
          </a-table>
        </a-tab-pane>
      </a-tabs>
    </div>

    <a-drawer
      v-model:open="msgDrawerOpen"
      :title="`会话消息 · ${msgConv?.title || ''}`"
      width="620"
    >
      <a-spin :spinning="msgLoading">
        <a-empty v-if="!msgItems.length && !msgLoading" description="该会话没有消息" />
        <div v-for="item in msgItems" :key="item.id" class="msg-block">
          <div class="msg-q">
            <span class="msg-tag">问</span>
            <div>{{ item.question }}</div>
          </div>
          <div class="msg-a">
            <span class="msg-tag a">答</span>
            <div>
              <div class="msg-a-meta">
                <a-tag :color="statusMeta[item.status]?.color" :bordered="false">
                  {{ statusMeta[item.status]?.label || item.status }}
                </a-tag>
                <a-tag :bordered="false">{{ sceneLabels[item.scene] || item.scene }}</a-tag>
                <span class="muted">{{ item.durationMs }} ms · {{ formatTime(item.createdAt) }}</span>
              </div>
              <div v-if="item.errorMsg" class="msg-error">{{ item.errorMsg }}</div>
              <div class="msg-answer-text">{{ item.answer || '（无回答文本）' }}</div>
            </div>
          </div>
        </div>
      </a-spin>
    </a-drawer>

    <a-drawer v-model:open="recDrawerOpen" title="问答记录详情" width="620">
      <template v-if="recCurrent">
        <a-descriptions :column="2" bordered size="small">
          <a-descriptions-item label="时间">{{ formatTime(recCurrent.createdAt) }}</a-descriptions-item>
          <a-descriptions-item label="场景">
            {{ sceneLabels[recCurrent.scene] || recCurrent.scene }}
          </a-descriptions-item>
          <a-descriptions-item label="状态">
            <a-tag :color="statusMeta[recCurrent.status]?.color">
              {{ statusMeta[recCurrent.status]?.label || recCurrent.status }}
            </a-tag>
          </a-descriptions-item>
          <a-descriptions-item label="耗时">{{ recCurrent.durationMs }} ms</a-descriptions-item>
          <a-descriptions-item label="模型">{{ recCurrent.model || '—' }}</a-descriptions-item>
          <a-descriptions-item label="会话 ID">{{ recCurrent.conversationId }}</a-descriptions-item>
        </a-descriptions>
        <h4 class="drawer-sub">问题</h4>
        <div class="detail-box">{{ recCurrent.question }}</div>
        <h4 class="drawer-sub">回答 / 留痕（含 history_text）</h4>
        <div v-if="recCurrent.errorMsg" class="msg-error">{{ recCurrent.errorMsg }}</div>
        <pre class="pre-block detail-pre">{{ recCurrent.answer || '（无回答文本）' }}</pre>
      </template>
    </a-drawer>

    <a-drawer v-model:open="auditDrawerOpen" title="问数审计详情" width="620">
      <template v-if="auditCurrent">
        <a-descriptions :column="2" bordered size="small">
          <a-descriptions-item label="时间">{{ formatTime(auditCurrent.createdAt) }}</a-descriptions-item>
          <a-descriptions-item label="守卫结果">
            <a-tag :color="guardMeta[auditCurrent.guardStatus]?.color">
              {{ guardMeta[auditCurrent.guardStatus]?.label || auditCurrent.guardStatus }}
            </a-tag>
          </a-descriptions-item>
          <a-descriptions-item label="返回行数">{{ auditCurrent.rowCount }}</a-descriptions-item>
          <a-descriptions-item label="截断">{{ auditCurrent.truncated ? '是' : '否' }}</a-descriptions-item>
          <a-descriptions-item label="耗时">{{ auditCurrent.durationMs }} ms</a-descriptions-item>
          <a-descriptions-item label="会话 ID">{{ auditCurrent.conversationId }}</a-descriptions-item>
        </a-descriptions>
        <h4 class="drawer-sub">问题</h4>
        <div class="detail-box">{{ auditCurrent.question }}</div>
        <h4 class="drawer-sub">SQL 草案（lab 产出，不信任）</h4>
        <pre class="pre-block detail-pre">{{ auditCurrent.sqlDraft || '—' }}</pre>
        <h4 class="drawer-sub">实际执行 SQL（守卫放行后）</h4>
        <pre class="pre-block detail-pre">{{ auditCurrent.executedSql || '—' }}</pre>
        <template v-if="auditCurrent.errorText">
          <h4 class="drawer-sub">错误信息</h4>
          <div class="msg-error">{{ auditCurrent.errorText }}</div>
        </template>
      </template>
    </a-drawer>
  </div>
</template>

<style scoped>
.audit-tip {
  font-size: 12px;
}

.msg-block {
  margin-bottom: 16px;
  padding-bottom: 14px;
  border-bottom: 1px dashed #e2e8f0;
}

.msg-q {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  margin-bottom: 8px;
  color: #0f172a;
  font-size: 13px;
  font-weight: 550;
  line-height: 1.6;
  white-space: pre-wrap;
}

.msg-a {
  display: flex;
  align-items: flex-start;
  gap: 8px;
}

.msg-tag {
  display: inline-flex;
  width: 22px;
  height: 22px;
  flex: 0 0 22px;
  align-items: center;
  justify-content: center;
  margin-top: 1px;
  border-radius: 6px;
  background: #dbeafe;
  color: #1d4ed8;
  font-size: 11px;
  font-weight: 600;
}

.msg-tag.a {
  background: #dcfce7;
  color: #15803d;
}

.msg-a > div {
  min-width: 0;
  flex: 1;
}

.msg-a-meta {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
  margin-bottom: 6px;
  font-size: 12px;
}

.msg-error {
  margin-bottom: 6px;
  padding: 7px 10px;
  border-radius: 7px;
  background: #fef2f2;
  color: #b91c1c;
  font-size: 12px;
  line-height: 1.55;
  word-break: break-word;
}

.msg-answer-text {
  color: #334155;
  font-size: 13px;
  line-height: 1.75;
  white-space: pre-wrap;
  word-break: break-word;
}

.drawer-sub {
  margin: 18px 0 8px;
  color: #334155;
  font-size: 13px;
  font-weight: 600;
}

.detail-box {
  padding: 10px 12px;
  border-radius: 8px;
  background: #f8fafc;
  color: #0f172a;
  font-size: 13px;
  line-height: 1.65;
  white-space: pre-wrap;
  word-break: break-word;
}

.detail-pre {
  max-height: 260px;
}
</style>
