import { defineStore } from 'pinia';
import { ref } from 'vue';
import type { Component } from 'vue';
import type { RouteRecordRaw } from 'vue-router';

import { authApi, type MenuNode } from '@/api/auth';

const viewModules = import.meta.glob('/src/views/**/*.vue') as Record<
  string,
  () => Promise<{ default: Component }>
>;

export function resolveView(component: string) {
  const normalized = component.replace(/^\/+/, '').replace(/^views\//, '');
  const candidates = [`/src/views/${normalized}.vue`, `/src/views/${normalized}/index.vue`];
  for (const candidate of candidates) {
    if (viewModules[candidate]) {
      return viewModules[candidate];
    }
  }
  return undefined;
}

function flattenLeaves(menus: MenuNode[], out: MenuNode[] = []): MenuNode[] {
  for (const menu of menus) {
    if (menu.type === 'menu') {
      out.push(menu);
    }
    if (menu.children?.length) {
      flattenLeaves(menu.children, out);
    }
  }
  return out;
}

export const useAccessStore = defineStore('access', () => {
  const menus = ref<MenuNode[]>([]);
  const routes = ref<RouteRecordRaw[]>([]);
  const loaded = ref(false);
  const homePath = ref('/dashboard');

  async function loadAccess(): Promise<RouteRecordRaw[]> {
    const res = await authApi.menus();
    menus.value = res.menus || [];
    homePath.value = res.homePath || '/dashboard';
    const leaves = flattenLeaves(menus.value);
    const built: RouteRecordRaw[] = [];
    for (const leaf of leaves) {
      const loader = resolveView(leaf.component);
      if (!loader) {
        console.warn(`[access] view component not found: ${leaf.component}`);
        continue;
      }
      built.push({
        path: leaf.path,
        name: leaf.name,
        component: loader,
        meta: {
          title: leaf.title,
          icon: leaf.icon,
          permission: leaf.permissionCode,
          keepAlive: leaf.keepAlive,
        },
      });
    }
    routes.value = built;
    loaded.value = true;
    return built;
  }

  function reset() {
    menus.value = [];
    routes.value = [];
    loaded.value = false;
  }

  return { menus, routes, loaded, homePath, loadAccess, reset };
});
