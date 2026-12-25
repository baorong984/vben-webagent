<script setup lang="ts">
import { PlusOutlined } from '@ant-design/icons-vue';
import { Modal, message } from 'ant-design-vue';
import { computed, onMounted, reactive, ref } from 'vue';

import type { MenuPayload, SystemMenu } from '@/api/system';
import { systemApi } from '@/api/system';
import menusModule from '@/agent/modules/system-menus.js';
import { selectorSuffix, useAgentRuntime } from '@/agent/runtime.js';
import { registerModule } from '@/agent/toolRegistry.js';
import { useAuthStore } from '@/store/auth';

registerModule(menusModule);

const auth = useAuthStore();
const loading = ref(false);
const items = ref<SystemMenu[]>([]);
const expandedKeys = ref<number[]>([]);

const modalOpen = ref(false);
const modalMode = ref<'create' | 'edit'>('create');
const editingId = ref<number | null>(null);
const saving = ref(false);
const form = reactive<MenuPayload>({
  parentId: 0,
  name: '',
  title: '',
  path: '',
  component: '',
  icon: '',
  type: 'menu',
  sort: 10,
  permissionCode: '',
  keepAlive: false,
});

const tree = computed<SystemMenu[]>(() => {
  const nodes = items.value.map((item) => ({ ...item, children: [] as SystemMenu[] }));
  const byId = new Map(nodes.map((node) => [node.id, node]));
  const roots: SystemMenu[] = [];
  for (const node of nodes) {
    const parent = node.parentId ? byId.get(node.parentId) : undefined;
    if (parent) {
      parent.children!.push(node);
    } else {
      roots.push(node);
    }
  }
  const prune = (list: SystemMenu[]) => {
    for (const node of list) {
      if (!node.children || node.children.length === 0) {
        delete node.children;
      } else {
        prune(node.children);
      }
    }
  };
  prune(roots);
  return roots;
});

const parentOptions = computed(() => items.value.filter((item) => item.type === 'dir'));

const columns = [
  { title: '标题', dataIndex: 'title', key: 'title', width: 160 },
  { title: '名称', dataIndex: 'name', key: 'name', width: 160 },
  { title: '路径', dataIndex: 'path', key: 'path', width: 160 },
  { title: '组件', dataIndex: 'component', key: 'component', width: 170 },
  { title: '类型', dataIndex: 'type', key: 'type', width: 76 },
  { title: '权限码', dataIndex: 'permissionCode', key: 'permissionCode', width: 150 },
  { title: '排序', dataIndex: 'sort', key: 'sort', width: 64 },
  { title: '操作', key: 'actions', width: 120 },
];

async function load() {
  loading.value = true;
  try {
    const res = await systemApi.menus();
    items.value = res.items || [];
    expandedKeys.value = items.value.filter((item) => item.type === 'dir').map((item) => item.id);
  } finally {
    loading.value = false;
  }
}

function openCreate() {
  modalMode.value = 'create';
  editingId.value = null;
  form.parentId = 0;
  form.name = '';
  form.title = '';
  form.path = '';
  form.component = '';
  form.icon = '';
  form.type = 'menu';
  form.sort = (items.value.at(-1)?.sort || 0) + 1;
  form.permissionCode = '';
  form.keepAlive = false;
  modalOpen.value = true;
}

function openEdit(record: SystemMenu) {
  modalMode.value = 'edit';
  editingId.value = record.id;
  form.parentId = record.parentId;
  form.name = record.name;
  form.title = record.title;
  form.path = record.path;
  form.component = record.component;
  form.icon = record.icon;
  form.type = record.type;
  form.sort = record.sort;
  form.permissionCode = record.permissionCode;
  form.keepAlive = record.keepAlive;
  modalOpen.value = true;
}

async function submit() {
  if (!form.name.trim() || !form.title.trim() || !form.path.trim()) {
    message.warning('请填写菜单名称、标题与路由路径');
    return false;
  }
  if (form.type === 'menu' && !form.component.trim()) {
    message.warning('菜单必须填写组件路径，例如 customers/index');
    return false;
  }
  if (form.type === 'dir') {
    form.component = '';
  }
  saving.value = true;
  try {
    const payload: MenuPayload = {
      parentId: Number(form.parentId) || 0,
      name: form.name.trim(),
      title: form.title.trim(),
      path: form.path.trim(),
      component: form.component.trim(),
      icon: form.icon.trim(),
      type: form.type,
      sort: Number(form.sort) || 0,
      permissionCode: form.permissionCode.trim(),
      keepAlive: form.keepAlive,
    };
    if (modalMode.value === 'create') {
      await systemApi.createMenu(payload);
      message.success('菜单已创建，重新登录后生效');
    } else if (editingId.value !== null) {
      await systemApi.updateMenu(editingId.value, payload);
      message.success('菜单已更新，重新登录后生效');
    }
    modalOpen.value = false;
    await load();
    return true;
  } finally {
    saving.value = false;
  }
}

function normalizeMenuType(value: unknown): 'menu' | 'dir' {
  const text = String(value ?? '').trim();
  if (text === 'dir' || text === '目录') {
    return 'dir';
  }
  return 'menu';
}

function applyMenuFormParams(params: Record<string, any>) {
  if ('title' in params) {
    form.title = String(params.title ?? '');
  }
  if ('name' in params) {
    form.name = String(params.name ?? '');
  }
  if ('path' in params) {
    form.path = String(params.path ?? '');
  }
  if ('type' in params && params.type) {
    form.type = normalizeMenuType(params.type);
  }
  if ('component' in params) {
    form.component = String(params.component ?? '');
  }
  if ('icon' in params) {
    form.icon = String(params.icon ?? '');
  }
  if ('permission_code' in params) {
    form.permissionCode = String(params.permission_code ?? '');
  } else if ('permissionCode' in params) {
    form.permissionCode = String(params.permissionCode ?? '');
  }
  if ('sort' in params) {
    form.sort = Number(params.sort) || 0;
  }
}

async function findMenu(name: string) {
  await load();
  const record = items.value.find((item) => item.name === name);
  if (!record) {
    throw new Error(`未找到菜单「${name}」`);
  }
  return record;
}

function remove(record: SystemMenu) {
  Modal.confirm({
    title: '删除菜单',
    content: `确认删除「${record.title}」？存在子菜单时无法删除；删除后需重新登录生效。`,
    okText: '删除',
    okType: 'danger',
    cancelText: '取消',
    onOk: async () => {
      await systemApi.deleteMenu(record.id);
      message.success('菜单已删除');
      await load();
    },
  });
}

function onExpandedChange(keys: (number | string)[]) {
  expandedKeys.value = keys.map(Number);
}

useAgentRuntime('system-menus', {
  getContext: () => ({
    total: items.value.length,
    directories: items.value.filter((item) => item.type === 'dir').map((item) => item.title),
    visibleMenus: items.value.filter((item) => item.type === 'menu').slice(0, 8).map((item) => ({
      name: item.name,
      title: item.title,
      path: item.path,
    })),
    modal: modalOpen.value ? modalMode.value : '',
  }),
  runStep: async (step: any, ctx: any) => {
    const params = step.params || {};
    const workflowParams = ctx?.params || {};
    if (step.type === 'form_fill') {
      if (params.form !== 'menu-form') {
        return false;
      }
      const value = String(params.value ?? '');
      if (params.field === 'title') {
        form.title = value;
        return { handled: true };
      }
      if (params.field === 'name') {
        form.name = value;
        return { handled: true };
      }
      if (params.field === 'path') {
        form.path = value;
        return { handled: true };
      }
      if (params.field === 'type') {
        form.type = normalizeMenuType(value);
        return { handled: true };
      }
      if (params.field === 'component') {
        form.component = value;
        return { handled: true };
      }
      if (params.field === 'icon') {
        form.icon = value;
        return { handled: true };
      }
      if (params.field === 'permission_code' || params.field === 'permissionCode') {
        form.permissionCode = value;
        return { handled: true };
      }
      return false;
    }
    if (step.type === 'click') {
      if (params.selector === 'menu-create') {
        openCreate();
        return { handled: true };
      }
      const editName = selectorSuffix(params.selector, 'menu-edit-');
      if (editName !== null) {
        const record = await findMenu(editName);
        openEdit(record);
        return { handled: true };
      }
      return false;
    }
    if (step.type === 'confirm') {
      if (params.selector === 'menu-save') {
        applyMenuFormParams(workflowParams);
        const isCreate = modalMode.value === 'create';
        const menuName = form.name.trim();
        const saved = await submit();
        if (!saved) {
          throw new Error('菜单信息校验未通过，请检查必填项');
        }
        return {
          handled: true,
          message: `${isCreate ? `已新增菜单「${menuName}」` : `已更新菜单「${menuName}」`}，重新登录后生效`,
        };
      }
      const deleteName = selectorSuffix(params.selector, 'menu-delete-');
      if (deleteName !== null) {
        const record = await findMenu(deleteName);
        await systemApi.deleteMenu(record.id);
        message.success('菜单已删除，重新登录后生效');
        await load();
        return { handled: true, message: `已删除菜单「${deleteName}」，重新登录后生效` };
      }
      return false;
    }
    return false;
  },
});

onMounted(() => {
  void load();
});
</script>

<template>
  <div class="page">
    <div class="page-header">
      <div>
        <h2 class="page-title">菜单管理</h2>
        <div class="page-subtitle">
          后端驱动菜单：存于网关数据库，登录后经 /api/menu/all 按角色权限裁剪下发；变更后需重新登录生效
        </div>
      </div>
      <a-button v-if="auth.can('system:menu:manage')" id="menu-create" type="primary" @click="openCreate">
        <template #icon><PlusOutlined /></template>
        新增菜单
      </a-button>
    </div>

    <div class="card card-pad">
      <a-table
        :columns="columns"
        :data-source="tree"
        :expanded-row-keys="expandedKeys"
        :loading="loading"
        :pagination="false"
        row-key="id"
        size="middle"
        @expanded-rows-change="onExpandedChange"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.key === 'path'">
            <span class="code-inline">{{ record.path }}</span>
          </template>
          <template v-else-if="column.key === 'component'">
            <span class="muted mono">{{ record.component || '—' }}</span>
          </template>
          <template v-else-if="column.key === 'type'">
            <a-tag v-if="record.type === 'dir'" color="purple" :bordered="false">目录</a-tag>
            <a-tag v-else color="blue" :bordered="false">菜单</a-tag>
          </template>
          <template v-else-if="column.key === 'permissionCode'">
            <span v-if="record.permissionCode" class="code-inline">{{ record.permissionCode }}</span>
            <span v-else class="muted">—</span>
          </template>
          <template v-else-if="column.key === 'actions'">
            <a-space v-if="auth.can('system:menu:manage')">
              <a-button :id="'menu-edit-' + record.name" size="small" type="link" @click="openEdit(record)">
                编辑
              </a-button>
              <a-button
                :id="'menu-delete-' + record.name"
                danger
                size="small"
                type="link"
                @click="remove(record)"
              >
                删除
              </a-button>
            </a-space>
            <span v-else class="muted">只读</span>
          </template>
        </template>
      </a-table>
    </div>

    <a-modal
      v-model:open="modalOpen"
      :confirm-loading="saving"
      :ok-button-props="{ id: 'menu-save' }"
      :title="modalMode === 'create' ? '新增菜单' : '编辑菜单'"
      ok-text="保存"
      cancel-text="取消"
      width="680px"
      @ok="submit"
    >
      <div id="menu-form" class="form-grid">
        <label>
          <span>上级目录</span>
          <a-select v-model:value="form.parentId">
            <a-select-option :value="0">顶级</a-select-option>
            <a-select-option v-for="dir in parentOptions" :key="dir.id" :value="dir.id" :disabled="editingId === dir.id">
              {{ dir.title }}（{{ dir.name }}）
            </a-select-option>
          </a-select>
        </label>
        <label>
          <span>类型</span>
          <a-select v-model:value="form.type">
            <a-select-option value="menu">菜单</a-select-option>
            <a-select-option value="dir">目录</a-select-option>
          </a-select>
        </label>
        <label>
          <span>菜单标题</span>
          <a-input v-model:value="form.title" placeholder="例如 客户管理" />
        </label>
        <label>
          <span>菜单名称（唯一）</span>
          <a-input v-model:value="form.name" placeholder="例如 customers" />
        </label>
        <label>
          <span>路由路径</span>
          <a-input v-model:value="form.path" placeholder="例如 /customers" />
        </label>
        <label>
          <span>组件路径（菜单必填）</span>
          <a-input v-model:value="form.component" placeholder="例如 customers/index" />
        </label>
        <label>
          <span>图标标识</span>
          <a-input v-model:value="form.icon" placeholder="customer / ticket / setting ..." />
        </label>
        <label>
          <span>权限码</span>
          <a-input v-model:value="form.permissionCode" placeholder="例如 biz:customer:view" />
        </label>
        <label>
          <span>排序</span>
          <a-input-number v-model:value="form.sort" :min="0" style="width: 100%" />
        </label>
      </div>
    </a-modal>
  </div>
</template>

<style scoped>
.form-grid {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 12px;
  padding-top: 6px;
}

.form-grid label {
  display: flex;
  flex-direction: column;
  gap: 5px;
  color: #475569;
  font-size: 12px;
  font-weight: 500;
}
</style>
