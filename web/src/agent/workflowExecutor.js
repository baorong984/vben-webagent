// 前端工作流执行器（独立实现）：按注册表工作流步骤驱动页面运行时，未命中的步骤回退到 DOM 操作。
// 不信任模型返回的路径或步骤：工作流步骤永远取自本地代码注册表，导航仅允许当前账号已授权的路由。

const WHOLE_PLACEHOLDER_RE = /^\{\{(?:params\.)?([A-Za-z_][A-Za-z0-9_]*)\}\}$/;
const INLINE_PLACEHOLDER_RE = /\{\{(?:params\.)?([A-Za-z_][A-Za-z0-9_]*)\}\}/g;

function wait(ms) {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

export function resolveTemplate(node, params) {
  if (Array.isArray(node)) {
    return node.map((item) => resolveTemplate(item, params)).filter((item) => item !== undefined);
  }
  if (node && typeof node === 'object') {
    const out = {};
    for (const [key, value] of Object.entries(node)) {
      const resolved = resolveTemplate(value, params);
      if (resolved !== undefined) {
        out[key] = resolved;
      }
    }
    return out;
  }
  if (typeof node !== 'string') {
    return node;
  }
  const whole = node.match(WHOLE_PLACEHOLDER_RE);
  if (whole) {
    const value = params[whole[1]];
    return value === undefined || value === null ? undefined : value;
  }
  return node.replace(INLINE_PLACEHOLDER_RE, (_match, key) => {
    const value = params[key];
    if (value === undefined || value === null) {
      return '';
    }
    return Array.isArray(value) ? value.join(',') : String(value);
  });
}

export function resolveStep(step, params) {
  return resolveTemplate(step, params);
}

/**
 * Validate and normalize model-extracted params against the workflow's local params_schema.
 * Unknown keys are dropped (defense in depth; the lab side already whitelists them).
 */
export function validateWorkflowParams(workflow, rawParams) {
  const schema = (workflow && workflow.params_schema) || {};
  const source = rawParams && typeof rawParams === 'object' && !Array.isArray(rawParams) ? rawParams : {};
  const params = {};
  const errors = [];
  const missing = [];
  const keys = Object.keys(schema);
  if (!keys.length) {
    return { valid: true, params, errors, missing };
  }
  for (const key of keys) {
    const def = schema[key] || {};
    const raw = source[key];
    const absent = raw === undefined || raw === null;
    const emptyString = raw === '';
    if (absent || emptyString) {
      if (def.required === true) {
        missing.push(key);
      } else if (emptyString && (def.type === undefined || def.type === 'string')) {
        // cleared_params: keep explicit empty value so filter steps can reset the field.
        params[key] = '';
      }
      continue;
    }
    let value;
    if (def.type === 'number') {
      value = typeof raw === 'number' ? raw : Number(String(raw).trim());
      if (!Number.isFinite(value)) {
        errors.push(`参数 ${key} 必须是数字`);
        continue;
      }
    } else if (def.type === 'boolean') {
      if (typeof raw === 'boolean') {
        value = raw;
      } else {
        const text = String(raw).trim().toLowerCase();
        value = text === 'true' || text === '1' || text === '是';
      }
    } else {
      value = typeof raw === 'string' ? raw.trim() : String(raw);
    }
    if (Array.isArray(def.enum) && def.enum.length) {
      const allowed = def.enum.map((item) => String(item));
      if (!allowed.includes(String(value))) {
        errors.push(`参数 ${key} 不在可选值范围内（${allowed.join(' / ')}）`);
        continue;
      }
    }
    if (def.format === 'date' && typeof value === 'string' && !/^\d{4}-\d{2}-\d{2}$/.test(value)) {
      errors.push(`参数 ${key} 必须为 YYYY-MM-DD 日期`);
      continue;
    }
    params[key] = value;
  }
  if (missing.length) {
    errors.push(`缺少必填参数：${missing.join('、')}`);
  }
  return { valid: errors.length === 0, params, errors, missing };
}

// ── DOM fallback (only used when a page runtime does not handle a step) ──────────────

function findElement(selector) {
  if (!selector || typeof document === 'undefined') {
    return null;
  }
  const escaped = String(selector).replace(/"/g, '\\"');
  const direct =
    document.getElementById(selector) ||
    document.querySelector(`[data-agent="${escaped}"]`);
  if (direct) {
    return direct;
  }
  // Dynamic ids such as assistant-raw-frames-t1 are addressed by their registered prefix.
  return document.querySelector(`[id^="${escaped}-"]`);
}

async function waitForElement(selector, timeoutMs = 3000) {
  const deadline = Date.now() + timeoutMs;
  for (;;) {
    const el = findElement(selector);
    if (el) {
      return el;
    }
    if (Date.now() >= deadline) {
      throw new Error(`未找到页面元素：${selector}`);
    }
    await wait(50);
  }
}

function isDisabled(el) {
  return Boolean(el.disabled) || el.getAttribute('aria-disabled') === 'true' || el.classList.contains('ant-btn-disabled');
}

async function domClickStep(step, timeoutMs) {
  const params = step.params || {};
  if (params.selector) {
    const el = await waitForElement(params.selector, timeoutMs);
    if (isDisabled(el)) {
      throw new Error(`页面元素不可点击：${params.selector}`);
    }
    el.scrollIntoView({ block: 'center' });
    el.click();
    await wait(120);
    return { handled: true, result: { clicked: params.selector } };
  }
  if (params.text) {
    const deadline = Date.now() + timeoutMs;
    for (;;) {
      const candidates = Array.from(document.querySelectorAll('.ant-tabs-tab, [role="tab"], button'));
      const target = candidates.find((el) => (el.textContent || '').trim().includes(params.text));
      if (target) {
        target.click();
        await wait(160);
        return { handled: true, result: { clickedText: params.text } };
      }
      if (Date.now() >= deadline) {
        throw new Error(`未找到可点击的页签或按钮：${params.text}`);
      }
      await wait(50);
    }
  }
  throw new Error('click 步骤缺少 selector 或 text 参数');
}

async function domConfirmStep(step, timeoutMs) {
  const params = step.params || {};
  const el = await waitForElement(params.selector, timeoutMs);
  if (isDisabled(el)) {
    throw new Error(`页面按钮不可用：${params.selector}`);
  }
  el.click();
  // Delete flows use Modal.confirm; wait briefly for the confirm dialog and accept it.
  const deadline = Date.now() + 900;
  for (;;) {
    const dialog = Array.from(document.querySelectorAll('.ant-modal-confirm')).find(
      (node) => node.getClientRects().length > 0,
    );
    if (dialog) {
      const button =
        dialog.querySelector('.ant-modal-confirm-btns .ant-btn-dangerous') ||
        dialog.querySelector('.ant-modal-confirm-btns .ant-btn-primary');
      if (button) {
        button.click();
        await wait(200);
        return { handled: true, result: { confirmed: params.selector } };
      }
    }
    if (Date.now() >= deadline) {
      break;
    }
    await wait(60);
  }
  await wait(120);
  return { handled: true, result: { clicked: params.selector } };
}

async function domFormFillStep(step) {
  const params = step.params || {};
  const formEl = params.form ? findElement(params.form) : document;
  if (!formEl) {
    throw new Error(`未找到表单容器：${params.form}`);
  }
  const field = String(params.field || '');
  const byId = params.form && document.getElementById(`${params.form}-${field}`);
  const byName = formEl.querySelector(`[name="${field.replace(/"/g, '\\"')}"]`);
  const input = byId || byName || formEl.querySelector('input:not([type="hidden"]), textarea');
  if (!input) {
    throw new Error(`未找到表单项：${params.form || ''}.${field}`);
  }
  const proto = input.tagName === 'TEXTAREA' ? HTMLTextAreaElement.prototype : HTMLInputElement.prototype;
  const setter = Object.getOwnPropertyDescriptor(proto, 'value')?.set;
  const value = params.value === undefined || params.value === null ? '' : String(params.value);
  if (setter) {
    setter.call(input, value);
  } else {
    input.value = value;
  }
  input.dispatchEvent(new Event('input', { bubbles: true }));
  input.dispatchEvent(new Event('change', { bubbles: true }));
  await wait(60);
  return { handled: true, result: { filled: `${params.form || ''}.${field}` } };
}

async function defaultDomExecute(step, timeoutMs) {
  if (step.type === 'click') {
    return domClickStep(step, timeoutMs);
  }
  if (step.type === 'confirm') {
    return domConfirmStep(step, timeoutMs);
  }
  if (step.type === 'form_fill') {
    return domFormFillStep(step);
  }
  throw new Error(`不支持的步骤类型：${step.type}`);
}

function emitStep(onStep, event) {
  if (typeof onStep !== 'function') {
    return;
  }
  try {
    onStep(event);
  } catch {
    // UI callbacks must never break workflow execution.
  }
}

/**
 * Execute a locally registered workflow definition.
 * @param {object} options
 * @param {any} options.router vue-router instance (needs push)
 * @param {any} options.workflow local workflow descriptor
 * @param {any} [options.runtime] explicit page runtime (otherwise runtimeResolver is polled)
 * @param {(moduleId: string) => any} [options.runtimeResolver]
 * @param {(path: string) => boolean} [options.isAuthorizedPath]
 * @param {() => boolean} [options.isAborted]
 * @param {(event: object) => void} [options.onStep]
 * @param {object} [options.params] validated workflow params
 */
export async function executeWorkflow(options) {
  const {
    router,
    workflow,
    params = {},
    isAborted = () => false,
    isAuthorizedPath,
    onStep,
    runtimeResolver,
    stepGapMs = 160,
    navigateSettleMs = 200,
    waitRuntimeMs = 4000,
    elementTimeoutMs = 3000,
    domExecutor,
    waitImpl = wait,
  } = options || {};
  let runtime = options?.runtime;
  const steps = Array.isArray(workflow?.steps) ? workflow.steps : [];
  const totalSteps = steps.length;
  const moduleId = String(workflow?.module || options?.module || '');
  const runDom = domExecutor || defaultDomExecute;

  if (!totalSteps) {
    return { success: false, completedSteps: 0, totalSteps: 0, error: '工作流没有可执行步骤' };
  }

  const pollRuntime = async () => {
    if (typeof runtimeResolver !== 'function' || !moduleId) {
      return runtime;
    }
    const deadline = Date.now() + waitRuntimeMs;
    for (;;) {
      const found = runtimeResolver(moduleId);
      if (found) {
        return found;
      }
      if (Date.now() >= deadline) {
        return runtime;
      }
      await waitImpl(50);
    }
  };

  let completed = 0;
  const messages = [];
  for (let index = 0; index < steps.length; index += 1) {
    const sourceStep = steps[index];
    const resolvedStep = resolveStep(sourceStep, params);
    const stepParams = resolvedStep.params || {};
    const baseEvent = {
      index,
      totalSteps,
      type: resolvedStep.type,
      description: resolvedStep.description || resolvedStep.type,
      params: stepParams,
    };

    if (isAborted()) {
      emitStep(onStep, { ...baseEvent, status: 'cancelled', error: '已中止执行' });
      return { success: false, aborted: true, completedSteps: completed, totalSteps, failedStepIndex: index };
    }

    emitStep(onStep, { ...baseEvent, status: 'executing' });
    try {
      // Optional form fields use {{param}} placeholders; when the user did not supply the
      // parameter the resolved params omit `value`, so the step must be skipped instead of
      // clearing the existing form value.
      const sourceParams = sourceStep.params || {};
      if (resolvedStep.type === 'form_fill' && 'value' in sourceParams && !('value' in stepParams)) {
        emitStep(onStep, { ...baseEvent, status: 'skipped', message: '未提供该参数，已跳过' });
        if (index < steps.length - 1 && stepGapMs > 0) {
          await waitImpl(stepGapMs);
        }
        continue;
      }
      let outcome;
      if (resolvedStep.type === 'navigate') {
        const path = stepParams.path;
        if (typeof path !== 'string' || !path.startsWith('/')) {
          throw new Error('导航步骤缺少合法路径');
        }
        if (typeof isAuthorizedPath === 'function' && !isAuthorizedPath(path)) {
          throw new Error(`当前账号无权访问页面：${path}`);
        }
        if (router && typeof router.push === 'function' && router.currentRoute?.value?.path !== path) {
          await router.push(path);
        }
        if (navigateSettleMs > 0) {
          await waitImpl(navigateSettleMs);
        }
        runtime = await pollRuntime();
        outcome = { handled: true, result: { path } };
      } else {
        if (!runtime && typeof runtimeResolver === 'function') {
          runtime = await pollRuntime();
        }
        if (runtime && typeof runtime.runStep === 'function') {
          const runtimeOutcome = await runtime.runStep(resolvedStep, { params, workflow });
          if (runtimeOutcome !== false && runtimeOutcome !== undefined && runtimeOutcome !== null) {
            outcome = runtimeOutcome === true ? { handled: true } : runtimeOutcome;
          }
        }
        if (!outcome) {
          outcome = await runDom(resolvedStep, elementTimeoutMs);
        }
      }

      if (outcome && typeof outcome === 'object' && outcome.success === false) {
        throw new Error(outcome.message || '页面动作未完成');
      }
      const result = outcome && typeof outcome === 'object' ? outcome.result ?? outcome : {};
      const message = outcome && typeof outcome === 'object' && typeof outcome.message === 'string'
        ? outcome.message
        : '';
      completed += 1;
      if (message) {
        messages.push(message);
      }
      emitStep(onStep, { ...baseEvent, status: 'success', result, message });
      if (isAborted()) {
        return { success: false, aborted: true, completedSteps: completed, totalSteps };
      }
      if (index < steps.length - 1 && stepGapMs > 0) {
        await waitImpl(stepGapMs);
      }
    } catch (error) {
      const text = error instanceof Error ? error.message : String(error);
      emitStep(onStep, { ...baseEvent, status: 'error', error: text });
      return {
        success: false,
        completedSteps: completed,
        totalSteps,
        failedStepIndex: index,
        failedStep: resolvedStep,
        error: text,
      };
    }
  }

  return { success: true, completedSteps: completed, totalSteps, messages };
}
