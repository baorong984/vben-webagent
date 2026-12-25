<script setup lang="ts">
import {
  CheckCircleOutlined,
  CloseCircleOutlined,
  CloseOutlined,
  ExclamationCircleOutlined,
  LoadingOutlined,
  MinusCircleOutlined,
  PlusOutlined,
  RobotOutlined,
  SendOutlined,
  StopOutlined,
} from '@ant-design/icons-vue';
import { computed, nextTick, onMounted, ref, watch } from 'vue';
import { useRoute } from 'vue-router';

import DataResultCard from '@/components/DataResultCard.vue';
import type { AssistantTurn, WorkflowPlan, WorkflowPlanStatus, WorkflowStepStatus } from '@/store/assistant';
import { useAssistantStore } from '@/store/assistant';

const assistant = useAssistantStore();
const route = useRoute();
const scrollEl = ref<HTMLDivElement | null>(null);

const currentPath = computed(() => route.path || '/');
const currentTitle = computed(() => String(route.meta?.title || ''));
const modeLabel = computed(() => {
  if (assistant.gatewayMode === 'lab') return 'lab 运行时';
  if (assistant.gatewayMode === 'demo') return '离线演示';
  return '';
});

function ask(question?: string): void {
  void assistant.send(question);
}

function onKeydown(event: KeyboardEvent): void {
  if (event.key !== 'Enter' || event.shiftKey || event.isComposing) {
    return;
  }
  event.preventDefault();
  ask();
}

function showBubble(turn: AssistantTurn): boolean {
  return Boolean(
    turn.answer ||
      turn.statusText ||
      turn.errors?.length ||
      turn.actionNotice ||
      (turn.workflow && !turn.plan) ||
      (turn.status === 'streaming' && !turn.plan && !turn.dataResult),
  );
}

function isPlainSelection(turn: AssistantTurn): boolean {
  return Boolean(turn.workflow && !turn.plan);
}

const CRUD_LABELS: Record<string, string> = {
  query: '查询',
  create: '新增',
  update: '修改',
  delete: '删除',
};

function crudLabel(crud: string): string {
  return CRUD_LABELS[crud] || crud || '操作';
}

function planKicker(plan: WorkflowPlan): string {
  return plan.confirmNeeded ? '智操 · 操作确认' : '智导 · 页面执行';
}

const PLAN_STATUS_LABELS: Record<WorkflowPlanStatus, string> = {
  ready: '待执行',
  pending_confirm: '待确认',
  blocked: '已阻止',
  running: '执行中',
  success: '已完成',
  error: '失败',
  cancelled: '已取消',
};

function planStatusLabel(status: WorkflowPlanStatus): string {
  return PLAN_STATUS_LABELS[status] || status;
}

function stepStatusText(status: WorkflowStepStatus): string {
  const map: Record<WorkflowStepStatus, string> = {
    pending: '待执行',
    executing: '执行中',
    success: '成功',
    error: '失败',
    cancelled: '已取消',
    skipped: '已跳过',
  };
  return map[status] || status;
}

function scrollToBottom(): void {
  void nextTick(() => {
    const el = scrollEl.value;
    if (el) {
      el.scrollTop = el.scrollHeight;
    }
  });
}

watch(
  () => assistant.scrollTick,
  () => {
    if (assistant.open) {
      scrollToBottom();
    }
  },
);

watch(
  () => assistant.open,
  (value) => {
    if (value) {
      scrollToBottom();
    }
  },
);

watch(currentTitle, (title, previous) => {
  if (assistant.open && title !== previous) {
    assistant.scrollTick += 1;
  }
});

onMounted(() => {
  void assistant.initDock();
});
</script>

<template>
  <template v-if="assistant.canUseAssistant">
    <button
      v-if="!assistant.open"
      id="assistant-fab"
      class="assistant-fab"
      title="智能助手（智导 · 智操 · 智问）"
      type="button"
      @click="assistant.toggleOpen()"
    >
      <RobotOutlined />
      <span v-if="assistant.runningPlanCount" class="fab-running" />
    </button>

    <transition name="assistant-panel">
      <section v-if="assistant.open" id="assistant-dock" aria-label="智能助手" class="assistant-dock">
        <header class="dock-header">
          <div class="dock-title">
            <span class="dock-avatar"><RobotOutlined /></span>
            <div class="dock-title-text">
              <div class="dock-name">WebAgent 助手</div>
              <div class="dock-tags">
                <span>智导</span>
                <span>智操</span>
                <span>智问</span>
                <em v-if="modeLabel">{{ modeLabel }}</em>
              </div>
            </div>
          </div>
          <div class="dock-actions">
            <button
              id="assistant-dock-new"
              class="icon-btn"
              title="新会话"
              type="button"
              @click="assistant.newConversation()"
            >
              <PlusOutlined />
            </button>
            <button class="icon-btn" title="收起" type="button" @click="assistant.open = false">
              <CloseOutlined />
            </button>
          </div>
        </header>

        <div ref="scrollEl" class="dock-body">
          <div v-if="!assistant.turns.length" class="dock-empty">
            <div class="empty-badge"><RobotOutlined /></div>
            <div class="empty-title">我可以帮你导航、办事与问数</div>
            <p class="empty-desc">
              当前页面：<span class="code-inline">{{ currentTitle || currentPath }}</span>
              。页面上下文会随提问自动附带，无需重复描述当前在哪一页。
            </p>
            <div v-if="!assistant.recommend.length" class="empty-generic-hint">
              输入问题或操作指令即可开始。
            </div>
            <template v-if="assistant.recommend.length">
              <div class="empty-section-title">推荐问题</div>
              <div class="rec-list">
                <button
                  v-for="item in assistant.recommend"
                  :id="'assistant-dock-rec-' + item.id"
                  :key="item.id"
                  class="rec-chip"
                  type="button"
                  @click="ask(item.question)"
                >
                  {{ item.label }}
                </button>
              </div>
            </template>
          </div>

          <div v-for="turn in assistant.turns" :key="turn.key" class="turn">
            <div class="msg msg-user">
              <div class="bubble user-bubble">{{ turn.question }}</div>
            </div>

            <div class="msg msg-assistant">
              <div class="assistant-avatar"><RobotOutlined /></div>
              <div class="assistant-column">
                <div v-if="showBubble(turn)" class="bubble assistant-bubble">
                  <div v-if="turn.statusText" class="status-line">
                    <LoadingOutlined spin /> {{ turn.statusText }}
                  </div>
                  <div v-if="turn.answer" :id="'assistant-answer-' + turn.key" class="answer-text">{{ turn.answer }}</div>
                  <div
                    v-for="(err, idx) in turn.errors"
                    :id="'assistant-error-' + turn.key + '-' + idx"
                    :key="idx"
                    class="error-line"
                  >
                    <ExclamationCircleOutlined />
                    <span>{{ err.message }}</span>
                    <span v-if="err.code" class="error-code">{{ err.code }}</span>
                  </div>
                  <div v-if="turn.actionNotice" class="notice-line">{{ turn.actionNotice }}</div>
                  <template v-if="isPlainSelection(turn)">
                    <div
                      v-if="turn.workflow.needs_input"
                      class="selection-card"
                      :id="'assistant-selection-' + turn.key"
                    >
                      <div class="selection-title">需要补充信息</div>
                      <p v-if="turn.workflow.message" class="selection-msg">{{ turn.workflow.message }}</p>
                      <div v-if="turn.workflow.candidates?.length" class="candidate-list">
                        <button
                          v-for="candidate in turn.workflow.candidates"
                          :key="candidate"
                          class="candidate-chip"
                          type="button"
                          @click="ask(candidate)"
                        >
                          {{ candidate }}
                        </button>
                      </div>
                    </div>
                    <div
                      v-else-if="turn.workflow.unsupported"
                      class="selection-card"
                      :id="'assistant-selection-' + turn.key"
                    >
                      <div class="selection-title">暂不支持该操作</div>
                      <p class="selection-msg">{{ turn.workflow.message || '当前没有匹配的工作流。' }}</p>
                    </div>
                  </template>
                </div>

                <div
                  v-if="turn.plan"
                  :id="'assistant-plan-' + turn.key"
                  class="plan-card"
                  :class="'plan-' + turn.plan.status"
                >
                  <div class="plan-head">
                    <div>
                      <div class="plan-kicker">{{ planKicker(turn.plan) }}</div>
                      <div class="plan-name">
                        {{ turn.plan.name }}
                        <span class="plan-id">{{ turn.plan.workflowId }}</span>
                      </div>
                      <div v-if="turn.plan.moduleTitle" class="plan-module">
                        {{ turn.plan.moduleTitle }} · {{ crudLabel(turn.plan.crud) }}
                      </div>
                    </div>
                    <span class="plan-status">{{ planStatusLabel(turn.plan.status) }}</span>
                  </div>

                  <div v-if="turn.plan.paramEntries.length" class="plan-params">
                    <div v-for="param in turn.plan.paramEntries" :key="param.key" class="param-row">
                      <span class="param-key">{{ param.key }}</span>
                      <span class="param-label">{{ param.label }}</span>
                      <span class="param-value" :class="{ cleared: param.cleared }">
                        {{ param.cleared ? '（清空）' : param.value }}
                      </span>
                    </div>
                  </div>

                  <div v-if="turn.plan.errors.length" class="plan-errors">
                    <div v-for="(err, idx) in turn.plan.errors" :key="idx">
                      <ExclamationCircleOutlined /> {{ err }}
                    </div>
                  </div>

                  <div v-if="turn.plan.status === 'pending_confirm'" class="confirm-tip">
                    该操作会修改后台数据，确认后才会执行页面步骤。
                  </div>

                  <ol v-if="turn.plan.steps.length" class="step-list">
                    <li
                      v-for="step in turn.plan.steps"
                      :key="step.index"
                      class="step-item"
                      :class="'step-' + step.status"
                    >
                      <span class="step-icon">
                        <LoadingOutlined v-if="step.status === 'executing'" spin />
                        <CheckCircleOutlined v-else-if="step.status === 'success'" />
                        <CloseCircleOutlined v-else-if="step.status === 'error'" />
                        <MinusCircleOutlined v-else-if="step.status === 'cancelled' || step.status === 'skipped'" />
                        <span v-else class="step-dot" />
                      </span>
                      <div class="step-body">
                        <div class="step-desc">{{ step.description }}</div>
                        <div v-if="step.message" class="step-msg">{{ step.message }}</div>
                        <div v-if="step.error" class="step-err">{{ step.error }}</div>
                        <span class="sr-only">{{ stepStatusText(step.status) }}</span>
                      </div>
                    </li>
                  </ol>

                  <div v-if="turn.plan.progressText" class="plan-progress">
                    <LoadingOutlined spin /> {{ turn.plan.progressText }}
                  </div>
                  <div
                    v-if="turn.plan.message"
                    class="plan-message"
                    :class="{ ok: turn.plan.status === 'success', cancelled: turn.plan.status === 'cancelled' }"
                  >
                    {{ turn.plan.message }}
                  </div>

                  <div class="plan-actions">
                    <template v-if="turn.plan.status === 'pending_confirm'">
                      <button
                        :id="'assistant-workflow-confirm-' + turn.key"
                        class="plan-btn primary"
                        type="button"
                        @click="assistant.confirmWorkflow(turn)"
                      >
                        确认执行
                      </button>
                      <button
                        :id="'assistant-workflow-cancel-' + turn.key"
                        class="plan-btn ghost"
                        type="button"
                        @click="assistant.cancelWorkflow(turn)"
                      >
                        取消
                      </button>
                    </template>
                    <button
                      v-else-if="turn.plan.status === 'running'"
                      :id="'assistant-workflow-cancel-' + turn.key"
                      class="plan-btn ghost"
                      type="button"
                      @click="assistant.cancelWorkflow(turn)"
                    >
                      中止执行
                    </button>
                    <button
                      v-else-if="turn.plan.status === 'error'"
                      :id="'assistant-workflow-retry-' + turn.key"
                      class="plan-btn ghost"
                      type="button"
                      @click="assistant.retryWorkflow(turn)"
                    >
                      重新执行
                    </button>
                    <span v-else-if="turn.plan.status === 'success'" class="plan-done">
                      <CheckCircleOutlined /> 步骤已执行
                    </span>
                  </div>
                </div>

                <DataResultCard
                  v-if="turn.dataResult"
                  :chart-type-override="turn.chartTypeOverride"
                  :result="turn.dataResult"
                  :view="turn.dataView"
                  @update:view="(value) => (turn.dataView = value)"
                />
              </div>
            </div>
          </div>
        </div>

        <footer class="dock-footer">
          <div class="context-hint">
            当前页面：<span>{{ currentPath }}</span>
            <template v-if="currentTitle"> · {{ currentTitle }}</template>
          </div>
          <div class="composer">
            <textarea
              id="assistant-dock-input"
              v-model="assistant.input"
              aria-label="输入问题或操作指令"
              placeholder="输入问题或操作指令，Enter 发送，Shift+Enter 换行"
              rows="2"
              @keydown="onKeydown"
            />
            <button
              v-if="assistant.streaming"
              id="assistant-dock-stop"
              class="send-btn stop"
              title="停止生成"
              type="button"
              @click="assistant.stopStream()"
            >
              <StopOutlined />
            </button>
            <button
              v-else
              id="assistant-dock-send"
              class="send-btn"
              :disabled="!assistant.input.trim()"
              title="发送"
              type="button"
              @click="ask()"
            >
              <SendOutlined />
            </button>
          </div>
          <div class="composer-tip">Enter 发送 · Shift+Enter 换行 · 写操作会先弹出确认卡片</div>
        </footer>
      </section>
    </transition>
  </template>
</template>

<style scoped>
.assistant-fab {
  position: fixed;
  right: 24px;
  bottom: 24px;
  z-index: 1100;
  display: flex;
  width: 54px;
  height: 54px;
  align-items: center;
  justify-content: center;
  border: none;
  border-radius: 50%;
  background: linear-gradient(135deg, #2563eb, #6366f1);
  box-shadow: 0 12px 30px -8px rgb(37 99 235 / 65%);
  color: #fff;
  font-size: 23px;
  cursor: pointer;
  transition:
    transform 0.18s ease,
    box-shadow 0.18s ease;
}

.assistant-fab:hover {
  transform: translateY(-2px) scale(1.03);
  box-shadow: 0 16px 34px -8px rgb(37 99 235 / 75%);
}

.fab-running {
  position: absolute;
  top: 5px;
  right: 5px;
  width: 11px;
  height: 11px;
  border: 2px solid #fff;
  border-radius: 50%;
  background: #f59e0b;
}

.assistant-dock {
  position: fixed;
  right: 24px;
  bottom: 24px;
  z-index: 1150;
  display: flex;
  width: 440px;
  max-width: calc(100vw - 32px);
  height: min(740px, calc(100vh - 48px));
  flex-direction: column;
  overflow: hidden;
  border: 1px solid #dbe4f2;
  border-radius: 18px;
  background: #fff;
  box-shadow: 0 24px 64px -18px rgb(15 23 42 / 38%);
}

.dock-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 13px 14px 12px;
  background: linear-gradient(135deg, #0f172a, #1e3a8a);
  color: #fff;
}

.dock-title {
  display: flex;
  min-width: 0;
  align-items: center;
  gap: 10px;
}

.dock-avatar {
  display: flex;
  width: 34px;
  height: 34px;
  flex: 0 0 34px;
  align-items: center;
  justify-content: center;
  border-radius: 10px;
  background: rgb(255 255 255 / 14%);
  font-size: 17px;
}

.dock-title-text {
  min-width: 0;
}

.dock-name {
  font-size: 15px;
  font-weight: 650;
  letter-spacing: 0.01em;
}

.dock-tags {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 5px;
  margin-top: 4px;
  font-size: 11px;
}

.dock-tags span {
  padding: 1px 6px;
  border-radius: 5px;
  background: rgb(255 255 255 / 14%);
  color: #dbeafe;
}

.dock-tags em {
  margin-left: 2px;
  color: #93c5fd;
  font-style: normal;
}

.dock-actions {
  display: flex;
  gap: 4px;
}

.icon-btn {
  display: flex;
  width: 30px;
  height: 30px;
  align-items: center;
  justify-content: center;
  border: none;
  border-radius: 8px;
  background: transparent;
  color: #dbeafe;
  font-size: 13px;
  cursor: pointer;
}

.icon-btn:hover {
  background: rgb(255 255 255 / 14%);
}

.dock-body {
  flex: 1;
  min-height: 0;
  padding: 14px 14px 8px;
  overflow-y: auto;
  background: #f8fafd;
}

.dock-empty {
  padding: 14px 4px 8px;
  color: #334155;
}

.empty-badge {
  display: flex;
  width: 42px;
  height: 42px;
  align-items: center;
  justify-content: center;
  margin-bottom: 10px;
  border-radius: 13px;
  background: linear-gradient(135deg, #dbeafe, #e0e7ff);
  color: #2563eb;
  font-size: 20px;
}

.empty-title {
  color: #0f172a;
  font-size: 15px;
  font-weight: 650;
}

.empty-desc {
  margin: 6px 0 14px;
  color: #64748b;
  font-size: 12px;
  line-height: 1.65;
}

.empty-generic-hint {
  color: #8c8c8c;
  font-size: 12px;
  line-height: 1.6;
}

.empty-section-title {
  margin-bottom: 7px;
  color: #64748b;
  font-size: 11px;
  font-weight: 600;
  letter-spacing: 0.06em;
  text-transform: uppercase;
}

.example-list,
.rec-list {
  display: flex;
  flex-wrap: wrap;
  gap: 7px;
  margin-bottom: 14px;
}

.example-chip,
.rec-chip,
.candidate-chip {
  padding: 6px 10px;
  border: 1px solid #dbe6f6;
  border-radius: 9px;
  background: #fff;
  color: #1e40af;
  font-size: 12px;
  line-height: 1.35;
  text-align: left;
  cursor: pointer;
  transition: all 0.15s;
}

.example-chip:hover,
.rec-chip:hover,
.candidate-chip:hover {
  border-color: #93c5fd;
  background: #eff6ff;
}

.turn {
  margin-bottom: 14px;
}

.msg {
  display: flex;
}

.msg-user {
  justify-content: flex-end;
  margin-bottom: 8px;
}

.bubble {
  padding: 9px 12px;
  border-radius: 12px;
  font-size: 13px;
  line-height: 1.65;
  overflow-wrap: anywhere;
}

.user-bubble {
  max-width: 86%;
  border-bottom-right-radius: 4px;
  background: #2563eb;
  color: #fff;
  white-space: pre-wrap;
}

.msg-assistant {
  align-items: flex-start;
  gap: 8px;
}

.assistant-avatar {
  display: flex;
  width: 26px;
  height: 26px;
  flex: 0 0 26px;
  align-items: center;
  justify-content: center;
  margin-top: 2px;
  border-radius: 8px;
  background: #dbeafe;
  color: #1d4ed8;
  font-size: 13px;
}

.assistant-column {
  min-width: 0;
  flex: 1;
}

.assistant-bubble {
  border: 1px solid #e4ebf6;
  border-bottom-left-radius: 4px;
  background: #fff;
  color: #0f172a;
}

.status-line {
  display: flex;
  align-items: center;
  gap: 6px;
  color: #64748b;
  font-size: 12px;
}

.answer-text {
  white-space: pre-wrap;
}

.error-line {
  display: flex;
  align-items: flex-start;
  gap: 6px;
  color: #b91c1c;
  font-size: 12.5px;
}

.error-line + .error-line {
  margin-top: 4px;
}

.error-code {
  flex: 0 0 auto;
  padding: 0 5px;
  border-radius: 4px;
  background: #fee2e2;
  color: #b91c1c;
  font-family: 'SFMono-Regular', Consolas, monospace;
  font-size: 10px;
  line-height: 1.6;
}

.notice-line {
  margin-top: 6px;
  padding: 6px 8px;
  border-radius: 7px;
  background: #eef6ff;
  color: #1e40af;
  font-size: 12px;
}

.selection-card {
  margin-top: 8px;
  padding: 9px 10px;
  border: 1px solid #dbe6f6;
  border-radius: 10px;
  background: #fbfdff;
}

.selection-title {
  color: #0f172a;
  font-size: 13px;
  font-weight: 600;
}

.selection-msg {
  margin: 4px 0 0;
  color: #475569;
  font-size: 12.5px;
  line-height: 1.6;
}

.candidate-list {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  margin-top: 8px;
}

.plan-card {
  margin-top: 8px;
  padding: 11px 12px;
  border: 1px solid #dbe6f6;
  border-radius: 12px;
  background: #fff;
}

.plan-card.plan-pending_confirm {
  border-color: #fcd9a8;
  background: #fffbf5;
}

.plan-card.plan-blocked,
.plan-card.plan-error {
  border-color: #fecaca;
  background: #fffafa;
}

.plan-card.plan-success {
  border-color: #bbf7d0;
  background: #f8fffa;
}

.plan-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 10px;
}

.plan-kicker {
  color: #2563eb;
  font-size: 11px;
  font-weight: 650;
  letter-spacing: 0.04em;
}

.plan-name {
  margin-top: 2px;
  color: #0f172a;
  font-size: 14px;
  font-weight: 650;
}

.plan-id {
  margin-left: 5px;
  color: #94a3b8;
  font-family: 'SFMono-Regular', Consolas, monospace;
  font-size: 10.5px;
  font-weight: 400;
}

.plan-module {
  margin-top: 2px;
  color: #64748b;
  font-size: 11.5px;
}

.plan-status {
  flex: 0 0 auto;
  padding: 2px 8px;
  border-radius: 999px;
  background: #eef2f7;
  color: #475569;
  font-size: 11px;
  font-weight: 550;
}

.plan-pending_confirm .plan-status {
  background: #ffedd5;
  color: #b45309;
}

.plan-running .plan-status {
  background: #dbeafe;
  color: #1d4ed8;
}

.plan-success .plan-status {
  background: #dcfce7;
  color: #15803d;
}

.plan-error .plan-status,
.plan-blocked .plan-status {
  background: #fee2e2;
  color: #b91c1c;
}

.plan-params {
  display: flex;
  flex-direction: column;
  gap: 4px;
  margin-top: 9px;
  padding: 8px 9px;
  border-radius: 8px;
  background: #f8fafc;
}

.param-row {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  gap: 6px;
  font-size: 12px;
}

.param-key {
  color: #1d4ed8;
  font-family: 'SFMono-Regular', Consolas, monospace;
  font-size: 11px;
}

.param-label {
  color: #64748b;
  font-size: 11.5px;
}

.param-value {
  color: #0f172a;
  font-weight: 550;
  overflow-wrap: anywhere;
}

.param-value.cleared {
  color: #94a3b8;
  font-weight: 400;
}

.plan-errors {
  display: flex;
  flex-direction: column;
  gap: 4px;
  margin-top: 8px;
  color: #b91c1c;
  font-size: 12px;
  line-height: 1.55;
}

.confirm-tip {
  margin-top: 8px;
  color: #b45309;
  font-size: 12px;
  line-height: 1.55;
}

.step-list {
  display: flex;
  flex-direction: column;
  gap: 6px;
  margin: 10px 0 0;
  padding: 0;
  list-style: none;
}

.step-item {
  display: flex;
  align-items: flex-start;
  gap: 7px;
}

.step-icon {
  display: flex;
  width: 16px;
  height: 20px;
  flex: 0 0 16px;
  align-items: center;
  justify-content: center;
  font-size: 12px;
  color: #94a3b8;
}

.step-success .step-icon {
  color: #16a34a;
}

.step-error .step-icon {
  color: #dc2626;
}

.step-executing .step-icon {
  color: #2563eb;
}

.step-dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: #cbd5e1;
}

.step-body {
  min-width: 0;
  flex: 1;
}

.step-desc {
  color: #334155;
  font-size: 12.5px;
  line-height: 1.5;
}

.step-pending .step-desc,
.step-skipped .step-desc {
  color: #94a3b8;
}

.step-msg {
  color: #15803d;
  font-size: 11.5px;
  line-height: 1.5;
}

.step-err {
  color: #b91c1c;
  font-size: 11.5px;
  line-height: 1.5;
}

.plan-progress {
  display: flex;
  align-items: center;
  gap: 6px;
  margin-top: 8px;
  color: #1d4ed8;
  font-size: 12px;
}

.plan-message {
  margin-top: 8px;
  padding: 7px 9px;
  border-radius: 8px;
  background: #eef6ff;
  color: #1e40af;
  font-size: 12.5px;
  line-height: 1.55;
}

.plan-message.ok {
  background: #ecfdf3;
  color: #15803d;
}

.plan-message.cancelled {
  background: #f1f5f9;
  color: #64748b;
}

.plan-actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  margin-top: 10px;
}

.plan-actions:empty {
  display: none;
}

.plan-btn {
  padding: 5px 13px;
  border-radius: 8px;
  font-size: 12.5px;
  font-weight: 550;
  cursor: pointer;
}

.plan-btn.primary {
  border: 1px solid #2563eb;
  background: #2563eb;
  color: #fff;
}

.plan-btn.primary:hover {
  background: #1d4ed8;
}

.plan-btn.ghost {
  border: 1px solid #cbd5e1;
  background: #fff;
  color: #475569;
}

.plan-btn.ghost:hover {
  border-color: #94a3b8;
  color: #0f172a;
}

.plan-done {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  color: #15803d;
  font-size: 12px;
  font-weight: 550;
}

.assistant-column :deep(.data-card) {
  margin-top: 8px;
}

.dock-footer {
  padding: 9px 12px 11px;
  border-top: 1px solid #e8eef7;
  background: #fff;
}

.context-hint {
  margin-bottom: 6px;
  overflow: hidden;
  color: #94a3b8;
  font-size: 11px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.context-hint span {
  color: #64748b;
  font-family: 'SFMono-Regular', Consolas, monospace;
}

.composer {
  display: flex;
  align-items: flex-end;
  gap: 8px;
  padding: 7px 8px 7px 10px;
  border: 1px solid #dbe4f2;
  border-radius: 12px;
  background: #f8fafd;
  transition: border-color 0.15s;
}

.composer:focus-within {
  border-color: #93c5fd;
  background: #fff;
}

.composer textarea {
  flex: 1;
  min-height: 40px;
  max-height: 110px;
  padding: 4px 0;
  border: none;
  outline: none;
  background: transparent;
  color: #0f172a;
  font-family: inherit;
  font-size: 13px;
  line-height: 1.55;
  resize: none;
}

.send-btn {
  display: flex;
  width: 32px;
  height: 32px;
  flex: 0 0 32px;
  align-items: center;
  justify-content: center;
  border: none;
  border-radius: 9px;
  background: #2563eb;
  color: #fff;
  font-size: 14px;
  cursor: pointer;
}

.send-btn:hover:not(:disabled) {
  background: #1d4ed8;
}

.send-btn:disabled {
  background: #cbd5e1;
  cursor: not-allowed;
}

.send-btn.stop {
  background: #ef4444;
}

.composer-tip {
  margin-top: 6px;
  color: #94a3b8;
  font-size: 10.5px;
  text-align: right;
}

.sr-only {
  position: absolute;
  width: 1px;
  height: 1px;
  padding: 0;
  margin: -1px;
  overflow: hidden;
  clip: rect(0, 0, 0, 0);
  white-space: nowrap;
  border: 0;
}

.assistant-panel-enter-active,
.assistant-panel-leave-active {
  transition:
    opacity 0.18s ease,
    transform 0.18s ease;
}

.assistant-panel-enter-from,
.assistant-panel-leave-to {
  opacity: 0;
  transform: translateY(10px) scale(0.98);
}

@media (width <= 640px) {
  .assistant-dock {
    right: 8px;
    bottom: 8px;
    height: calc(100vh - 16px);
    max-width: calc(100vw - 16px);
  }

  .assistant-fab {
    right: 16px;
    bottom: 16px;
  }
}
</style>
