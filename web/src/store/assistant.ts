import { message } from 'ant-design-vue';
import { defineStore } from 'pinia';
import { computed, ref } from 'vue';

import type { AssistantFrame, AssistantStreamPayload, RecommendQuestion } from '@/api/assistant';
import { fetchRecommendQuestions, streamAssistant } from '@/api/assistant';
import { conversationApi } from '@/api/conversations';
import { listAllModules, resolveModuleByRoute, resolveWorkflow } from '@/agent/catalog.js';
import { getModuleRuntime } from '@/agent/toolRegistry.js';
import { executeWorkflow, resolveStep, validateWorkflowParams } from '@/agent/workflowExecutor.js';
import { router } from '@/router';
import { useAccessStore } from '@/store/access';
import { useAuthStore } from '@/store/auth';

export type WorkflowStepStatus = 'pending' | 'executing' | 'success' | 'error' | 'cancelled' | 'skipped';
export type WorkflowPlanStatus =
  | 'ready'
  | 'pending_confirm'
  | 'blocked'
  | 'running'
  | 'success'
  | 'error'
  | 'cancelled';

export interface WorkflowStepState {
  index: number;
  totalSteps: number;
  type: string;
  description: string;
  params: Record<string, any>;
  status: WorkflowStepStatus;
  result?: any;
  message?: string;
  error?: string;
}

export interface WorkflowParamEntry {
  key: string;
  label: string;
  value: string;
  cleared?: boolean;
}

export interface WorkflowPlan {
  workflowId: string;
  module: string;
  moduleTitle: string;
  name: string;
  description: string;
  crud: string;
  confirmNeeded: boolean;
  params: Record<string, any>;
  paramEntries: WorkflowParamEntry[];
  steps: WorkflowStepState[];
  status: WorkflowPlanStatus;
  errors: string[];
  message: string;
  progressText: string;
  abortRequested: boolean;
}

export interface AssistantTurn {
  key: string;
  question: string;
  answer: string;
  statusText: string;
  status: 'streaming' | 'ok' | 'error' | 'interrupted';
  conversationId?: number;
  scene?: string;
  workflow?: any;
  plan?: WorkflowPlan;
  dataResult?: any;
  dataView?: 'chart' | 'table';
  chartTypeOverride?: string;
  uiActions?: Array<Record<string, any>>;
  actionNotice?: string;
  errors?: Array<{ code: string; message: string }>;
  errorMsg?: string;
  durationMs?: number;
  createdAt?: string;
}

function nowLabel(): string {
  const d = new Date();
  const pad = (n: number) => String(n).padStart(2, '0');
  return `${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

function emptyTurn(key: string, question: string): AssistantTurn {
  return {
    key,
    question,
    answer: '',
    statusText: '',
    status: 'streaming',
    errors: [],
    uiActions: [],
    createdAt: nowLabel(),
  };
}

function csvCell(value: any): string {
  const text = value === null || value === undefined ? '' : String(value);
  return /[",\n]/.test(text) ? `"${text.replace(/"/g, '""')}"` : text;
}

function exportResultCsv(result: any): void {
  const cols: Array<{ name: string; label: string }> = result.columns || [];
  const rows: any[][] = result.rows || [];
  const lines = [
    cols.map((col) => csvCell(col.label || col.name)).join(','),
    ...rows.map((row) => row.map((cell) => csvCell(cell)).join(',')),
  ];
  const blob = new Blob([`\ufeff${lines.join('\n')}`], { type: 'text/csv;charset=utf-8' });
  const url = URL.createObjectURL(blob);
  const anchor = document.createElement('a');
  anchor.href = url;
  anchor.download = `${result.title || 'result'}.csv`;
  anchor.click();
  URL.revokeObjectURL(url);
}

function safeSnapshot(snapshot: any): Record<string, unknown> | undefined {
  if (!snapshot || typeof snapshot !== 'object' || Array.isArray(snapshot)) {
    return undefined;
  }
  try {
    const clone = JSON.parse(JSON.stringify(snapshot));
    if (!clone || typeof clone !== 'object' || Array.isArray(clone)) {
      return undefined;
    }
    return JSON.stringify(clone).length <= 6000 ? clone : undefined;
  } catch {
    return undefined;
  }
}

function uniqueMessages(list: Array<string | undefined>): string[] {
  const out: string[] = [];
  for (const item of list) {
    if (item && item.trim() && !out.includes(item.trim())) {
      out.push(item.trim());
    }
  }
  return out;
}

export const useAssistantStore = defineStore('assistant', () => {
  const auth = useAuthStore();
  const access = useAccessStore();

  const open = ref(false);
  const turns = ref<AssistantTurn[]>([]);
  const input = ref('');
  const streaming = ref(false);
  const activeConversationId = ref(0);
  const recommend = ref<RecommendQuestion[]>([]);
  const gatewayMode = ref<'demo' | 'lab' | ''>('');
  const scrollTick = ref(0);
  const recommendLoading = ref(false);

  let controller: AbortController | null = null;
  let turnSeq = 0;

  const canUseAssistant = computed(() => auth.can('assistant:view'));
  const runningPlanCount = computed(
    () => turns.value.filter((turn) => turn.plan?.status === 'running').length,
  );

  function authorizedMenuPaths(): Set<string> {
    const paths = new Set<string>();
    const walk = (nodes: any[]) => {
      for (const node of nodes || []) {
        if (node?.type === 'menu' && typeof node.path === 'string') {
          paths.add(node.path);
        }
        if (Array.isArray(node?.children)) {
          walk(node.children);
        }
      }
    };
    walk(access.menus);
    return paths;
  }

  function buildClientContext(): AssistantStreamPayload['context'] | undefined {
    const route = router.currentRoute.value;
    const ctx: NonNullable<AssistantStreamPayload['context']> = {};
    if (route.path) {
      ctx.current_path = route.path;
    }
    if (route.meta?.title) {
      ctx.current_title = String(route.meta.title);
    }
    const mod = resolveModuleByRoute(route.path) as any;
    if (mod) {
      const runtime = getModuleRuntime(mod.module) as any;
      if (runtime && typeof runtime.getContext === 'function') {
        try {
          const snapshot = safeSnapshot(runtime.getContext());
          if (snapshot && Object.keys(snapshot).length) {
            ctx.page_context = { [mod.module]: snapshot };
          }
        } catch {
          // A broken page snapshot must never block sending a question.
        }
      }
    }
    return Object.keys(ctx).length ? ctx : undefined;
  }

  function buildWorkflowPlan(selection: any): WorkflowPlan | undefined {
    if (!selection || typeof selection !== 'object' || selection.unsupported || selection.needs_input) {
      return undefined;
    }
    const workflowId = String(selection.workflow_id || '').trim();
    const found = workflowId ? (resolveWorkflow(workflowId) as any) : undefined;
    if (!found) {
      return {
        workflowId: workflowId || '(空)',
        module: '',
        moduleTitle: '',
        name: workflowId || '未知工作流',
        description: '',
        crud: '',
        confirmNeeded: false,
        params: {},
        paramEntries: [],
        steps: [],
        status: 'blocked',
        errors: [`前端未注册工作流「${workflowId || '（空）'}」，请刷新页面后重试`],
        message: '',
        progressText: '',
        abortRequested: false,
      };
    }
    const mod = found.module;
    const workflow = found.workflow;
    const errors: string[] = [];
    const menuPaths = authorizedMenuPaths();
    if (!menuPaths.has(mod.routePath)) {
      errors.push(`当前账号无权访问页面 ${mod.routePath}`);
    }
    if (mod.permission && !auth.can(mod.permission)) {
      errors.push(`当前账号缺少页面权限（${mod.permission}）`);
    }
    const incoming: Record<string, any> = {
      ...(selection.params && typeof selection.params === 'object' ? selection.params : {}),
    };
    if (Array.isArray(selection.cleared_params)) {
      for (const key of selection.cleared_params) {
        if (typeof key === 'string' && key) {
          incoming[key] = '';
        }
      }
    }
    const validation = validateWorkflowParams(workflow, incoming);
    const normalizedParams = validation.params as Record<string, any>;
    errors.push(...validation.errors);

    const confirmNeeded = workflow.crud !== 'query';
    if (confirmNeeded) {
      if (!workflow.permission) {
        errors.push('工作流缺少操作权限声明，已阻止执行');
      } else if (!auth.can(String(workflow.permission))) {
        errors.push(`当前账号缺少操作权限（${workflow.permission}）`);
      }
    }

    const schema = (workflow.params_schema || {}) as Record<string, any>;
    const paramEntries: WorkflowParamEntry[] = Object.entries(schema).flatMap(([key, def]: [string, any]) => {
      if (!(key in normalizedParams)) {
        return [];
      }
      const value = normalizedParams[key];
      return [
        {
          key,
          label: def?.description || key,
          value: Array.isArray(value) ? value.join(',') : String(value),
          cleared: value === '',
        },
      ];
    });
    const steps: WorkflowStepState[] = (workflow.steps || []).map((step: any, index: number) => {
      const resolved = resolveStep(step, normalizedParams) || step;
      return {
        index,
        totalSteps: workflow.steps.length,
        type: resolved.type,
        description: resolved.description || resolved.type,
        params: resolved.params || {},
        status: 'pending',
      };
    });
    const status: WorkflowPlanStatus = errors.length
      ? 'blocked'
      : confirmNeeded
        ? 'pending_confirm'
        : 'ready';
    return {
      workflowId: workflow.id,
      module: mod.module,
      moduleTitle: mod.title,
      name: workflow.name,
      description: workflow.description,
      crud: workflow.crud,
      confirmNeeded,
      params: normalizedParams,
      paramEntries,
      steps,
      status,
      errors,
      message: '',
      progressText: '',
      abortRequested: false,
    };
  }

  function applyUiAction(turn: AssistantTurn, action: Record<string, any>): void {
    let target = turn.dataResult ? turn : undefined;
    if (!target) {
      for (let i = turns.value.length - 1; i >= 0; i -= 1) {
        const candidate = turns.value[i];
        if (candidate !== turn && candidate.dataResult) {
          target = candidate;
          break;
        }
      }
    }
    if (action.action === 'switch_view') {
      if (!target) {
        turn.actionNotice = '当前没有可切换视图的结果卡片';
        return;
      }
      if (action.chart_type) {
        target.chartTypeOverride = String(action.chart_type);
      }
      if (action.view === 'table') {
        target.dataView = 'table';
        turn.actionNotice = action.message || '已切换为表格视图';
      } else if (action.view === 'chart') {
        if (target.dataResult?.chart_spec) {
          target.dataView = 'chart';
          turn.actionNotice = action.message || `已切换为图表视图${action.chart_type ? `（${action.chart_type}）` : ''}`;
        } else {
          target.dataView = 'table';
          turn.actionNotice = '当前结果没有图表配置，保持表格视图';
        }
      } else {
        turn.actionNotice = action.message || '已切换结果视图';
      }
      return;
    }
    if (action.action === 'export_card') {
      if (!target) {
        turn.actionNotice = '当前没有可导出的问数结果';
        return;
      }
      if (action.format && action.format !== 'csv') {
        turn.actionNotice = `已收到导出指令（${action.format}），当前开源版仅支持 CSV 导出`;
        return;
      }
      try {
        exportResultCsv(target.dataResult);
        turn.actionNotice = action.message || 'CSV 已导出';
      } catch {
        turn.actionNotice = '导出失败，请重试';
      }
      return;
    }
    turn.actionNotice = action.message || `已执行动作：${action.action}`;
  }

  function handleFrame(turn: AssistantTurn, frame: AssistantFrame): void {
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
        break;
      }
      case 'workflow': {
        turn.workflow = frame.data;
        turn.scene = 'workflow';
        turn.plan = buildWorkflowPlan(frame.data);
        break;
      }
      case 'data_result': {
        turn.dataResult = frame.data;
        turn.scene = 'data_query';
        turn.dataView = frame.data?.chart_spec ? 'chart' : 'table';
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
    scrollTick.value += 1;
  }

  async function runWorkflowTurn(turn: AssistantTurn): Promise<void> {
    const plan = turn.plan;
    if (!plan || plan.status === 'running' || plan.status === 'blocked') {
      return;
    }
    if (!['ready', 'pending_confirm', 'error'].includes(plan.status)) {
      return;
    }
    const found = resolveWorkflow(plan.workflowId) as any;
    if (!found) {
      plan.status = 'blocked';
      plan.errors = [`前端未注册工作流「${plan.workflowId}」`];
      return;
    }
    if (!authorizedMenuPaths().has(found.module.routePath)) {
      plan.status = 'blocked';
      plan.errors = [`当前账号无权访问页面 ${found.module.routePath}`];
      return;
    }
    plan.status = 'running';
    plan.errors = [];
    plan.message = '';
    plan.progressText = '';
    plan.abortRequested = false;
    for (const step of plan.steps) {
      step.status = 'pending';
      step.result = undefined;
      step.error = undefined;
      step.message = undefined;
    }
    scrollTick.value += 1;
    try {
      const result = await executeWorkflow({
        router,
        workflow: { ...found.workflow, module: found.module.module },
        params: plan.params,
        isAuthorizedPath: (path: string) => authorizedMenuPaths().has(path),
        isAborted: () => plan.abortRequested,
        runtimeResolver: (moduleId: string) => getModuleRuntime(moduleId),
        onStep: (event: any) => {
          const target = plan.steps[event.index];
          if (target) {
            target.status = event.status;
            if (event.result !== undefined) target.result = event.result;
            if (event.message) target.message = event.message;
            if (event.error) target.error = event.error;
          }
          if (event.status === 'executing') {
            plan.progressText = `${event.index + 1}/${event.totalSteps} ${event.description}`;
          } else if (event.status === 'error') {
            plan.progressText = '';
            plan.errors = [event.error || '步骤执行失败'];
          }
          scrollTick.value += 1;
        },
      });
      if (result.success) {
        plan.status = 'success';
        for (const step of plan.steps) {
          if (step.status === 'pending') step.status = 'skipped';
        }
        plan.message = uniqueMessages(result.messages || []).join('；') || `已完成「${plan.name}」`;
      } else if (result.aborted) {
        plan.status = 'cancelled';
        for (const step of plan.steps) {
          if (step.status === 'pending' || step.status === 'executing') step.status = 'skipped';
        }
        plan.message = '已中止执行，未继续后续步骤';
      } else {
        plan.status = 'error';
        for (const step of plan.steps) {
          if (step.status === 'pending') step.status = 'skipped';
        }
        plan.errors = [result.error || '工作流执行失败'];
      }
    } catch (error: any) {
      plan.status = 'error';
      for (const step of plan.steps) {
        if (step.status === 'pending' || step.status === 'executing') step.status = 'skipped';
      }
      plan.errors = [error?.message || '工作流执行失败'];
    } finally {
      plan.progressText = '';
      scrollTick.value += 1;
    }
  }

  function confirmWorkflow(turn: AssistantTurn): void {
    if (!turn.plan || turn.plan.status !== 'pending_confirm') {
      return;
    }
    void runWorkflowTurn(turn);
  }

  function retryWorkflow(turn: AssistantTurn): void {
    if (!turn.plan || turn.plan.status !== 'error') {
      return;
    }
    void runWorkflowTurn(turn);
  }

  function cancelWorkflow(turn: AssistantTurn): void {
    const plan = turn.plan;
    if (!plan) {
      return;
    }
    if (plan.status === 'pending_confirm' || plan.status === 'ready') {
      plan.status = 'cancelled';
      plan.message = '已取消执行';
      scrollTick.value += 1;
    } else if (plan.status === 'running') {
      plan.abortRequested = true;
      plan.progressText = '正在中止…';
      scrollTick.value += 1;
    }
  }

  async function send(questionOverride?: string): Promise<void> {
    if (streaming.value) {
      return;
    }
    const question = String(questionOverride ?? input.value).trim();
    if (!question) {
      return;
    }
    if (question.length > 4000) {
      message.warning('问题过长（最多 4000 字）');
      return;
    }
    if (!auth.can('assistant:view')) {
      message.warning('当前账号未开通智能助手');
      return;
    }
    if (questionOverride === undefined) {
      input.value = '';
    }
    open.value = true;
    turns.value.push(emptyTurn(`t${++turnSeq}`, question));
    const turn = turns.value[turns.value.length - 1] as AssistantTurn;
    const startedAt = Date.now();
    const payload: AssistantStreamPayload = { question };
    if (activeConversationId.value > 0) {
      payload.conversation_id = activeConversationId.value;
    }
    const context = buildClientContext();
    if (context) {
      payload.context = context;
    }

    streaming.value = true;
    controller = new AbortController();
    let sawDone = false;
    scrollTick.value += 1;
    try {
      await streamAssistant(
        payload,
        (frame) => {
          if (frame.event === 'done') {
            sawDone = true;
          }
          handleFrame(turn, frame);
        },
        controller.signal,
      );
      if (turn.status === 'streaming') {
        if (turn.errors?.length) {
          turn.status = 'error';
        } else if (sawDone || turn.answer || turn.workflow || turn.dataResult || turn.uiActions?.length) {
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
      scrollTick.value += 1;
      if (turn.status === 'ok' && turn.plan?.status === 'ready' && !(turn.errors?.length)) {
        void runWorkflowTurn(turn);
      }
    }
  }

  function stopStream(): void {
    controller?.abort();
  }

  function newConversation(): void {
    if (streaming.value) {
      return;
    }
    for (const turn of turns.value) {
      if (turn.plan?.status === 'running') {
        turn.plan.abortRequested = true;
      }
    }
    activeConversationId.value = 0;
    turns.value = [];
    input.value = '';
  }

  async function loadRecommend(): Promise<void> {
    if (!auth.can('assistant:view')) {
      recommend.value = [];
      return;
    }
    recommendLoading.value = true;
    try {
      const res = await fetchRecommendQuestions();
      recommend.value = res.items || [];
    } catch {
      recommend.value = [];
    } finally {
      recommendLoading.value = false;
    }
  }

  async function loadGatewayMode(): Promise<void> {
    try {
      const res = await conversationApi.gatewayHealth();
      gatewayMode.value = res.mode === 'lab' ? 'lab' : 'demo';
    } catch {
      gatewayMode.value = '';
    }
  }

  async function initDock(): Promise<void> {
    listAllModules();
    if (!auth.can('assistant:view')) {
      return;
    }
    await Promise.all([loadRecommend(), loadGatewayMode()]);
  }

  function toggleOpen(): void {
    open.value = !open.value;
    if (open.value && !recommend.value.length) {
      void loadRecommend();
    }
  }

  function reset(): void {
    controller?.abort();
    controller = null;
    streaming.value = false;
    open.value = false;
    turns.value = [];
    input.value = '';
    activeConversationId.value = 0;
    recommend.value = [];
    gatewayMode.value = '';
  }

  return {
    open,
    turns,
    input,
    streaming,
    activeConversationId,
    recommend,
    recommendLoading,
    gatewayMode,
    scrollTick,
    canUseAssistant,
    runningPlanCount,
    send,
    stopStream,
    newConversation,
    confirmWorkflow,
    retryWorkflow,
    cancelWorkflow,
    toggleOpen,
    loadRecommend,
    loadGatewayMode,
    initDock,
    reset,
  };
});
