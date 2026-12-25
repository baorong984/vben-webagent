import assert from 'node:assert/strict';
import test from 'node:test';

import { listAllModules, resolveWorkflow } from '../src/agent/catalog.js';
import {
  executeWorkflow,
  resolveStep,
  resolveTemplate,
  validateWorkflowParams,
} from '../src/agent/workflowExecutor.js';

function makeRouter() {
  const currentRoute = { value: { path: '/' } };
  const pushes = [];
  return {
    currentRoute,
    pushes,
    async push(path) {
      pushes.push(path);
      currentRoute.value = { path };
    },
  };
}

test('resolveTemplate preserves whole-value types and omits missing optional keys', () => {
  assert.equal(resolveTemplate('{{amount}}', { amount: 120 }), 120);
  assert.deepEqual(resolveTemplate('{{tags}}', { tags: ['a', 'b'] }), ['a', 'b']);
  assert.equal(resolveTemplate('{{missing}}', {}), undefined);
  assert.equal(resolveTemplate('customer-edit-{{name}}', { name: '华东客户' }), 'customer-edit-华东客户');
  const step = resolveStep(
    { type: 'form_fill', params: { form: 'f', field: 'region', value: '{{region}}' } },
    {},
  );
  assert.deepEqual(step.params, { form: 'f', field: 'region' });
});

test('validateWorkflowParams enforces required, enum, type and drops unknown keys', () => {
  const workflow = {
    params_schema: {
      name: { type: 'string', description: '名称', required: true },
      amount: { type: 'number', description: '金额', required: false },
      status: { type: 'string', description: '状态', required: false, enum: ['open', 'closed'] },
      keyword: { type: 'string', description: '关键字', required: false },
    },
  };
  const bad = validateWorkflowParams(workflow, { status: 'unknown', amount: 'abc', extra: 'x' });
  assert.equal(bad.valid, false);
  assert.ok(bad.errors.some((item) => item.includes('缺少必填参数')));
  assert.ok(bad.errors.some((item) => item.includes('不在可选值范围内')));
  assert.ok(bad.errors.some((item) => item.includes('必须是数字')));
  assert.equal(bad.params.extra, undefined);

  const good = validateWorkflowParams(workflow, {
    name: ' 新客户 ',
    amount: '99.5',
    status: 'open',
    keyword: '',
    extra: 'drop',
  });
  assert.equal(good.valid, true);
  assert.deepEqual(good.params, { name: '新客户', amount: 99.5, status: 'open', keyword: '' });
});

test('executeWorkflow runs navigate, runtime steps, skips missing optional fields and collects messages', async () => {
  const router = makeRouter();
  const seen = [];
  const runtime = {
    async runStep(step, ctx) {
      seen.push({ type: step.type, params: step.params, workflowId: ctx.workflow.id });
      if (step.type === 'click') {
        return { handled: true, result: { clicked: step.params.selector } };
      }
      if (step.type === 'confirm') {
        return { handled: true, message: '已新增客户「测试客户」' };
      }
      if (step.type === 'form_fill') {
        return { handled: true };
      }
      return false;
    },
  };
  const workflow = {
    id: 'customers__create',
    module: 'customers',
    crud: 'create',
    params_schema: {
      name: { type: 'string', description: '客户名称', required: true },
      region: { type: 'string', description: '区域', required: false },
    },
    steps: [
      { type: 'navigate', params: { path: '/customers' }, description: '跳转到客户管理' },
      { type: 'click', params: { selector: 'customer-create' }, description: '点击新增' },
      {
        type: 'form_fill',
        params: { form: 'customer-form', field: 'name', value: '{{name}}' },
        description: '填写名称',
      },
      {
        type: 'form_fill',
        params: { form: 'customer-form', field: 'region', value: '{{region}}' },
        description: '选择区域',
      },
      { type: 'confirm', params: { selector: 'customer-save' }, description: '保存' },
    ],
  };
  const events = [];
  const result = await executeWorkflow({
    router,
    workflow,
    params: { name: '测试客户' },
    runtimeResolver: () => runtime,
    onStep: (event) => events.push(event),
    stepGapMs: 0,
    navigateSettleMs: 0,
  });
  assert.equal(result.success, true);
  assert.equal(result.completedSteps, 4);
  assert.deepEqual(result.messages, ['已新增客户「测试客户」']);
  assert.deepEqual(router.pushes, ['/customers']);
  assert.deepEqual(
    seen.map((item) => item.type),
    ['click', 'form_fill', 'confirm'],
  );
  assert.equal(events.some((event) => event.status === 'skipped' && event.index === 3), true);
});

test('executeWorkflow blocks unauthorized navigation and surfaces step errors', async () => {
  const router = makeRouter();
  const workflow = {
    id: 'denied',
    module: 'system-users',
    steps: [{ type: 'navigate', params: { path: '/system/users' }, description: '跳转' }],
  };
  const blocked = await executeWorkflow({
    router,
    workflow,
    isAuthorizedPath: () => false,
    stepGapMs: 0,
    navigateSettleMs: 0,
  });
  assert.equal(blocked.success, false);
  assert.match(blocked.error, /无权访问/);
  assert.deepEqual(router.pushes, []);

  const failing = {
    id: 'failing',
    module: 'customers',
    steps: [
      { type: 'navigate', params: { path: '/customers' }, description: '跳转' },
      { type: 'click', params: { selector: 'customer-create' }, description: '点击新增' },
      { type: 'confirm', params: { selector: 'customer-save' }, description: '保存' },
    ],
  };
  const runtime = {
    async runStep(step) {
      if (step.type === 'confirm') {
        throw new Error('客户名称已存在');
      }
      return { handled: true };
    },
  };
  const failed = await executeWorkflow({
    router,
    workflow: failing,
    runtimeResolver: () => runtime,
    isAuthorizedPath: () => true,
    stepGapMs: 0,
    navigateSettleMs: 0,
  });
  assert.equal(failed.success, false);
  assert.equal(failed.completedSteps, 2);
  assert.equal(failed.failedStepIndex, 2);
  assert.equal(failed.error, '客户名称已存在');
});

test('executeWorkflow falls back to DOM executor and honors abort', async () => {
  const router = makeRouter();
  const domCalls = [];
  const workflow = {
    id: 'open_customers',
    module: 'customers',
    steps: [
      { type: 'navigate', params: { path: '/customers' }, description: '跳转' },
      { type: 'click', params: { selector: 'customer-create' }, description: '点击新增' },
    ],
  };
  const ok = await executeWorkflow({
    router,
    workflow,
    isAuthorizedPath: () => true,
    runtimeResolver: () => ({ runStep: async () => false }),
    domExecutor: async (step) => {
      domCalls.push(step.params);
      return { handled: true };
    },
    stepGapMs: 0,
    navigateSettleMs: 0,
  });
  assert.equal(ok.success, true);
  assert.deepEqual(domCalls, [{ selector: 'customer-create' }]);

  const aborted = await executeWorkflow({
    router,
    workflow,
    isAuthorizedPath: () => true,
    isAborted: () => true,
    stepGapMs: 0,
    navigateSettleMs: 0,
  });
  assert.equal(aborted.success, false);
  assert.equal(aborted.aborted, true);
  assert.equal(aborted.completedSteps, 0);
});

test('all registered write workflows declare execution permissions and all placeholders exist in schema', () => {
  const modules = listAllModules();
  assert.equal(modules.length, 16);
  let workflowCount = 0;
  for (const mod of modules) {
    for (const wf of mod.workflows || []) {
      workflowCount += 1;
      if (wf.crud !== 'query') {
        assert.ok(wf.permission, `${wf.id} 缺少 permission`);
      }
      const schemaKeys = new Set(Object.keys(wf.params_schema || {}));
      for (const step of wf.steps || []) {
        assert.ok(step.description, `${wf.id} 步骤缺少 description`);
        const text = JSON.stringify(step.params || {});
        for (const match of text.matchAll(/\{\{([A-Za-z_][A-Za-z0-9_]*)\}\}/g)) {
          assert.ok(schemaKeys.has(match[1]), `${wf.id} 使用了未声明参数 ${match[1]}`);
        }
      }
    }
  }
  assert.equal(workflowCount, 64);
  const found = resolveWorkflow('tickets__create');
  assert.equal(found?.module.module, 'tickets');
  assert.equal(found?.workflow.permission, 'biz:ticket:manage');
});
