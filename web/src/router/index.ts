import type { Router, RouteRecordRaw } from 'vue-router';
import { createRouter, createWebHistory } from 'vue-router';

import { useAccessStore } from '@/store/access';
import { useAuthStore } from '@/store/auth';
import { useTabsStore } from '@/store/tabs';

const coreRoutes: RouteRecordRaw[] = [
  {
    path: '/login',
    name: 'Login',
    component: () => import('@/views/login/index.vue'),
    meta: { title: '登录' },
  },
  {
    path: '/',
    name: 'Root',
    component: () => import('@/layouts/MainLayout.vue'),
    redirect: '/dashboard',
    children: [],
  },
  {
    path: '/404',
    name: 'NotFound',
    component: () => import('@/views/error/404.vue'),
    meta: { title: '页面不存在' },
  },
  {
    // Catch-all renders the 404 view instead of redirecting, so the access guard
    // still sees the original path and can load dynamic routes before retrying.
    path: '/:pathMatch(.*)*',
    name: 'Fallback',
    component: () => import('@/views/error/404.vue'),
    meta: { title: '页面不存在' },
  },
];

export const router = createRouter({
  history: createWebHistory(),
  routes: coreRoutes,
  scrollBehavior: () => ({ left: 0, top: 0 }),
});

router.beforeEach(async (to) => {
  document.title = to.meta?.title ? `${String(to.meta.title)} - WebAgent Console` : 'WebAgent Console';
  const auth = useAuthStore();
  const access = useAccessStore();
  const tabs = useTabsStore();

  if (to.path === '/login') {
    if (auth.isLoggedIn) {
      return { path: '/dashboard' };
    }
    return true;
  }
  if (!auth.isLoggedIn) {
    return {
      path: '/login',
      query: to.fullPath && to.fullPath !== '/' && to.fullPath !== '/dashboard' ? { redirect: to.fullPath } : {},
    };
  }
  if (!access.loaded) {
    try {
      await Promise.all([auth.fetchUserInfo(), auth.fetchCodes()]);
      const routes = await access.loadAccess();
      for (const route of routes) {
        router.addRoute('Root', route);
      }
      return { path: to.fullPath, replace: true };
    } catch (error) {
      console.error('[guard] load access failed', error);
      auth.reset();
      access.reset();
      tabs.reset();
      return { path: '/login', query: { redirect: to.fullPath } };
    }
  }
  return true;
});

router.afterEach((to) => {
  const tabs = useTabsStore();
  if (to.meta?.title && to.path !== '/login' && !to.path.startsWith('/404')) {
    tabs.add({ path: to.path, title: String(to.meta.title) });
  }
});
