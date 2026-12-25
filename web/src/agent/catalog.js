// 全量模块目录：描述文件是纯数据、无页面依赖，提前注册后工作流执行器可解析任意已授权工作流。
import { modules } from './registry.js';
import {
  findModuleByRoute,
  findWorkflow,
  getModule,
  getRegisteredModules,
  registerModule,
} from './toolRegistry.js';

let ensured = false;

export function ensureAllModulesRegistered() {
  if (ensured) {
    return;
  }
  for (const mod of modules) {
    registerModule(mod);
  }
  ensured = true;
}

export function resolveWorkflow(workflowId) {
  ensureAllModulesRegistered();
  return findWorkflow(workflowId);
}

export function resolveModule(moduleId) {
  ensureAllModulesRegistered();
  return getModule(moduleId);
}

export function resolveModuleByRoute(routePath) {
  ensureAllModulesRegistered();
  return findModuleByRoute(routePath);
}

export function listAllModules() {
  ensureAllModulesRegistered();
  return getRegisteredModules();
}
