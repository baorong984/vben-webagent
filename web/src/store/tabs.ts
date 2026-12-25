import { defineStore } from 'pinia';
import { ref } from 'vue';

export interface TabItem {
  path: string;
  title: string;
}

export const useTabsStore = defineStore('tabs', () => {
  const tabs = ref<TabItem[]>([]);

  function add(tab: TabItem) {
    if (!tab.path || tab.path === '/login' || tab.path === '/404') {
      return;
    }
    if (!tabs.value.some((t) => t.path === tab.path)) {
      tabs.value.push(tab);
    }
  }

  function remove(path: string) {
    tabs.value = tabs.value.filter((t) => t.path !== path);
  }

  function reset() {
    tabs.value = [];
  }

  return { tabs, add, remove, reset };
});
