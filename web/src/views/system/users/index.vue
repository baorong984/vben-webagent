<script setup lang="ts">
import { PlusOutlined, SearchOutlined } from '@ant-design/icons-vue';
import { Modal, message } from 'ant-design-vue';
import { onMounted, reactive, ref } from 'vue';

import type { SystemDept, SystemRole, SystemUser, UserPayload } from '@/api/system';
import { systemApi } from '@/api/system';
import usersModule from '@/agent/modules/system-users.js';
import { selectorSuffix, useAgentRuntime } from '@/agent/runtime.js';
import { registerModule } from '@/agent/toolRegistry.js';
import { useAuthStore } from '@/store/auth';
import { formatLocal } from '@/utils/time';

registerModule(usersModule);

const auth = useAuthStore();
const loading = ref(false);
const users = ref<SystemUser[]>([]);
const roles = ref<SystemRole[]>([]);
const depts = ref<SystemDept[]>([]);
const total = ref(0);
const page = ref(1);
const pageSize = ref(10);
const keyword = ref('');

const modalOpen = ref(false);
const modalMode = ref<'create' | 'edit'>('create');
const editingId = ref<number | null>(null);
const saving = ref(false);
const form = reactive<{
  username: string;
  realName: string;
  password: string;
  roleId: number | undefined;
  deptId: number | undefined;
  status: number;
}>({
  username: '',
  realName: '',
  password: '',
  roleId: undefined,
  deptId: undefined,
  status: 1,
});

const columns = [
  { title: 'ID', dataIndex: 'id', key: 'id', width: 64 },
  { title: '用户名', dataIndex: 'username', key: 'username', width: 130 },
  { title: '姓名', dataIndex: 'realName', key: 'realName', width: 120 },
  { title: '角色', dataIndex: 'roleName', key: 'roleName', width: 120 },
  { title: '部门', dataIndex: 'deptName', key: 'deptName', width: 130 },
  { title: '状态', dataIndex: 'status', key: 'status', width: 80 },
  { title: '创建时间', dataIndex: 'createdAt', key: 'createdAt', width: 150 },
  { title: '操作', key: 'actions', width: 130 },
];

async function loadUsers(targetPage = page.value) {
  loading.value = true;
  try {
    const res = await systemApi.users({
      page: targetPage,
      pageSize: pageSize.value,
      keyword: keyword.value.trim() || undefined,
    });
    users.value = res.items || [];
    total.value = res.total || 0;
    page.value = res.page || targetPage;
  } finally {
    loading.value = false;
  }
}

async function loadOptions() {
  const [roleRes, deptRes] = await Promise.all([systemApi.roles(), systemApi.departments()]);
  roles.value = roleRes.items || [];
  depts.value = deptRes.items || [];
}

async function search() {
  page.value = 1;
  await loadUsers(1);
}

async function ensureOptions() {
  if (!roles.value.length || !depts.value.length) {
    await loadOptions();
  }
}

function normalizeUserStatus(value: unknown): number {
  const text = String(value ?? '').trim().toLowerCase();
  return text === '0' || text === 'false' || text === '禁用' ? 0 : 1;
}

function generateTempPassword(): string {
  const alphabet = 'ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnpqrstuvwxyz23456789';
  const bytes = new Uint8Array(12);
  if (typeof crypto !== 'undefined' && typeof crypto.getRandomValues === 'function') {
    crypto.getRandomValues(bytes);
  } else {
    for (let i = 0; i < bytes.length; i += 1) {
      bytes[i] = Math.floor(Math.random() * 256);
    }
  }
  return Array.from(bytes, (byte) => alphabet[byte % alphabet.length]).join('');
}

async function applyFormParams(params: Record<string, any>) {
  if (modalMode.value === 'create' && 'username' in params) {
    form.username = String(params.username ?? '');
  }
  if ('real_name' in params) {
    form.realName = String(params.real_name ?? '');
  } else if ('realName' in params) {
    form.realName = String(params.realName ?? '');
  }
  if ('password' in params) {
    form.password = String(params.password ?? '');
  }
  if ('status' in params) {
    form.status = normalizeUserStatus(params.status);
  }
  if ('role' in params && params.role !== '') {
    await ensureOptions();
    const roleText = String(params.role ?? '').trim();
    const role = roles.value.find((item) => item.name === roleText || item.code === roleText);
    if (!role) {
      throw new Error(`未找到角色「${roleText}」`);
    }
    form.roleId = role.id;
  }
  if ('dept' in params) {
    await ensureOptions();
    const deptText = String(params.dept ?? '').trim();
    if (!deptText || deptText === '未分配') {
      form.deptId = undefined;
    } else {
      const dept = depts.value.find((item) => item.name === deptText || item.code === deptText);
      if (!dept) {
        throw new Error(`未找到部门「${deptText}」`);
      }
      form.deptId = dept.id;
    }
  }
}

async function findUser(username: string) {
  await loadUsers(1);
  let record = users.value.find((item) => item.username === username);
  if (!record) {
    keyword.value = username;
    await loadUsers(1);
    record = users.value.find((item) => item.username === username);
  }
  if (!record) {
    throw new Error(`未找到用户「${username}」`);
  }
  return record;
}

function onTableChange(pag: any) {
  pageSize.value = pag.pageSize;
  void loadUsers(pag.current);
}

function openCreate() {
  modalMode.value = 'create';
  editingId.value = null;
  form.username = '';
  form.realName = '';
  form.password = '';
  form.roleId = roles.value.find((r) => r.code === 'operator')?.id || roles.value[0]?.id;
  form.deptId = depts.value[0]?.id;
  form.status = 1;
  modalOpen.value = true;
}

function openEdit(user: SystemUser) {
  modalMode.value = 'edit';
  editingId.value = user.id;
  form.username = user.username;
  form.realName = user.realName;
  form.password = '';
  form.roleId = user.roleId;
  form.deptId = user.deptId || undefined;
  form.status = user.status;
  modalOpen.value = true;
}

async function submit() {
  if (modalMode.value === 'create' && form.username.trim().length < 3) {
    message.warning('用户名长度至少 3 位');
    return false;
  }
  if (modalMode.value === 'create' && form.password.length < 6) {
    message.warning('密码长度至少 6 位');
    return false;
  }
  if (form.password && form.password.length < 6) {
    message.warning('密码长度至少 6 位');
    return false;
  }
  if (!form.roleId) {
    message.warning('请选择角色');
    return false;
  }
  saving.value = true;
  try {
    const payload: UserPayload = {
      realName: form.realName.trim(),
      roleId: form.roleId,
      deptId: form.deptId || 0,
      status: form.status,
    };
    if (modalMode.value === 'create') {
      payload.username = form.username.trim();
      payload.password = form.password;
      await systemApi.createUser(payload);
      message.success('用户已创建');
    } else if (editingId.value !== null) {
      if (form.password) {
        payload.password = form.password;
      }
      await systemApi.updateUser(editingId.value, payload);
      message.success('用户已更新');
    }
    modalOpen.value = false;
    await loadUsers();
    return true;
  } finally {
    saving.value = false;
  }
}

function remove(user: SystemUser) {
  Modal.confirm({
    title: '删除用户',
    content: `确认删除用户「${user.username}」？`,
    okText: '删除',
    okType: 'danger',
    cancelText: '取消',
    onOk: async () => {
      await systemApi.deleteUser(user.id);
      message.success('用户已删除');
      await loadUsers();
    },
  });
}

useAgentRuntime('system-users', {
  getContext: () => ({
    keyword: keyword.value || '',
    total: total.value,
    visibleUsers: users.value.slice(0, 5).map((item) => ({
      username: item.username,
      realName: item.realName,
      roleName: item.roleName,
      deptName: item.deptName,
      status: item.status === 1 ? '启用' : '禁用',
    })),
    modal: modalOpen.value ? modalMode.value : '',
  }),
  runStep: async (step: any, ctx: any) => {
    const params = step.params || {};
    const workflowParams = ctx?.params || {};
    if (step.type === 'form_fill') {
      if (params.form === 'user-filter') {
        if (params.field === 'keyword') {
          keyword.value = String(params.value ?? '');
          return { handled: true };
        }
        return false;
      }
      if (params.form === 'user-form') {
        const value = String(params.value ?? '');
        if (params.field === 'username') {
          form.username = value;
        } else if (params.field === 'real_name' || params.field === 'realName') {
          form.realName = value;
        } else if (params.field === 'password') {
          form.password = value;
        } else if (params.field === 'role') {
          await ensureOptions();
          const role = roles.value.find((item) => item.name === value || item.code === value);
          if (!role) {
            throw new Error(`未找到角色「${value}」`);
          }
          form.roleId = role.id;
        } else if (params.field === 'dept') {
          await ensureOptions();
          const dept = depts.value.find((item) => item.name === value || item.code === value);
          if (value && !dept) {
            throw new Error(`未找到部门「${value}」`);
          }
          form.deptId = dept?.id;
        } else if (params.field === 'status') {
          form.status = normalizeUserStatus(value);
        } else {
          return false;
        }
        return { handled: true };
      }
      return false;
    }
    if (step.type === 'click') {
      if (params.selector === 'user-search') {
        if ('keyword' in workflowParams) {
          keyword.value = String(workflowParams.keyword ?? '');
        }
        await search();
        return { handled: true, message: `已筛选用户，共 ${total.value} 位` };
      }
      if (params.selector === 'user-create') {
        await ensureOptions();
        openCreate();
        return { handled: true };
      }
      const editUsername = selectorSuffix(params.selector, 'user-edit-');
      if (editUsername !== null) {
        const record = await findUser(editUsername);
        openEdit(record);
        return { handled: true };
      }
      return false;
    }
    if (step.type === 'confirm') {
      if (params.selector === 'user-save') {
        await applyFormParams(workflowParams);
        const isCreate = modalMode.value === 'create';
        const username = form.username.trim();
        let tempPassword = '';
        if (isCreate && !form.password) {
          tempPassword = generateTempPassword();
          form.password = tempPassword;
        }
        const saved = await submit();
        if (!saved) {
          throw new Error('用户信息校验未通过，请检查必填项');
        }
        if (isCreate && tempPassword) {
          return {
            handled: true,
            message: `已新增用户「${username}」，初始密码：${tempPassword}（仅本次显示，请及时修改）`,
          };
        }
        return { handled: true, message: isCreate ? `已新增用户「${username}」` : `已更新用户「${username}」` };
      }
      const deleteUsername = selectorSuffix(params.selector, 'user-delete-');
      if (deleteUsername !== null) {
        const record = await findUser(deleteUsername);
        if (record.id === auth.userInfo?.userId) {
          throw new Error('不能删除当前登录账号');
        }
        await systemApi.deleteUser(record.id);
        message.success('用户已删除');
        await loadUsers();
        return { handled: true, message: `已删除用户「${deleteUsername}」` };
      }
      return false;
    }
    return false;
  },
});

onMounted(() => {
  void loadOptions();
  void loadUsers();
});
</script>

<template>
  <div class="page">
    <div class="page-header">
      <div>
        <h2 class="page-title">用户管理</h2>
        <div class="page-subtitle">平台登录账号、角色与部门归属（密码 bcrypt 存储，接口不回传凭据）</div>
      </div>
    </div>

    <div class="card card-pad">
      <div id="user-filter" class="toolbar">
        <a-input
          id="user-filter-keyword"
          v-model:value="keyword"
          allow-clear
          placeholder="按用户名或姓名搜索"
          style="width: 240px"
          @press-enter="search"
        >
          <template #prefix><SearchOutlined style="color: #94a3b8" /></template>
        </a-input>
        <a-button id="user-search" type="primary" @click="search">查询</a-button>
        <a-button v-if="auth.can('system:user:manage')" id="user-create" style="margin-left: auto" type="primary" @click="openCreate">
          <template #icon><PlusOutlined /></template>
          新增用户
        </a-button>
      </div>

      <a-table
        :columns="columns"
        :data-source="users"
        :loading="loading"
        :pagination="{
          current: page,
          pageSize,
          total,
          size: 'small',
          showTotal: (t: number) => `共 ${t} 条`,
        }"
        row-key="id"
        size="middle"
        @change="onTableChange"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.key === 'deptName'">
            {{ record.deptName || '—' }}
          </template>
          <template v-else-if="column.key === 'status'">
            <a-tag v-if="record.status === 1" color="green">启用</a-tag>
            <a-tag v-else color="default">禁用</a-tag>
          </template>
          <template v-else-if="column.key === 'createdAt'">
            <span class="muted">{{ formatLocal(record.createdAt, 'YYYY-MM-DD HH:mm') }}</span>
          </template>
          <template v-else-if="column.key === 'actions'">
            <a-space v-if="auth.can('system:user:manage')">
              <a-button :id="'user-edit-' + record.username" size="small" type="link" @click="openEdit(record)">
                编辑
              </a-button>
              <a-button
                :id="'user-delete-' + record.username"
                :disabled="record.id === auth.userInfo?.userId"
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
      :ok-button-props="{ id: 'user-save' }"
      :title="modalMode === 'create' ? '新增用户' : '编辑用户'"
      ok-text="保存"
      cancel-text="取消"
      @ok="submit"
    >
      <div id="user-form" class="form-grid">
        <label>
          <span>用户名</span>
          <a-input v-model:value="form.username" :disabled="modalMode === 'edit'" placeholder="3~32 位登录名" />
        </label>
        <label>
          <span>姓名</span>
          <a-input v-model:value="form.realName" placeholder="展示名称" />
        </label>
        <label>
          <span>角色</span>
          <a-select v-model:value="form.roleId" placeholder="请选择角色">
            <a-select-option v-for="role in roles" :key="role.id" :value="role.id">
              {{ role.name }}（{{ role.code }}）
            </a-select-option>
          </a-select>
        </label>
        <label>
          <span>所属部门</span>
          <a-select v-model:value="form.deptId" placeholder="请选择部门">
            <a-select-option :value="0">未分配</a-select-option>
            <a-select-option v-for="dept in depts" :key="dept.id" :value="dept.id">
              {{ dept.name }}
            </a-select-option>
          </a-select>
        </label>
        <label>
          <span>状态</span>
          <a-select v-model:value="form.status">
            <a-select-option :value="1">启用</a-select-option>
            <a-select-option :value="0">禁用</a-select-option>
          </a-select>
        </label>
        <label>
          <span>{{ modalMode === 'create' ? '密码（至少 6 位）' : '重置密码（留空不修改）' }}</span>
          <a-input-password v-model:value="form.password" autocomplete="new-password" placeholder="请输入密码" />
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
