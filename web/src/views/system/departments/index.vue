<script setup lang="ts">
import { PlusOutlined } from '@ant-design/icons-vue';
import { Modal, message } from 'ant-design-vue';
import { computed, onMounted, reactive, ref } from 'vue';

import type { DeptPayload, SystemDept } from '@/api/system';
import { systemApi } from '@/api/system';
import departmentsModule from '@/agent/modules/system-departments.js';
import { selectorSuffix, useAgentRuntime } from '@/agent/runtime.js';
import { registerModule } from '@/agent/toolRegistry.js';
import { useAuthStore } from '@/store/auth';
import { formatLocal } from '@/utils/time';

registerModule(departmentsModule);

const auth = useAuthStore();
const loading = ref(false);
const items = ref<SystemDept[]>([]);
const expandedKeys = ref<number[]>([]);

const tree = computed<SystemDept[]>(() => {
  const nodes = items.value.map((item) => ({ ...item, children: [] as SystemDept[] }));
  const byId = new Map(nodes.map((node) => [node.id, node]));
  const roots: SystemDept[] = [];
  for (const node of nodes) {
    const parent = node.parentId ? byId.get(node.parentId) : undefined;
    if (parent) {
      parent.children!.push(node);
    } else {
      roots.push(node);
    }
  }
  const prune = (list: SystemDept[]) => {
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

const parentOptions = computed(() => items.value);

const columns = [
  { title: '部门名称', dataIndex: 'name', key: 'name', width: 220 },
  { title: '编码', dataIndex: 'code', key: 'code', width: 130 },
  { title: '负责人', dataIndex: 'leader', key: 'leader', width: 120 },
  { title: '联系电话', dataIndex: 'phone', key: 'phone', width: 140 },
  { title: '排序', dataIndex: 'sort', key: 'sort', width: 70 },
  { title: '状态', dataIndex: 'status', key: 'status', width: 84 },
  { title: '用户数', dataIndex: 'userCount', key: 'userCount', width: 80 },
  { title: '创建时间', dataIndex: 'createdAt', key: 'createdAt', width: 150 },
  { title: '操作', key: 'actions', width: 130 },
];

const modalOpen = ref(false);
const modalMode = ref<'create' | 'edit'>('create');
const editingId = ref<number | null>(null);
const saving = ref(false);
const form = reactive<DeptPayload>({
  parentId: 0,
  name: '',
  code: '',
  leader: '',
  phone: '',
  sort: 1,
  status: 1,
});

async function load() {
  loading.value = true;
  try {
    const res = await systemApi.departments();
    items.value = res.items || [];
    expandedKeys.value = items.value.filter((item) => item.parentId === 0).map((item) => item.id);
  } finally {
    loading.value = false;
  }
}

function openCreate() {
  modalMode.value = 'create';
  editingId.value = null;
  form.parentId = items.value.find((item) => item.parentId === 0)?.id || 0;
  form.name = '';
  form.code = '';
  form.leader = '';
  form.phone = '';
  form.sort = (items.value.at(-1)?.sort || 0) + 1;
  form.status = 1;
  modalOpen.value = true;
}

function openEdit(record: SystemDept) {
  modalMode.value = 'edit';
  editingId.value = record.id;
  form.parentId = record.parentId;
  form.name = record.name;
  form.code = record.code;
  form.leader = record.leader;
  form.phone = record.phone;
  form.sort = record.sort;
  form.status = record.status;
  modalOpen.value = true;
}

async function submit() {
  if (!form.name.trim() || !form.code.trim()) {
    message.warning('请填写部门名称与编码');
    return false;
  }
  saving.value = true;
  try {
    const payload: DeptPayload = {
      parentId: Number(form.parentId) || 0,
      name: form.name.trim(),
      code: form.code.trim(),
      leader: form.leader.trim(),
      phone: form.phone.trim(),
      sort: Number(form.sort) || 0,
      status: form.status,
    };
    if (modalMode.value === 'create') {
      await systemApi.createDepartment(payload);
      message.success('部门已创建');
    } else if (editingId.value !== null) {
      await systemApi.updateDepartment(editingId.value, payload);
      message.success('部门已更新');
    }
    modalOpen.value = false;
    await load();
    return true;
  } finally {
    saving.value = false;
  }
}

function normalizeDeptStatus(value: unknown): number {
  const text = String(value ?? '').trim().toLowerCase();
  return text === '0' || text === 'false' || text === '禁用' ? 0 : 1;
}

function applyDeptFormParams(params: Record<string, any>) {
  if ('name' in params) {
    form.name = String(params.name ?? '');
  }
  if ('code' in params) {
    form.code = String(params.code ?? '');
  }
  if ('leader' in params) {
    form.leader = String(params.leader ?? '');
  }
  if ('phone' in params) {
    form.phone = String(params.phone ?? '');
  }
  if ('status' in params) {
    form.status = normalizeDeptStatus(params.status);
  }
  if ('sort' in params) {
    form.sort = Number(params.sort) || 0;
  }
}

async function findDept(name: string) {
  await load();
  const record = items.value.find((item) => item.name === name);
  if (!record) {
    throw new Error(`未找到部门「${name}」`);
  }
  return record;
}

function remove(record: SystemDept) {
  Modal.confirm({
    title: '删除部门',
    content: `确认删除部门「${record.name}」？存在下级部门或用户时无法删除。`,
    okText: '删除',
    okType: 'danger',
    cancelText: '取消',
    onOk: async () => {
      await systemApi.deleteDepartment(record.id);
      message.success('部门已删除');
      await load();
    },
  });
}

function onExpandedChange(keys: (number | string)[]) {
  expandedKeys.value = keys.map(Number);
}

useAgentRuntime('system-departments', {
  getContext: () => ({
    total: items.value.length,
    visibleDepartments: items.value.slice(0, 8).map((item) => ({
      name: item.name,
      code: item.code,
      leader: item.leader,
      userCount: item.userCount,
    })),
    modal: modalOpen.value ? modalMode.value : '',
  }),
  runStep: async (step: any, ctx: any) => {
    const params = step.params || {};
    const workflowParams = ctx?.params || {};
    if (step.type === 'form_fill') {
      if (params.form !== 'dept-form') {
        return false;
      }
      const value = String(params.value ?? '');
      if (params.field === 'name') {
        form.name = value;
        return { handled: true };
      }
      if (params.field === 'code') {
        form.code = value;
        return { handled: true };
      }
      if (params.field === 'leader') {
        form.leader = value;
        return { handled: true };
      }
      if (params.field === 'phone') {
        form.phone = value;
        return { handled: true };
      }
      if (params.field === 'status') {
        form.status = normalizeDeptStatus(value);
        return { handled: true };
      }
      return false;
    }
    if (step.type === 'click') {
      if (params.selector === 'dept-create') {
        openCreate();
        return { handled: true };
      }
      const editName = selectorSuffix(params.selector, 'dept-edit-');
      if (editName !== null) {
        const record = await findDept(editName);
        openEdit(record);
        return { handled: true };
      }
      return false;
    }
    if (step.type === 'confirm') {
      if (params.selector === 'dept-save') {
        applyDeptFormParams(workflowParams);
        const isCreate = modalMode.value === 'create';
        const deptName = form.name.trim();
        const saved = await submit();
        if (!saved) {
          throw new Error('部门信息校验未通过，请检查必填项');
        }
        return { handled: true, message: isCreate ? `已新增部门「${deptName}」` : `已更新部门「${deptName}」` };
      }
      const deleteName = selectorSuffix(params.selector, 'dept-delete-');
      if (deleteName !== null) {
        const record = await findDept(deleteName);
        await systemApi.deleteDepartment(record.id);
        message.success('部门已删除');
        await load();
        return { handled: true, message: `已删除部门「${deleteName}」` };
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
        <h2 class="page-title">部门管理</h2>
        <div class="page-subtitle">组织部门树与负责人信息；用户账号可归属到部门</div>
      </div>
      <a-button v-if="auth.can('system:dept:manage')" id="dept-create" type="primary" @click="openCreate">
        <template #icon><PlusOutlined /></template>
        新增部门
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
          <template v-if="column.key === 'code'">
            <span class="code-inline">{{ record.code }}</span>
          </template>
          <template v-else-if="column.key === 'status'">
            <a-tag v-if="record.status === 1" color="green">启用</a-tag>
            <a-tag v-else color="default">禁用</a-tag>
          </template>
          <template v-else-if="column.key === 'createdAt'">
            <span class="muted">{{ formatLocal(record.createdAt, 'YYYY-MM-DD HH:mm') }}</span>
          </template>
          <template v-else-if="column.key === 'actions'">
            <a-space v-if="auth.can('system:dept:manage')">
              <a-button :id="'dept-edit-' + record.name" size="small" type="link" @click="openEdit(record)">
                编辑
              </a-button>
              <a-button
                :id="'dept-delete-' + record.name"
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
      :ok-button-props="{ id: 'dept-save' }"
      :title="modalMode === 'create' ? '新增部门' : '编辑部门'"
      ok-text="保存"
      cancel-text="取消"
      @ok="submit"
    >
      <div id="dept-form" class="form-grid">
        <label>
          <span>上级部门</span>
          <a-select v-model:value="form.parentId">
            <a-select-option :value="0">顶级部门</a-select-option>
            <a-select-option
              v-for="item in parentOptions"
              :key="item.id"
              :value="item.id"
              :disabled="editingId === item.id"
            >
              {{ item.name }}
            </a-select-option>
          </a-select>
        </label>
        <label>
          <span>部门编码</span>
          <a-input v-model:value="form.code" placeholder="例如 QA" />
        </label>
        <label>
          <span>部门名称</span>
          <a-input v-model:value="form.name" placeholder="请输入部门名称" />
        </label>
        <label>
          <span>负责人</span>
          <a-input v-model:value="form.leader" placeholder="负责人姓名" />
        </label>
        <label>
          <span>联系电话</span>
          <a-input v-model:value="form.phone" placeholder="联系电话" />
        </label>
        <label>
          <span>排序</span>
          <a-input-number v-model:value="form.sort" :min="0" style="width: 100%" />
        </label>
        <label>
          <span>状态</span>
          <a-select v-model:value="form.status">
            <a-select-option :value="1">启用</a-select-option>
            <a-select-option :value="0">禁用</a-select-option>
          </a-select>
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
