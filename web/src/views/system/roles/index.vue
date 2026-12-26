<script setup lang="ts">
import { PlusOutlined } from '@ant-design/icons-vue';
import { Modal, message } from 'ant-design-vue';
import { computed, onMounted, reactive, ref } from 'vue';

import type { PermissionGroup, SystemRole } from '@/api/system';
import { DATA_SCOPES, systemApi } from '@/api/system';
import rolesModule from '@/agent/modules/system-roles.js';
import { selectorSuffix, useAgentRuntime } from '@/agent/runtime.js';
import { registerModule } from '@/agent/toolRegistry.js';
import { useAuthStore } from '@/store/auth';

registerModule(rolesModule);

const auth = useAuthStore();
const loading = ref(false);
const roles = ref<SystemRole[]>([]);
const groups = ref<PermissionGroup[]>([]);

const modalOpen = ref(false);
const modalMode = ref<'create' | 'edit'>('create');
const editingId = ref<number | null>(null);
const editingIsAdmin = ref(false);
const saving = ref(false);
const form = reactive<{ code: string; name: string; dataScope: string; permissions: string[] }>({
  code: '',
  name: '',
  dataScope: 'all',
  permissions: [],
});

const scopeLabelMap: Record<string, string> = Object.fromEntries(
  DATA_SCOPES.map((item) => [item.value, item.label]),
);

const columns = [
  { title: 'ID', dataIndex: 'id', key: 'id', width: 64 },
  { title: '角色标识', dataIndex: 'code', key: 'code', width: 140 },
  { title: '角色名称', dataIndex: 'name', key: 'name', width: 140 },
  { title: '数据权限', dataIndex: 'dataScope', key: 'dataScope', width: 120 },
  { title: '权限码', dataIndex: 'permissions', key: 'permissions' },
  { title: '操作', key: 'actions', width: 130 },
];

const normalPermissionCount = computed(() =>
  groups.value.reduce((sum, group) => sum + group.items.length, 0),
);

async function load() {
  loading.value = true;
  try {
    const [roleRes, permRes] = await Promise.all([systemApi.roles(), systemApi.permissions()]);
    roles.value = roleRes.items || [];
    groups.value = permRes.groups || [];
  } finally {
    loading.value = false;
  }
}

function openCreate() {
  modalMode.value = 'create';
  editingId.value = null;
  editingIsAdmin.value = false;
  form.code = '';
  form.name = '';
  form.dataScope = 'all';
  form.permissions = ['dashboard:view'];
  modalOpen.value = true;
}

function openEdit(role: SystemRole) {
  modalMode.value = 'edit';
  editingId.value = role.id;
  editingIsAdmin.value = role.code === 'admin';
  form.code = role.code;
  form.name = role.name;
  form.dataScope = role.dataScope || 'all';
  form.permissions = role.permissions.includes('*')
    ? groups.value.flatMap((group) => group.items.map((item) => item.code))
    : [...role.permissions];
  modalOpen.value = true;
}

async function submit() {
  if (!form.code.trim() || !form.name.trim()) {
    message.warning('请填写角色标识与角色名称');
    return false;
  }
  if (!editingIsAdmin.value && form.permissions.length === 0) {
    message.warning('至少选择一个权限');
    return false;
  }
  saving.value = true;
  try {
    const permissions = editingIsAdmin.value ? ['*'] : [...form.permissions];
    const payload = { code: form.code.trim(), name: form.name.trim(), dataScope: editingIsAdmin.value ? 'all' : form.dataScope, permissions };
    if (modalMode.value === 'create') {
      await systemApi.createRole(payload);
      message.success('角色已创建');
    } else if (editingId.value !== null) {
      await systemApi.updateRole(editingId.value, payload);
      message.success('角色已更新');
    }
    modalOpen.value = false;
    await load();
    return true;
  } finally {
    saving.value = false;
  }
}

function applyRoleFormParams(params: Record<string, any>) {
  if (modalMode.value === 'create' && 'code' in params) {
    form.code = String(params.code ?? '');
  }
  if ('name' in params) {
    form.name = String(params.name ?? '');
  }
}

async function findRole(code: string) {
  await load();
  const record = roles.value.find((item) => item.code === code);
  if (!record) {
    throw new Error(`未找到角色「${code}」`);
  }
  return record;
}

function remove(role: SystemRole) {
  Modal.confirm({
    title: '删除角色',
    content: `确认删除角色「${role.name}」？内置管理员角色及仍有用户的角色不可删除。`,
    okText: '删除',
    okType: 'danger',
    cancelText: '取消',
    onOk: async () => {
      await systemApi.deleteRole(role.id);
      message.success('角色已删除');
      await load();
    },
  });
}

useAgentRuntime('system-roles', {
  getContext: () => ({
    total: roles.value.length,
    visibleRoles: roles.value.slice(0, 8).map((item) => ({
      code: item.code,
      name: item.name,
      permissionCount: item.permissions.includes('*') ? '全部' : item.permissions.length,
    })),
    modal: modalOpen.value ? modalMode.value : '',
  }),
  runStep: async (step: any, ctx: any) => {
    const params = step.params || {};
    const workflowParams = ctx?.params || {};
    if (step.type === 'form_fill') {
      if (params.form !== 'role-form') {
        return false;
      }
      const value = String(params.value ?? '');
      if (params.field === 'code') {
        form.code = value;
        return { handled: true };
      }
      if (params.field === 'name') {
        form.name = value;
        return { handled: true };
      }
      return false;
    }
    if (step.type === 'click') {
      if (params.selector === 'role-create') {
        openCreate();
        return { handled: true };
      }
      const editCode = selectorSuffix(params.selector, 'role-edit-');
      if (editCode !== null) {
        const record = await findRole(editCode);
        openEdit(record);
        return { handled: true };
      }
      return false;
    }
    if (step.type === 'confirm') {
      if (params.selector === 'role-save') {
        applyRoleFormParams(workflowParams);
        const isCreate = modalMode.value === 'create';
        const roleCode = form.code.trim();
        const saved = await submit();
        if (!saved) {
          throw new Error('角色信息校验未通过，请检查必填项');
        }
        return { handled: true, message: isCreate ? `已新增角色「${roleCode}」` : `已更新角色「${roleCode}」` };
      }
      const deleteCode = selectorSuffix(params.selector, 'role-delete-');
      if (deleteCode !== null) {
        const record = await findRole(deleteCode);
        if (record.code === 'admin') {
          throw new Error('内置管理员角色不可删除');
        }
        await systemApi.deleteRole(record.id);
        message.success('角色已删除');
        await load();
        return { handled: true, message: `已删除角色「${deleteCode}」` };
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
        <h2 class="page-title">角色权限</h2>
        <div class="page-subtitle">角色决定菜单可见性与操作权限；网关在服务端逐接口校验，前端隐藏仅用于交互体验</div>
      </div>
      <a-button v-if="auth.can('system:role:manage')" id="role-create" type="primary" @click="openCreate">
        <template #icon><PlusOutlined /></template>
        新增角色
      </a-button>
    </div>

    <div class="card card-pad">
      <a-table
        :columns="columns"
        :data-source="roles"
        :loading="loading"
        :pagination="false"
        row-key="id"
        size="middle"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.key === 'code'">
            <span class="code-inline">{{ record.code }}</span>
          </template>
          <template v-else-if="column.key === 'dataScope'">
            <a-tag color="blue" :bordered="false">
              {{ scopeLabelMap[record.dataScope || 'all'] || record.dataScope || '全部数据' }}
            </a-tag>
          </template>
          <template v-else-if="column.key === 'permissions'">
            <div class="tag-list">
              <a-tag v-if="record.permissions.includes('*')" color="gold">全部权限（*）</a-tag>
              <a-tag
                v-for="perm in record.permissions.filter((p: string) => p !== '*')"
                :key="perm"
                :bordered="false"
              >
                {{ perm }}
              </a-tag>
            </div>
          </template>
          <template v-else-if="column.key === 'actions'">
            <a-space v-if="auth.can('system:role:manage')">
              <a-button :id="'role-edit-' + record.code" size="small" type="link" @click="openEdit(record)">
                编辑
              </a-button>
              <a-button
                :id="'role-delete-' + record.code"
                :disabled="record.code === 'admin'"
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
      <div class="role-note">
        内置角色：admin 固定拥有全部权限（*）；operator 仅可查看概览、客户与工单（只读）、智能中心各页，不能进行管理操作或进入系统管理。
      </div>
    </div>

    <a-modal
      v-model:open="modalOpen"
      :confirm-loading="saving"
      :ok-button-props="{ id: 'role-save' }"
      :title="modalMode === 'create' ? '新增角色' : `编辑角色 · ${form.code}`"
      ok-text="保存"
      cancel-text="取消"
      width="640px"
      @ok="submit"
    >
      <div id="role-form" class="role-form">
        <div class="form-grid">
          <label>
            <span>角色标识（小写字母开头）</span>
            <a-input v-model:value="form.code" :disabled="modalMode === 'edit'" placeholder="例如 auditor" />
          </label>
          <label>
            <span>角色名称</span>
            <a-input v-model:value="form.name" placeholder="例如 审计员" />
          </label>
          <label style="grid-column: 1 / -1">
            <span>数据权限范围（DataScope）</span>
            <a-select v-model:value="form.dataScope" :disabled="editingIsAdmin">
              <a-select-option v-for="item in DATA_SCOPES" :key="item.value" :value="item.value">
                {{ item.label }}
              </a-select-option>
            </a-select>
          </label>
        </div>

        <div v-if="editingIsAdmin" class="admin-lock">
          管理员角色固定拥有全部权限（*），不可修改权限集合。
        </div>
        <template v-else>
          <div class="perm-title">
            权限分配（已选 {{ form.permissions.length }} / {{ normalPermissionCount }}）
          </div>
          <a-checkbox-group v-model:value="form.permissions" class="perm-groups">
            <div v-for="group in groups" :key="group.group" class="perm-group">
              <div class="perm-group-name">{{ group.group }}</div>
              <div class="perm-items">
                <a-checkbox v-for="item in group.items" :key="item.code" :value="item.code">
                  {{ item.label }}
                  <span class="mono muted">{{ item.code }}</span>
                </a-checkbox>
              </div>
            </div>
          </a-checkbox-group>
        </template>
      </div>
    </a-modal>
  </div>
</template>

<style scoped>
.role-note {
  margin-top: 14px;
  padding: 10px 12px;
  border-radius: 8px;
  background: #f8fafc;
  color: #64748b;
  font-size: 12px;
  line-height: 1.6;
}

.form-grid {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 12px;
}

.form-grid label {
  display: flex;
  flex-direction: column;
  gap: 5px;
  color: #475569;
  font-size: 12px;
  font-weight: 500;
}

.perm-title {
  margin: 16px 0 8px;
  color: #334155;
  font-size: 13px;
  font-weight: 600;
}

.perm-groups {
  display: flex;
  width: 100%;
  flex-direction: column;
  gap: 12px;
}

.perm-group {
  padding: 10px 12px;
  border: 1px solid #e8eef7;
  border-radius: 9px;
  background: #fbfdff;
}

.perm-group-name {
  margin-bottom: 6px;
  color: #0f172a;
  font-size: 12px;
  font-weight: 600;
}

.perm-items {
  display: flex;
  flex-wrap: wrap;
  gap: 6px 14px;
}

.admin-lock {
  margin-top: 14px;
  padding: 10px 12px;
  border-radius: 8px;
  background: #fffbeb;
  color: #92400e;
  font-size: 12px;
}
</style>
