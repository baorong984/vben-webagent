<script setup lang="ts">
import {
  ApartmentOutlined,
  ApiOutlined,
  AppstoreOutlined,
  AuditOutlined,
  BellOutlined,
  BookOutlined,
  CloseOutlined,
  CloudServerOutlined,
  ContactsOutlined,
  ControlOutlined,
  DashboardOutlined,
  DatabaseOutlined,
  DownOutlined,
  ExperimentOutlined,
  FileTextOutlined,
  HistoryOutlined,
  KeyOutlined,
  LogoutOutlined,
  MenuFoldOutlined,
  MenuOutlined,
  MenuUnfoldOutlined,
  ProfileOutlined,
  RobotOutlined,
  SafetyCertificateOutlined,
  SettingOutlined,
  ShoppingCartOutlined,
  TeamOutlined,
  ToolOutlined,
} from '@ant-design/icons-vue';
import { Modal, message } from 'ant-design-vue';
import { computed, onMounted, reactive, ref, watch, type Component } from 'vue';
import { useRoute, useRouter } from 'vue-router';

import type { MenuNode } from '@/api/auth';
import { systemApi, type NoticeItem } from '@/api/system';
import AssistantDock from '@/components/AssistantDock.vue';
import { useAccessStore } from '@/store/access';
import { useAssistantStore } from '@/store/assistant';
import { useAuthStore } from '@/store/auth';
import { useTabsStore } from '@/store/tabs';

const route = useRoute();
const router = useRouter();
const access = useAccessStore();
const assistant = useAssistantStore();
const auth = useAuthStore();
const tabs = useTabsStore();

const collapsed = ref(false);

const iconMap: Record<string, Component> = {
  api: ApiOutlined,
  appstore: AppstoreOutlined,
  audit: AuditOutlined,
  bell: BellOutlined,
  cloud: CloudServerOutlined,
  control: ControlOutlined,
  customer: ContactsOutlined,
  dashboard: DashboardOutlined,
  database: DatabaseOutlined,
  dept: ApartmentOutlined,
  dict: BookOutlined,
  experiment: ExperimentOutlined,
  flow: ApartmentOutlined,
  history: HistoryOutlined,
  log: FileTextOutlined,
  menu: MenuOutlined,
  order: ShoppingCartOutlined,
  robot: RobotOutlined,
  safety: SafetyCertificateOutlined,
  setting: SettingOutlined,
  team: TeamOutlined,
  ticket: ProfileOutlined,
  tool: ToolOutlined,
};

function iconOf(name: string): Component {
  return iconMap[name] || AppstoreOutlined;
}

const menus = computed(() => access.menus);
const selectedKeys = computed(() => [route.path]);

function groupOf(path: string): MenuNode | undefined {
  for (const menu of access.menus) {
    if (menu.type === 'dir' && menu.children?.some((child) => child.path === path)) {
      return menu;
    }
  }
  return undefined;
}

const openKeys = ref<string[]>([]);

watch(
  [() => route.path, () => access.menus],
  () => {
    const group = groupOf(route.path);
    if (group && !openKeys.value.includes(group.path)) {
      openKeys.value = [...openKeys.value, group.path];
    }
  },
  { immediate: true },
);

function onOpenChange(keys: (number | string)[]) {
  openKeys.value = keys.map(String);
}

const breadcrumbs = computed(() => {
  const items: string[] = [];
  const group = groupOf(route.path);
  if (group) {
    items.push(group.title);
  }
  if (route.meta?.title) {
    items.push(String(route.meta.title));
  }
  return items;
});

const userInfo = computed(() => auth.userInfo);
const avatarText = computed(() => {
  const name = userInfo.value?.realName || userInfo.value?.username || 'U';
  return name.slice(0, 1).toUpperCase();
});

function go(path: string) {
  if (path && path !== route.path) {
    void router.push(path);
  }
}

function closeTab(path: string) {
  const index = tabs.tabs.findIndex((tab) => tab.path === path);
  tabs.remove(path);
  if (path === route.path) {
    const next = tabs.tabs[index - 1] || tabs.tabs[index] || tabs.tabs[0];
    void router.push(next ? next.path : '/dashboard');
  }
}

const pinnedNotice = ref<NoticeItem | null>(null);
const pwdModalOpen = ref(false);
const pwdSaving = ref(false);
const pwdForm = reactive({ oldPassword: '', newPassword: '', confirmPassword: '' });

async function loadPinnedNotice() {
  try {
    const res = await systemApi.publishedNotices();
    if (!res.bannerEnabled) {
      pinnedNotice.value = null;
      return;
    }
    pinnedNotice.value = (res.items || []).find((it) => it.pinned) || null;
  } catch {
    pinnedNotice.value = null;
  }
}

async function submitPassword() {
  if (!pwdForm.oldPassword || !pwdForm.newPassword) {
    message.warning('请填写原密码与新密码');
    return;
  }
  if (pwdForm.newPassword !== pwdForm.confirmPassword) {
    message.warning('两次输入的新密码不一致');
    return;
  }
  pwdSaving.value = true;
  try {
    await systemApi.changePassword({
      oldPassword: pwdForm.oldPassword,
      newPassword: pwdForm.newPassword,
    });
    message.success('密码修改成功');
    pwdModalOpen.value = false;
    pwdForm.oldPassword = '';
    pwdForm.newPassword = '';
    pwdForm.confirmPassword = '';
  } finally {
    pwdSaving.value = false;
  }
}

onMounted(() => {
  void loadPinnedNotice();
});

function handleLogout() {
  Modal.confirm({
    title: '退出登录',
    content: '确认退出当前账号？',
    okText: '退出',
    cancelText: '取消',
    onOk: async () => {
      assistant.reset();
      await auth.logout();
      access.reset();
      tabs.reset();
      await router.replace('/login');
    },
  });
}
</script>

<template>
  <a-layout class="app-shell">
    <a-layout-sider
      v-model:collapsed="collapsed"
      :trigger="null"
      :width="228"
      class="app-sider"
      collapsible
      theme="dark"
    >
      <div class="brand" @click="go('/dashboard')">
        <div class="brand-mark">WA</div>
        <div v-show="!collapsed" class="brand-text">
          <span class="brand-title">WebAgent</span>
          <span class="brand-sub">Console</span>
        </div>
      </div>
      <a-menu
        :open-keys="openKeys"
        :selected-keys="selectedKeys"
        class="app-menu"
        mode="inline"
        theme="dark"
        @open-change="onOpenChange"
      >
        <template v-for="item in menus" :key="item.path">
          <a-sub-menu v-if="item.type === 'dir'" :key="item.path">
            <template #icon>
              <component :is="iconOf(item.icon)" />
            </template>
            <template #title>{{ item.title }}</template>
            <a-menu-item
              v-for="child in item.children || []"
              :key="child.path"
              @click="go(child.path)"
            >
              <template #icon>
                <component :is="iconOf(child.icon)" />
              </template>
              {{ child.title }}
            </a-menu-item>
          </a-sub-menu>
          <a-menu-item v-else :key="item.path" @click="go(item.path)">
            <template #icon>
              <component :is="iconOf(item.icon)" />
            </template>
            {{ item.title }}
          </a-menu-item>
        </template>
      </a-menu>
      <div v-show="!collapsed" class="sider-footer">
        <span>WebAgent Console</span>
        <span class="sider-version">v0.4.0</span>
      </div>
    </a-layout-sider>

    <a-layout class="app-main">
      <a-layout-header class="app-header">
        <div class="header-left">
          <button class="collapse-btn" type="button" @click="collapsed = !collapsed">
            <MenuUnfoldOutlined v-if="collapsed" />
            <MenuFoldOutlined v-else />
          </button>
          <a-breadcrumb>
            <a-breadcrumb-item v-for="(item, idx) in breadcrumbs" :key="idx">
              {{ item }}
            </a-breadcrumb-item>
          </a-breadcrumb>
        </div>
        <div class="header-right">
          <a-tag v-if="userInfo" color="blue" :bordered="false">{{ userInfo.roleName }}</a-tag>
          <a-dropdown>
            <span class="user-chip">
              <a-avatar :size="28" style="background: #2563eb; font-size: 13px">
                {{ avatarText }}
              </a-avatar>
              <span class="user-name">{{ userInfo?.realName || userInfo?.username }}</span>
              <DownOutlined style="font-size: 10px; color: #94a3b8" />
            </span>
            <template #overlay>
              <a-menu>
                <a-menu-item key="profile" disabled>
                  <span class="muted">{{ userInfo?.username }} · {{ userInfo?.roleName }}</span>
                </a-menu-item>
                <a-menu-item key="password" @click="pwdModalOpen = true">
                  <KeyOutlined /> 修改密码
                </a-menu-item>
                <a-menu-divider />
                <a-menu-item key="logout" @click="handleLogout">
                  <LogoutOutlined /> 退出登录
                </a-menu-item>
              </a-menu>
            </template>
          </a-dropdown>
        </div>
      </a-layout-header>

      <div v-if="tabs.tabs.length" class="tabs-bar">
        <span
          v-for="tab in tabs.tabs"
          :key="tab.path"
          class="tab-item"
          :class="{ active: route.path === tab.path }"
          @click="go(tab.path)"
        >
          {{ tab.title }}
          <CloseOutlined
            v-if="tabs.tabs.length > 1"
            class="tab-close"
            @click.stop="closeTab(tab.path)"
          />
        </span>
      </div>

      <a-alert
        v-if="pinnedNotice"
        :message="pinnedNotice.title"
        :type="pinnedNotice.level === 'urgent' ? 'error' : 'info'"
        banner
        closable
        @close="pinnedNotice = null"
      />

      <a-layout-content class="app-content">
        <router-view />
      </a-layout-content>
    </a-layout>
  </a-layout>
  <a-modal
    v-model:open="pwdModalOpen"
    :confirm-loading="pwdSaving"
    ok-text="确认修改"
    cancel-text="取消"
    title="修改登录密码"
    @ok="submitPassword"
  >
    <div style="display: flex; flex-direction: column; gap: 10px; padding-top: 6px">
      <a-input-password v-model:value="pwdForm.oldPassword" placeholder="请输入原密码" />
      <a-input-password v-model:value="pwdForm.newPassword" placeholder="请输入新密码" />
      <a-input-password v-model:value="pwdForm.confirmPassword" placeholder="请再次输入新密码" />
    </div>
  </a-modal>
  <AssistantDock />
</template>

<style scoped>
.app-shell {
  height: 100vh;
}

.app-sider {
  display: flex;
  flex-direction: column;
  background: #0b1220 !important;
}

.brand {
  display: flex;
  height: 56px;
  align-items: center;
  gap: 10px;
  padding: 0 16px;
  cursor: pointer;
  border-bottom: 1px solid rgb(255 255 255 / 6%);
}

.brand-mark {
  display: flex;
  width: 34px;
  height: 34px;
  flex: 0 0 34px;
  align-items: center;
  justify-content: center;
  border-radius: 10px;
  background: linear-gradient(135deg, #3b82f6, #6366f1);
  color: #fff;
  font-size: 13px;
  font-weight: 700;
  letter-spacing: 0.02em;
}

.brand-text {
  display: flex;
  flex-direction: column;
  line-height: 1.15;
}

.brand-title {
  color: #f8fafc;
  font-size: 15px;
  font-weight: 650;
}

.brand-sub {
  color: #64748b;
  font-size: 11px;
  letter-spacing: 0.14em;
  text-transform: uppercase;
}

.app-menu {
  flex: 1;
  overflow-y: auto;
  border-inline-end: none !important;
  background: transparent !important;
}

:deep(.ant-layout-sider-children) {
  display: flex;
  flex-direction: column;
  height: 100%;
}

:deep(.ant-menu-dark) {
  background: transparent;
}

.sider-footer {
  display: flex;
  justify-content: space-between;
  padding: 14px 18px;
  color: #475569;
  font-size: 11px;
  border-top: 1px solid rgb(255 255 255 / 6%);
}

.sider-version {
  color: #64748b;
}

.app-main {
  display: flex;
  height: 100vh;
  min-width: 0;
  flex-direction: column;
  background: var(--wa-bg);
}

.app-header {
  display: flex;
  height: 56px;
  align-items: center;
  justify-content: space-between;
  padding: 0 20px;
  background: #fff;
  border-bottom: 1px solid var(--wa-border);
  line-height: 1;
}

.header-left {
  display: flex;
  align-items: center;
  gap: 14px;
}

.collapse-btn {
  display: flex;
  width: 32px;
  height: 32px;
  align-items: center;
  justify-content: center;
  border: none;
  border-radius: 8px;
  background: transparent;
  color: #475569;
  font-size: 16px;
  cursor: pointer;
}

.collapse-btn:hover {
  background: #f1f5f9;
}

.header-right {
  display: flex;
  align-items: center;
  gap: 12px;
}

.user-chip {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  padding: 4px 8px;
  border-radius: 8px;
  cursor: pointer;
}

.user-chip:hover {
  background: #f1f5f9;
}

.user-name {
  color: #0f172a;
  font-size: 13px;
  font-weight: 500;
}

.tabs-bar {
  display: flex;
  gap: 6px;
  padding: 8px 20px 0;
  overflow-x: auto;
  background: #fff;
  border-bottom: 1px solid var(--wa-border);
}

.tab-item {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  padding: 6px 12px;
  border-radius: 8px 8px 0 0;
  color: #64748b;
  font-size: 13px;
  white-space: nowrap;
  cursor: pointer;
  transition: all 0.15s;
}

.tab-item:hover {
  color: #2563eb;
  background: #f8fafc;
}

.tab-item.active {
  color: #2563eb;
  font-weight: 550;
  background: #eff6ff;
}

.tab-close {
  font-size: 10px;
  opacity: 0.65;
}

.tab-close:hover {
  opacity: 1;
}

.app-content {
  min-height: 0;
  flex: 1;
  overflow-y: auto;
}
</style>
