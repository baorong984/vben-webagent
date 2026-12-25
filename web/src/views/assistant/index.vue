<script setup lang="ts">
import {
  ClearOutlined,
  CloseOutlined,
  CodeOutlined,
  DeleteOutlined,
  ExclamationCircleOutlined,
  LoadingOutlined,
  PlusOutlined,
  RobotOutlined,
  SendOutlined,
  SettingOutlined,
  StopOutlined,
} from '@ant-design/icons-vue';
import { Modal, message } from 'ant-design-vue';
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref } from 'vue';
import { useRoute } from 'vue-router';

import type {
  AssistantFrame,
  AssistantStreamPayload,
  RecommendQuestion,
} from '@/api/assistant';
import { fetchRecommendQuestions, streamAssistant } from '@/api/assistant';
import type { ConversationItem } from '@/api/conversations';
import { conversationApi } from '@/api/conversations';
import assistantPlaygroundModule from '@/agent/modules/assistant-playground.js';
import { useAgentRuntime } from '@/agent/runtime.js';
import { registerModule } from '@/agent/toolRegistry.js';
import DataResultCard from '@/components/DataResultCard.vue';
import { useAuthStore } from '@/store/auth';
import { formatLocal } from '@/utils/time';

interface UiTurn {
  key: string;
  question: string;
  answer: string;
  statusText: string;
  status: 'streaming' | 'ok' | 'error' | 'interrupted';
  conversationId?: number;
  scene?: string;
  workflow?: any;
  dataResult?: any;
  uiActions?: Array<Record<string, any>>;
  errors?: Array<{ code: string; message: string }>;
  frames: Array<{ event: string; data: any }>;
  errorMsg?: string;
  durationMs?: number;
  createdAt?: string;
  dataView?: 'chart' | 'table';
  chartTypeOverride?: string;
  showRaw?: boolean;
}

registerModule(assistantPlaygroundModule);

const route = useRoute();
const auth = useAuthStore();

const conversations = ref<ConversationItem[]>([]);
const conversationsLoading = ref(false);
const messagesLoading = ref(false);
const activeConversationId = ref(0);
const turns = ref<UiTurn[]>([]);
const input = ref('');
const streaming = ref(false);
const recommend = ref<RecommendQuestion[]>([]);
const gatewayMode = ref<'demo' | 'lab' | ''>('');
const contextOpen = ref(false);
const chatScrollEl = ref<HTMLDivElement | null>(null);

const contextForm = reactive({
  current_path: route.fullPath || '/assistant',
  current_title: String(route.meta?.title || '助手调试台'),
  page_context: '{\n  "assistant-playground": {\n    "source": "debug-console"\n  }\n}',
});

let controller: AbortController | null = null;
let turnSeq = 0;

const modeMeta = computed(() => {
  if (gatewayMode.value === 'lab') {
    return { color: 'green', text: 'lab 运行时中继模式' };
  }
  if (gatewayMode.value === 'demo') {
    return { color: 'orange', text: '离线演示模式（未配置 lab）' };
  }
  return { color: 'default', text: '模式检测中' };
});

const sceneLabels: Record<string, string> = {
  chat: '对话',
  workflow: '工作流',
  data_query: '问数',
};

function scrollBottom() {
  void nextTick(() => {
    const el = chatScrollEl.value;
    if (el) {
      el.scrollTop = el.scrollHeight;
    }
  });
}

function formatTime(value?: string) {
  return value ? formatLocal(value, 'MM-DD HH:mm') : '';
}

function framesText(turn: UiTurn) {
  return turn.frames
    .map((frame) => `event: ${frame.event}\ndata: ${JSON.stringify(frame.data)}`)
    .join('\n\n');
}

async function loadConversations() {
  conversationsLoading.value = true;
  try {
    const res = await conversationApi.list({ page: 1, pageSize: 50 });
    conversations.value = res.items || [];
  } catch {
    // error message already surfaced by request client
  } finally {
    conversationsLoading.value = false;
  }
}

async function loadRecommend() {
  try {
    const res = await fetchRecommendQuestions();
    recommend.value = res.items || [];
  } catch {
    recommend.value = [];
  }
}

async function loadGatewayMode() {
  try {
    const res = await conversationApi.gatewayHealth();
    gatewayMode.value = res.mode === 'lab' ? 'lab' : 'demo';
  } catch {
    gatewayMode.value = '';
  }
}

function newConversation() {
  if (streaming.value) {
    return;
  }
  activeConversationId.value = 0;
  turns.value = [];
  input.value = '';
}

async function selectConversation(id: number) {
  if (streaming.value || id === activeConversationId.value) {
    return;
  }
  activeConversationId.value = id;
  messagesLoading.value = true;
  try {
    const res = await conversationApi.messages(id, 100);
    turns.value = (res.items || []).map((rec) => ({
      key: `r${rec.id}`,
      question: rec.question,
      answer: rec.answer || '',
      statusText: '',
      status:
        rec.status === 'error' ? 'error' : rec.status === 'interrupted' ? 'interrupted' : 'ok',
      conversationId: rec.conversationId,
      scene: rec.scene,
      frames: [],
      errors: rec.errorMsg ? [{ code: 'history_error', message: rec.errorMsg }] : [],
      errorMsg: rec.errorMsg,
      durationMs: rec.durationMs,
      createdAt: rec.createdAt,
    }));
    scrollBottom();
  } catch {
    // keep current view; request client shows the error
  } finally {
    messagesLoading.value = false;
  }
}

function removeConversation(id: number) {
  Modal.confirm({
    title: '删除会话',
    content: '删除后该会话的消息与问答记录将一起隐藏，确认删除？',
    okText: '删除',
    okType: 'danger',
    cancelText: '取消',
    onOk: async () => {
      await conversationApi.remove(id);
      if (activeConversationId.value === id) {
        activeConversationId.value = 0;
        turns.value = [];
      }
      await loadConversations();
    },
  });
}

function parsePageContext(): Record<string, Record<string, unknown>> | undefined {
  const raw = contextForm.page_context.trim();
  if (!raw) {
    return undefined;
  }
  let parsed: any;
  try {
    parsed = JSON.parse(raw);
  } catch {
    throw new Error('page_context 不是合法 JSON');
  }
  if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
    throw new Error('page_context 必须是对象：{"模块": {"键": "值"}}');
  }
  for (const value of Object.values(parsed)) {
    if (!value || typeof value !== 'object' || Array.isArray(value)) {
      throw new Error('page_context 的值必须是对象：{"模块": {"键": "值"}}');
    }
  }
  return parsed as Record<string, Record<string, unknown>>;
}

function exportCsv(turn: UiTurn, format?: string) {
  const result = turn.dataResult;
  if (!result) {
    message.warning('当前轮次没有可导出的问数结果');
    return;
  }
  if (format && format !== 'csv') {
    message.info(`已收到导出指令（${format}），开源版目前仅支持 CSV 导出`);
    return;
  }
  const cols: Array<{ name: string; label: string }> = result.columns || [];
  const rows: any[][] = result.rows || [];
  const escapeCell = (value: any) => {
    const text = value === null || value === undefined ? '' : String(value);
    return /[",\n]/.test(text) ? `"${text.replace(/"/g, '""')}"` : text;
  };
  const lines = [
    cols.map((col) => escapeCell(col.label || col.name)).join(','),
    ...rows.map((row) => row.map((cell) => escapeCell(cell)).join(',')),
  ];
  const blob = new Blob([`\ufeff${lines.join('\n')}`], { type: 'text/csv;charset=utf-8' });
  const url = URL.createObjectURL(blob);
  const anchor = document.createElement('a');
  anchor.href = url;
  anchor.download = `${result.title || 'result'}.csv`;
  anchor.click();
  URL.revokeObjectURL(url);
  message.success('CSV 已导出');
}

function applyUiAction(turn: UiTurn, action: Record<string, any>) {
  if (action.action === 'switch_view') {
    if (action.chart_type) {
      turn.chartTypeOverride = String(action.chart_type);
    }
    if (action.view === 'table') {
      turn.dataView = 'table';
    } else if (action.view === 'chart') {
      if (turn.dataResult?.chart_spec) {
        turn.dataView = 'chart';
      } else {
        message.info('当前结果没有 chart_spec，保持表格视图');
      }
    }
  } else if (action.action === 'export_card') {
    exportCsv(turn, action.format);
  }
}

function handleFrame(turn: UiTurn, frame: AssistantFrame) {
  turn.frames.push({ event: frame.event, data: frame.data });
  switch (frame.event) {
    case 'meta': {
      const id = Number(frame.data?.conversation_id || 0);
      if (id > 0) {
        activeConversationId.value = id;
        turn.conversationId = id;
      }
      break;
    }
    case 'status': {
      turn.statusText = String(frame.data?.message || '');
      break;
    }
    case 'delta': {
      turn.answer += String(frame.data?.content || '');
      scrollBottom();
      break;
    }
    case 'workflow': {
      turn.workflow = frame.data;
      turn.scene = 'workflow';
      scrollBottom();
      break;
    }
    case 'data_result': {
      turn.dataResult = frame.data;
      turn.scene = 'data_query';
      turn.dataView = frame.data?.chart_spec ? 'chart' : 'table';
      scrollBottom();
      break;
    }
    case 'ui_action': {
      const action = frame.data || {};
      turn.uiActions = turn.uiActions || [];
      turn.uiActions.push(action);
      applyUiAction(turn, action);
      break;
    }
    case 'error': {
      turn.errors = turn.errors || [];
      turn.errors.push({
        code: String(frame.data?.code || 'error'),
        message: String(frame.data?.message || '请求失败'),
      });
      break;
    }
    default:
      break;
  }
}

async function send(questionOverride?: string) {
  if (streaming.value) {
    return;
  }
  const question = (questionOverride ?? input.value).trim();
  if (!question) {
    return;
  }
  let pageContext: Record<string, Record<string, unknown>> | undefined;
  try {
    pageContext = parsePageContext();
  } catch (error: any) {
    message.warning(error?.message || 'page_context 不合法');
    contextOpen.value = true;
    return;
  }

  input.value = '';
  const turn: UiTurn = {
    key: `t${++turnSeq}`,
    question,
    answer: '',
    statusText: '',
    status: 'streaming',
    frames: [],
    errors: [],
    uiActions: [],
    conversationId: activeConversationId.value || undefined,
  };
  turns.value.push(turn);
  scrollBottom();

  streaming.value = true;
  controller = new AbortController();
  const startedAt = Date.now();
  const payload: AssistantStreamPayload = { question };
  if (activeConversationId.value > 0) {
    payload.conversation_id = activeConversationId.value;
  }
  const ctx: NonNullable<AssistantStreamPayload['context']> = {};
  if (contextForm.current_path.trim()) {
    ctx.current_path = contextForm.current_path.trim();
  }
  if (contextForm.current_title.trim()) {
    ctx.current_title = contextForm.current_title.trim();
  }
  if (pageContext) {
    ctx.page_context = pageContext;
  }
  if (Object.keys(ctx).length) {
    payload.context = ctx;
  }

  let sawDone = false;
  const innerOnFrame = (frame: AssistantFrame) => {
    if (frame.event === 'done') {
      sawDone = true;
    }
    handleFrame(turn, frame);
  };

  try {
    await streamAssistant(payload, innerOnFrame, controller.signal);
    if (turn.status === 'streaming') {
      if (turn.errors?.length) {
        turn.status = 'error';
      } else if (sawDone || turn.answer || turn.workflow || turn.dataResult) {
        turn.status = 'ok';
      } else {
        turn.status = 'error';
        turn.errors = [{ code: 'empty_stream', message: '流已结束但没有收到任何响应帧' }];
      }
    }
  } catch (error: any) {
    if (error?.name === 'AbortError') {
      turn.status = 'interrupted';
    } else {
      turn.status = 'error';
      turn.errors = [
        ...(turn.errors || []),
        { code: 'request_failed', message: error?.message || '请求失败' },
      ];
    }
  } finally {
    turn.durationMs = Date.now() - startedAt;
    turn.statusText = '';
    streaming.value = false;
    controller = null;
    scrollBottom();
    void loadConversations();
  }
}

function stopStream() {
  controller?.abort();
}

function onPressEnter(event: KeyboardEvent) {
  if (event.shiftKey) {
    return;
  }
  event.preventDefault();
  void send();
}

function workflowParams(selection: any): Array<{ key: string; value: string }> {
  const params = selection?.params;
  if (!params || typeof params !== 'object') {
    return [];
  }
  return Object.entries(params).map(([key, value]) => ({
    key,
    value: typeof value === 'string' ? value : JSON.stringify(value),
  }));
}

function uiActionText(action: Record<string, any>): string {
  if (action.action === 'switch_view') {
    const parts = [`已切换视图：${action.view || 'table'}`];
    if (action.chart_type) {
      parts.push(`图型 ${action.chart_type}`);
    }
    return action.message ? `${action.message}（${parts.join('，')}）` : parts.join('，');
  }
  if (action.action === 'export_card') {
    return action.message || `已收到导出指令（${action.format || '未指定格式'}）`;
  }
  return action.message || `动作：${action.action}`;
}

function setDataView(turn: UiTurn, view: 'chart' | 'table') {
  turn.dataView = view;
}

useAgentRuntime('assistant-playground', {
  getContext: () => ({
    gatewayMode: gatewayMode.value || '',
    conversationCount: conversations.value.length,
    activeConversation: activeConversationId.value > 0,
    turnCount: turns.value.length,
    streaming: streaming.value,
    lastScene: turns.value.length ? turns.value[turns.value.length - 1]?.scene || '' : '',
  }),
  runStep: async (step: any) => {
    const params = step.params || {};
    if (step.type === 'form_fill') {
      if (params.form === 'assistant-input' && params.field === 'question') {
        input.value = String(params.value ?? '');
        return { handled: true };
      }
      return false;
    }
    if (step.type === 'click') {
      if (params.selector === 'assistant-send') {
        await send();
        return { handled: true };
      }
      if (params.selector === 'assistant-new-conversation') {
        newConversation();
        return { handled: true };
      }
      if (params.selector === 'assistant-raw-frames') {
        const latest = [...turns.value].reverse().find((item) => item.frames?.length);
        if (!latest) {
          throw new Error('当前没有可展开原始帧的轮次');
        }
        latest.showRaw = !latest.showRaw;
        return { handled: true, message: latest.showRaw ? '已展开原始 SSE 帧' : '已收起原始 SSE 帧' };
      }
      return false;
    }
    return false;
  },
});

onMounted(() => {
  void loadConversations();
  void loadRecommend();
  void loadGatewayMode();
});

onBeforeUnmount(() => {
  controller?.abort();
});
</script>

<template>
  <div class="page assistant-page">
    <div class="page-header">
      <div>
        <h2 class="page-title">助手调试台</h2>
        <div class="page-subtitle">
          在线调试 WebAgent 统一流：chat / workflow / data_query 三态路由与 SSE 帧可视化
        </div>
      </div>
      <div class="header-tags">
        <a-tag :color="modeMeta.color" :bordered="false">{{ modeMeta.text }}</a-tag>
        <a-button id="assistant-new-conversation" type="primary" ghost @click="newConversation">
          <template #icon><PlusOutlined /></template>
          新建对话
        </a-button>
      </div>
    </div>

    <div class="assistant-shell card">
      <aside class="conv-panel">
        <div class="conv-panel-head">
          <span>历史会话</span>
          <a-button :loading="conversationsLoading" size="small" type="text" @click="loadConversations">
            刷新
          </a-button>
        </div>
        <div class="conv-list">
          <button class="conv-new" type="button" @click="newConversation">
            <PlusOutlined /> 开启新对话
          </button>
          <div v-if="!conversations.length && !conversationsLoading" class="conv-empty">
            暂无历史会话
          </div>
          <div
            v-for="conv in conversations"
            :key="conv.id"
            class="conv-item"
            :class="{ active: activeConversationId === conv.id }"
            @click="selectConversation(conv.id)"
          >
            <div class="conv-title">{{ conv.title || '未命名会话' }}</div>
            <div class="conv-meta">
              <span>{{ formatTime(conv.updatedAt) }}</span>
              <span>{{ conv.recordCount }} 条</span>
            </div>
            <button
              v-if="auth.can('conversations:delete')"
              class="conv-del"
              title="删除会话"
              type="button"
              @click.stop="removeConversation(conv.id)"
            >
              <DeleteOutlined />
            </button>
          </div>
        </div>
      </aside>

      <section class="chat-panel">
        <div ref="chatScrollEl" class="chat-scroll">
          <div v-if="messagesLoading" class="chat-loading">
            <LoadingOutlined spin /> 正在加载会话消息…
          </div>

          <div v-if="!turns.length && !messagesLoading" class="chat-empty">
            <div class="empty-icon"><RobotOutlined /></div>
            <h3>开始调试统一流</h3>
            <p>
              发送问题后会按契约帧（meta / status / delta / workflow / data_result / ui_action /
              error / done）逐帧渲染；`history_text` 等旁路字段不会下发到浏览器。
            </p>
            <div class="empty-chips">
              <button
                v-for="item in recommend"
                :key="item.id"
                class="chip"
                type="button"
                @click="send(item.question)"
              >
                {{ item.label }}
              </button>
            </div>
            <div class="empty-hint">
              离线演示模式可直接发送「演示问数」体验只读守卫 + data_result 卡片（使用生成的离线演示数据源）。
            </div>
          </div>

          <div v-for="turn in turns" :key="turn.key" class="turn">
            <div class="msg-user">
              <div class="bubble-user">{{ turn.question }}</div>
            </div>

            <div class="msg-assistant">
              <div class="assistant-avatar"><RobotOutlined /></div>
              <div class="assistant-body">
                <div class="assistant-topline">
                  <span class="assistant-name">WebAgent</span>
                  <a-tag v-if="turn.scene" :bordered="false" class="scene-tag">
                    {{ sceneLabels[turn.scene] || turn.scene }}
                  </a-tag>
                  <a-tag v-if="turn.status === 'interrupted'" color="orange">已停止</a-tag>
                  <a-tag v-else-if="turn.status === 'error'" color="red">异常</a-tag>
                  <span v-if="turn.createdAt" class="turn-time">{{ formatTime(turn.createdAt) }}</span>
                  <span v-if="turn.durationMs !== undefined" class="turn-time">
                    {{ turn.durationMs }} ms
                  </span>
                </div>

                <div v-if="turn.status === 'streaming'" class="thinking-line">
                  <LoadingOutlined spin />
                  <span>{{ turn.statusText || '正在思考…' }}</span>
                </div>
                <div v-else-if="turn.statusText" class="thinking-line done">
                  <span>{{ turn.statusText }}</span>
                </div>

                <div v-if="turn.answer" class="answer-text">{{ turn.answer }}</div>

                <div v-if="turn.workflow" class="workflow-card">
                  <div class="workflow-head">
                    <span class="workflow-badge">工作流选择</span>
                    <span class="workflow-name">
                      <template v-if="turn.workflow.workflow_id">
                        已匹配：{{ turn.workflow.workflow_id }}
                      </template>
                      <template v-else-if="turn.workflow.needs_input">
                        需要补充信息
                      </template>
                      <template v-else-if="turn.workflow.unsupported">
                        暂不支持该操作
                      </template>
                      <template v-else>工作流选择结果</template>
                    </span>
                  </div>
                  <div v-if="turn.workflow.message" class="workflow-msg">
                    {{ turn.workflow.message }}
                  </div>
                  <div v-if="workflowParams(turn.workflow).length" class="workflow-params">
                    <span
                      v-for="param in workflowParams(turn.workflow)"
                      :key="param.key"
                      class="param-chip"
                    >
                      <b>{{ param.key }}</b> = {{ param.value }}
                    </span>
                  </div>
                  <div v-if="turn.workflow.candidates?.length" class="workflow-cands">
                    <span class="cands-label">候选（按序）：</span>
                    <a-tag
                      v-for="(cand, idx) in turn.workflow.candidates"
                      :key="cand"
                      color="blue"
                    >
                      {{ Number(idx) + 1 }}. {{ cand }}
                    </a-tag>
                  </div>
                  <div v-if="turn.workflow.reasoning" class="workflow-reason">
                    推理：{{ turn.workflow.reasoning }}
                  </div>
                </div>

                <DataResultCard
                  v-if="turn.dataResult"
                  :chart-type-override="turn.chartTypeOverride"
                  :result="turn.dataResult"
                  :view="turn.dataView || 'table'"
                  @update:view="(view) => setDataView(turn, view)"
                />

                <div v-if="turn.uiActions?.length" class="ui-actions">
                  <div v-for="(action, idx) in turn.uiActions" :key="idx" class="ui-action">
                    <SettingOutlined /> {{ uiActionText(action) }}
                  </div>
                </div>

                <div v-if="turn.errors?.length" class="turn-errors">
                  <a-alert
                    v-for="(err, idx) in turn.errors"
                    :key="idx"
                    :message="`[${err.code}] ${err.message}`"
                    show-icon
                    type="error"
                  />
                </div>

                <div v-if="turn.frames.length" class="raw-toggle-row">
                  <button :id="'assistant-raw-frames-' + turn.key" class="link-btn" type="button" @click="turn.showRaw = !turn.showRaw">
                    <CodeOutlined />
                    {{ turn.showRaw ? '收起原始帧' : `查看原始帧（${turn.frames.length}）` }}
                  </button>
                </div>
                <pre v-if="turn.showRaw" class="pre-block raw-frames">{{ framesText(turn) }}</pre>
              </div>
            </div>
          </div>
        </div>

        <div class="composer">
          <div class="composer-top">
            <div class="chips">
              <button
                v-for="item in recommend"
                :key="item.id"
                class="chip small"
                :disabled="streaming"
                type="button"
                @click="send(item.question)"
              >
                {{ item.label }}
              </button>
            </div>
            <button class="link-btn" type="button" @click="contextOpen = !contextOpen">
              <SettingOutlined /> {{ contextOpen ? '收起上下文' : '页面上下文' }}
            </button>
          </div>

          <div v-if="contextOpen" class="context-panel">
            <div class="context-grid">
              <label>
                <span>current_path</span>
                <a-input v-model:value="contextForm.current_path" placeholder="/assistant" size="small" />
              </label>
              <label>
                <span>current_title</span>
                <a-input v-model:value="contextForm.current_title" placeholder="助手调试台" size="small" />
              </label>
            </div>
            <label class="context-full">
              <span>page_context（JSON，对象套对象）</span>
              <a-textarea
                v-model:value="contextForm.page_context"
                :auto-size="{ minRows: 2, maxRows: 5 }"
                class="mono"
                placeholder='{"assistant-playground": {"source": "debug-console"}}'
              />
            </label>
            <div class="context-note">
              authorized_paths 由网关按当前账号 RBAC 菜单强制覆写注入，前端不可传；history
              由网关取最近 10 轮 ok 记录在服务端组装。
            </div>
          </div>

          <div class="composer-input">
            <a-textarea
              id="assistant-input"
              v-model:value="input"
              :auto-size="{ minRows: 2, maxRows: 5 }"
              :disabled="streaming"
              placeholder="输入问题，Enter 发送，Shift+Enter 换行"
              @press-enter="onPressEnter"
            />
            <div class="composer-actions">
              <a-button v-if="streaming" danger type="primary" @click="stopStream">
                <template #icon><StopOutlined /></template>
                停止
              </a-button>
              <a-button v-else id="assistant-send" :disabled="!input.trim()" type="primary" @click="send()">
                <template #icon><SendOutlined /></template>
                发送
              </a-button>
            </div>
          </div>
        </div>
      </section>
    </div>
  </div>
</template>

<style scoped>
.assistant-page {
  display: flex;
  flex-direction: column;
  height: 100%;
  min-height: 0;
}

.header-tags {
  display: flex;
  align-items: center;
  gap: 10px;
}

.header-tags .ant-tag {
  margin-inline-end: 0;
  padding: 4px 10px;
  font-size: 12px;
}

.assistant-shell {
  display: flex;
  flex: 1;
  min-height: 520px;
  overflow: hidden;
}

.conv-panel {
  display: flex;
  width: 236px;
  flex: 0 0 236px;
  flex-direction: column;
  border-right: 1px solid var(--wa-border);
  background: #fbfcfe;
}

.conv-panel-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 12px 12px 8px 14px;
  color: #334155;
  font-size: 13px;
  font-weight: 600;
}

.conv-list {
  flex: 1;
  padding: 0 10px 12px;
  overflow-y: auto;
}

.conv-new {
  display: flex;
  width: 100%;
  align-items: center;
  justify-content: center;
  gap: 6px;
  margin-bottom: 10px;
  padding: 8px 10px;
  border: 1px dashed #bfdbfe;
  border-radius: 9px;
  background: #eff6ff;
  color: #1d4ed8;
  font-size: 13px;
  cursor: pointer;
}

.conv-new:hover {
  background: #dbeafe;
}

.conv-empty {
  padding: 24px 0;
  color: #94a3b8;
  font-size: 12px;
  text-align: center;
}

.conv-item {
  position: relative;
  margin-bottom: 6px;
  padding: 9px 28px 8px 10px;
  border: 1px solid transparent;
  border-radius: 9px;
  cursor: pointer;
}

.conv-item:hover {
  background: #f1f5f9;
}

.conv-item.active {
  border-color: #bfdbfe;
  background: #eff6ff;
}

.conv-title {
  overflow: hidden;
  color: #0f172a;
  font-size: 13px;
  font-weight: 500;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.conv-meta {
  display: flex;
  gap: 8px;
  margin-top: 4px;
  color: #94a3b8;
  font-size: 11px;
}

.conv-del {
  position: absolute;
  top: 9px;
  right: 6px;
  display: none;
  padding: 2px;
  border: none;
  background: transparent;
  color: #94a3b8;
  font-size: 12px;
  cursor: pointer;
}

.conv-item:hover .conv-del {
  display: inline-flex;
}

.conv-del:hover {
  color: #ef4444;
}

.chat-panel {
  display: flex;
  min-width: 0;
  flex: 1;
  flex-direction: column;
}

.chat-scroll {
  flex: 1;
  padding: 20px 22px 8px;
  overflow-y: auto;
}

.chat-loading {
  padding: 12px;
  color: #64748b;
  font-size: 13px;
  text-align: center;
}

.chat-empty {
  display: flex;
  max-width: 560px;
  flex-direction: column;
  align-items: center;
  margin: 46px auto 0;
  text-align: center;
}

.empty-icon {
  display: flex;
  width: 54px;
  height: 54px;
  align-items: center;
  justify-content: center;
  border-radius: 16px;
  background: linear-gradient(135deg, #dbeafe, #e0e7ff);
  color: #2563eb;
  font-size: 26px;
}

.chat-empty h3 {
  margin: 14px 0 6px;
  color: #0f172a;
  font-size: 17px;
  font-weight: 600;
}

.chat-empty p {
  margin: 0 0 16px;
  color: #64748b;
  font-size: 13px;
  line-height: 1.75;
}

.empty-chips {
  display: flex;
  flex-wrap: wrap;
  justify-content: center;
  gap: 8px;
}

.empty-hint {
  margin-top: 16px;
  padding: 9px 12px;
  border-radius: 8px;
  background: #f8fafc;
  color: #64748b;
  font-size: 12px;
  line-height: 1.6;
}

.chip {
  padding: 7px 12px;
  border: 1px solid #dbe6f6;
  border-radius: 999px;
  background: #fff;
  color: #1e40af;
  font-size: 12px;
  cursor: pointer;
  transition: all 0.15s;
}

.chip:hover:not(:disabled) {
  border-color: #93c5fd;
  background: #eff6ff;
}

.chip:disabled {
  opacity: 0.55;
  cursor: not-allowed;
}

.chip.small {
  padding: 4px 10px;
}

.turn {
  margin-bottom: 18px;
}

.msg-user {
  display: flex;
  justify-content: flex-end;
  margin-bottom: 10px;
}

.bubble-user {
  max-width: 78%;
  padding: 9px 13px;
  border-radius: 12px 12px 4px 12px;
  background: #2563eb;
  color: #fff;
  font-size: 13px;
  line-height: 1.6;
  white-space: pre-wrap;
  word-break: break-word;
}

.msg-assistant {
  display: flex;
  align-items: flex-start;
  gap: 10px;
}

.assistant-avatar {
  display: flex;
  width: 30px;
  height: 30px;
  flex: 0 0 30px;
  align-items: center;
  justify-content: center;
  border-radius: 9px;
  background: linear-gradient(135deg, #2563eb, #6366f1);
  color: #fff;
  font-size: 15px;
}

.assistant-body {
  min-width: 0;
  flex: 1;
  padding: 10px 13px 11px;
  border: 1px solid var(--wa-border);
  border-radius: 4px 12px 12px 12px;
  background: #fff;
}

.assistant-topline {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  margin-bottom: 4px;
}

.assistant-name {
  color: #0f172a;
  font-size: 13px;
  font-weight: 600;
}

.scene-tag {
  margin-inline-end: 0;
  font-size: 11px;
}

.turn-time {
  color: #94a3b8;
  font-size: 11px;
}

.thinking-line {
  display: flex;
  align-items: center;
  gap: 6px;
  margin: 4px 0;
  color: #2563eb;
  font-size: 12px;
}

.thinking-line.done {
  color: #94a3b8;
}

.answer-text {
  color: #1e293b;
  font-size: 13px;
  line-height: 1.8;
  white-space: pre-wrap;
  word-break: break-word;
}

.workflow-card {
  margin-top: 10px;
  padding: 11px 13px;
  border: 1px solid #e9d5ff;
  border-radius: 10px;
  background: #faf5ff;
}

.workflow-head {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 6px;
}

.workflow-badge {
  padding: 2px 8px;
  border-radius: 6px;
  background: #7c3aed;
  color: #fff;
  font-size: 11px;
  font-weight: 550;
}

.workflow-name {
  color: #5b21b6;
  font-size: 13px;
  font-weight: 600;
}

.workflow-msg {
  color: #4c1d95;
  font-size: 12px;
  line-height: 1.65;
}

.workflow-params {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  margin-top: 8px;
}

.param-chip {
  padding: 2px 8px;
  border-radius: 6px;
  background: #f3e8ff;
  color: #6b21a8;
  font-size: 12px;
}

.workflow-cands {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
  margin-top: 8px;
}

.cands-label {
  color: #6b21a8;
  font-size: 12px;
}

.workflow-reason {
  margin-top: 8px;
  color: #7c3aed;
  font-size: 12px;
  line-height: 1.6;
}

.ui-actions {
  display: flex;
  flex-direction: column;
  gap: 6px;
  margin-top: 10px;
}

.ui-action {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 6px 10px;
  border-radius: 8px;
  background: #f0f9ff;
  color: #075985;
  font-size: 12px;
}

.turn-errors {
  display: flex;
  flex-direction: column;
  gap: 6px;
  margin-top: 10px;
}

.raw-toggle-row {
  margin-top: 8px;
}

.link-btn {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 2px 0;
  border: none;
  background: transparent;
  color: #2563eb;
  font-size: 12px;
  cursor: pointer;
}

.link-btn:hover {
  color: #1d4ed8;
}

.raw-frames {
  max-height: 280px;
  margin-top: 8px;
}

.composer {
  padding: 10px 18px 14px;
  border-top: 1px solid var(--wa-border);
  background: #fff;
}

.composer-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  margin-bottom: 8px;
}

.chips {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.context-panel {
  margin-bottom: 10px;
  padding: 11px 12px;
  border: 1px solid #e2e8f0;
  border-radius: 10px;
  background: #f8fafc;
}

.context-grid {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 10px;
}

.context-panel label {
  display: flex;
  flex-direction: column;
  gap: 4px;
  color: #475569;
  font-size: 12px;
}

.context-full {
  margin-top: 10px;
}

.context-note {
  margin-top: 8px;
  color: #94a3b8;
  font-size: 11px;
  line-height: 1.6;
}

.composer-input {
  display: flex;
  align-items: flex-end;
  gap: 10px;
}

.composer-input .ant-input {
  font-size: 13px;
}

.composer-actions {
  padding-bottom: 2px;
}

@media (max-width: 900px) {
  .conv-panel {
    display: none;
  }

  .context-grid {
    grid-template-columns: 1fr;
  }
}
</style>
