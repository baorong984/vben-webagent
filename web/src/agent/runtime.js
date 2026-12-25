// 页面运行时注册辅助：页面 setup 时注册，卸载时按引用身份注销，避免旧页面闭包被后续流程复用。
import { onUnmounted } from 'vue';

import { registerModuleRuntime, unregisterModuleRuntime } from './toolRegistry.js';

export function useAgentRuntime(moduleId, runtime) {
  registerModuleRuntime(moduleId, runtime);
  onUnmounted(() => {
    unregisterModuleRuntime(moduleId, runtime);
  });
  return runtime;
}

/** Extract the dynamic suffix of a selector such as "item-edit-{{name}}" after placeholder expansion. */
export function selectorSuffix(selector, prefix) {
  if (typeof selector !== 'string' || !selector.startsWith(prefix)) {
    return null;
  }
  const suffix = selector.slice(prefix.length);
  return suffix || null;
}

export function sleep(ms) {
  return new Promise((resolve) => setTimeout(resolve, ms));
}
