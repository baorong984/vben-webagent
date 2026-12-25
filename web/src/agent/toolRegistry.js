// 前端动作注册表（参考 LAI toolRegistry 思路，独立实现）：
// 页面挂载时通过 registerModule(moduleDescriptor) 声明模块描述，通过 registerModuleRuntime
// 注册当前页面的状态快照与步骤执行器；工作流执行器与前端 KB 生成器都以这里注册的描述为准。

const registry = new Map();
const runtimes = new Map();

/** @param {any} mod */
export function registerModule(mod) {
  if (!mod || typeof mod !== 'object' || !mod.module) {
    return;
  }
  registry.set(mod.module, mod);
}

export function getRegisteredModules() {
  return Array.from(registry.values());
}

export function getModule(moduleId) {
  return registry.get(moduleId);
}

export function getModuleActions(moduleId) {
  const mod = registry.get(moduleId);
  return mod && Array.isArray(mod.actions) ? mod.actions : [];
}

export function findAction(moduleId, actionName) {
  return getModuleActions(moduleId).find((item) => item.name === actionName);
}

export function getRegisteredWorkflows() {
  return getRegisteredModules().flatMap((mod) =>
    (mod.workflows || []).map((workflow) => ({ module: mod.module, workflow })),
  );
}

export function findWorkflow(workflowId) {
  for (const mod of registry.values()) {
    for (const workflow of mod.workflows || []) {
      if (workflow.id === workflowId) {
        return { module: mod, workflow };
      }
    }
  }
  return undefined;
}

export function findModuleByRoute(routePath) {
  const normalized = String(routePath || '').split('?')[0].replace(/\/+$/, '') || '/';
  for (const mod of registry.values()) {
    if (mod.routePath === normalized) {
      return mod;
    }
  }
  return undefined;
}

/**
 * Register the active page runtime. Runtime contract:
 *   { getContext?: () => Record<string, unknown>, runStep?: (step, ctx) => Promise<object | false | undefined> }
 * runStep returns a result object when handled; false/undefined lets the DOM fallback run.
 */
export function registerModuleRuntime(moduleId, runtime) {
  if (!moduleId || !runtime || typeof runtime !== 'object') {
    return;
  }
  runtimes.set(moduleId, runtime);
}

export function unregisterModuleRuntime(moduleId, runtime) {
  if (runtime && runtimes.get(moduleId) !== runtime) {
    return;
  }
  runtimes.delete(moduleId);
}

export function getModuleRuntime(moduleId) {
  return runtimes.get(moduleId);
}

export function resetRegistry() {
  registry.clear();
  runtimes.clear();
}
