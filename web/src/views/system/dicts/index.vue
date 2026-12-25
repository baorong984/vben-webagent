<script setup lang="ts">
import { PlusOutlined } from '@ant-design/icons-vue';
import { Modal, message } from 'ant-design-vue';
import { onMounted, reactive, ref } from 'vue';

import type { DictItem, DictType, DictItemPayload, DictTypePayload } from '@/api/system';
import { systemApi } from '@/api/system';
import dictsModule from '@/agent/modules/system-dicts.js';
import { selectorSuffix, useAgentRuntime } from '@/agent/runtime.js';
import { registerModule } from '@/agent/toolRegistry.js';
import { useAuthStore } from '@/store/auth';
import { formatLocal } from '@/utils/time';

registerModule(dictsModule);

const auth = useAuthStore();
const loadingTypes = ref(false);
const loadingItems = ref(false);
const dictTypes = ref<DictType[]>([]);
const activeType = ref<DictType | null>(null);
const items = ref<DictItem[]>([]);

const typeColumns = [
  { title: 'ID', dataIndex: 'id', key: 'id', width: 64 },
  { title: '字典编码', dataIndex: 'code', key: 'code', width: 160 },
  { title: '字典名称', dataIndex: 'name', key: 'name', width: 140 },
  { title: '字典项数', dataIndex: 'itemCount', key: 'itemCount', width: 90 },
  { title: '状态', dataIndex: 'status', key: 'status', width: 80 },
  { title: '备注', dataIndex: 'remark', key: 'remark', ellipsis: true },
  { title: '操作', key: 'actions', width: 200 },
];

const itemColumns = [
  { title: 'ID', dataIndex: 'id', key: 'id', width: 64 },
  { title: '标签', dataIndex: 'label', key: 'label', width: 140 },
  { title: '键值', dataIndex: 'value', key: 'value', width: 140 },
  { title: '排序', dataIndex: 'sort', key: 'sort', width: 70 },
  { title: '状态', dataIndex: 'status', key: 'status', width: 80 },
  { title: '备注', dataIndex: 'remark', key: 'remark', ellipsis: true },
  { title: '更新时间', dataIndex: 'updatedAt', key: 'updatedAt', width: 150 },
  { title: '操作', key: 'actions', width: 130 },
];

const typeModalOpen = ref(false);
const typeModalMode = ref<'create' | 'edit'>('create');
const editingTypeId = ref<number | null>(null);
const typeSaving = ref(false);
const typeForm = reactive<DictTypePayload>({ code: '', name: '', status: 1, remark: '' });

const itemModalOpen = ref(false);
const itemModalMode = ref<'create' | 'edit'>('create');
const editingItemId = ref<number | null>(null);
const itemSaving = ref(false);
const itemForm = reactive<DictItemPayload>({ label: '', value: '', sort: 1, status: 1, remark: '' });

async function loadTypes() {
  loadingTypes.value = true;
  try {
    const res = await systemApi.dictTypes();
    dictTypes.value = res.items || [];
    if (activeType.value) {
      activeType.value = dictTypes.value.find((item) => item.id === activeType.value?.id) || null;
    }
  } finally {
    loadingTypes.value = false;
  }
}

async function loadItems(typeId = activeType.value?.id) {
  if (!typeId) {
    items.value = [];
    return;
  }
  loadingItems.value = true;
  try {
    const res = await systemApi.dictItems(typeId);
    items.value = res.items || [];
  } finally {
    loadingItems.value = false;
  }
}

async function selectType(record: DictType) {
  activeType.value = record;
  await loadItems(record.id);
}

function openCreateType() {
  typeModalMode.value = 'create';
  editingTypeId.value = null;
  typeForm.code = '';
  typeForm.name = '';
  typeForm.status = 1;
  typeForm.remark = '';
  typeModalOpen.value = true;
}

function openEditType(record: DictType) {
  typeModalMode.value = 'edit';
  editingTypeId.value = record.id;
  typeForm.code = record.code;
  typeForm.name = record.name;
  typeForm.status = record.status;
  typeForm.remark = record.remark;
  typeModalOpen.value = true;
}

function normalizeDictStatus(value: unknown): number {
  const text = String(value ?? '').trim().toLowerCase();
  return text === '0' || text === 'false' || text === '禁用' ? 0 : 1;
}

async function submitType() {
  if (!typeForm.code.trim() || !typeForm.name.trim()) {
    message.warning('请填写字典编码与名称');
    return false;
  }
  typeSaving.value = true;
  try {
    const payload: DictTypePayload = {
      code: typeForm.code.trim(),
      name: typeForm.name.trim(),
      status: typeForm.status,
      remark: typeForm.remark.trim(),
    };
    if (typeModalMode.value === 'create') {
      await systemApi.createDictType(payload);
      message.success('字典类型已创建');
    } else if (editingTypeId.value !== null) {
      await systemApi.updateDictType(editingTypeId.value, payload);
      message.success('字典类型已更新');
    }
    typeModalOpen.value = false;
    await loadTypes();
    return true;
  } finally {
    typeSaving.value = false;
  }
}

function removeType(record: DictType) {
  Modal.confirm({
    title: '删除字典类型',
    content: `确认删除字典「${record.name}」及其全部字典项？`,
    okText: '删除',
    okType: 'danger',
    cancelText: '取消',
    onOk: async () => {
      await systemApi.deleteDictType(record.id);
      if (activeType.value?.id === record.id) {
        activeType.value = null;
        items.value = [];
      }
      message.success('字典类型已删除');
      await loadTypes();
    },
  });
}

function openCreateItem() {
  if (!activeType.value) {
    message.warning('请先选择字典类型');
    return;
  }
  itemModalMode.value = 'create';
  editingItemId.value = null;
  itemForm.label = '';
  itemForm.value = '';
  itemForm.sort = items.value.length + 1;
  itemForm.status = 1;
  itemForm.remark = '';
  itemModalOpen.value = true;
}

function openEditItem(record: DictItem) {
  itemModalMode.value = 'edit';
  editingItemId.value = record.id;
  itemForm.label = record.label;
  itemForm.value = record.value;
  itemForm.sort = record.sort;
  itemForm.status = record.status;
  itemForm.remark = record.remark;
  itemModalOpen.value = true;
}

async function submitItem() {
  if (!activeType.value) {
    return false;
  }
  if (!itemForm.label.trim() || !itemForm.value.trim()) {
    message.warning('请填写字典项标签与键值');
    return false;
  }
  itemSaving.value = true;
  try {
    const payload: DictItemPayload = {
      label: itemForm.label.trim(),
      value: itemForm.value.trim(),
      sort: Number(itemForm.sort) || 0,
      status: itemForm.status,
      remark: itemForm.remark.trim(),
    };
    if (itemModalMode.value === 'create') {
      await systemApi.createDictItem(activeType.value.id, payload);
      message.success('字典项已创建');
    } else if (editingItemId.value !== null) {
      await systemApi.updateDictItem(activeType.value.id, editingItemId.value, payload);
      message.success('字典项已更新');
    }
    itemModalOpen.value = false;
    await Promise.all([loadTypes(), loadItems()]);
    return true;
  } finally {
    itemSaving.value = false;
  }
}

function applyTypeFormParams(params: Record<string, any>) {
  if (typeModalMode.value === 'create' && 'code' in params) {
    typeForm.code = String(params.code ?? '');
  }
  if ('name' in params) {
    typeForm.name = String(params.name ?? '');
  }
  if ('remark' in params) {
    typeForm.remark = String(params.remark ?? '');
  }
  if ('status' in params) {
    typeForm.status = normalizeDictStatus(params.status);
  }
}

function applyItemFormParams(params: Record<string, any>) {
  if ('label' in params) {
    itemForm.label = String(params.label ?? '');
  }
  if ('value' in params) {
    itemForm.value = String(params.value ?? '');
  }
  if ('sort' in params) {
    itemForm.sort = Number(params.sort) || 0;
  }
  if ('remark' in params) {
    itemForm.remark = String(params.remark ?? '');
  }
  if ('status' in params) {
    itemForm.status = normalizeDictStatus(params.status);
  }
}

async function findDictType(code: string) {
  await loadTypes();
  const record = dictTypes.value.find((item) => item.code === code);
  if (!record) {
    throw new Error(`未找到字典类型「${code}」`);
  }
  return record;
}

function removeItem(record: DictItem) {
  if (!activeType.value) {
    return;
  }
  const typeId = activeType.value.id;
  Modal.confirm({
    title: '删除字典项',
    content: `确认删除字典项「${record.label}」？`,
    okText: '删除',
    okType: 'danger',
    cancelText: '取消',
    onOk: async () => {
      await systemApi.deleteDictItem(typeId, record.id);
      message.success('字典项已删除');
      await Promise.all([loadTypes(), loadItems()]);
    },
  });
}

useAgentRuntime('system-dicts', {
  getContext: () => ({
    typeCount: dictTypes.value.length,
    activeType: activeType.value ? `${activeType.value.name}（${activeType.value.code}）` : '',
    itemCount: items.value.length,
    visibleItems: items.value.slice(0, 6).map((item) => ({ label: item.label, value: item.value })),
    typeModal: typeModalOpen.value ? typeModalMode.value : '',
    itemModal: itemModalOpen.value ? itemModalMode.value : '',
  }),
  runStep: async (step: any, ctx: any) => {
    const params = step.params || {};
    const workflowParams = ctx?.params || {};
    if (step.type === 'form_fill') {
      if (params.form === 'dict-type-form') {
        const value = String(params.value ?? '');
        if (params.field === 'code') {
          typeForm.code = value;
        } else if (params.field === 'name') {
          typeForm.name = value;
        } else if (params.field === 'status') {
          typeForm.status = normalizeDictStatus(value);
        } else if (params.field === 'remark') {
          typeForm.remark = value;
        } else {
          return false;
        }
        return { handled: true };
      }
      if (params.form === 'dict-item-form') {
        const value = String(params.value ?? '');
        if (params.field === 'label') {
          itemForm.label = value;
        } else if (params.field === 'value') {
          itemForm.value = value;
        } else if (params.field === 'sort') {
          itemForm.sort = Number(value) || 0;
        } else if (params.field === 'status') {
          itemForm.status = normalizeDictStatus(value);
        } else if (params.field === 'remark') {
          itemForm.remark = value;
        } else {
          return false;
        }
        return { handled: true };
      }
      return false;
    }
    if (step.type === 'click') {
      if (params.selector === 'dict-type-create') {
        openCreateType();
        return { handled: true };
      }
      if (params.selector === 'dict-item-create') {
        if (!activeType.value) {
          throw new Error('请先选择字典类型');
        }
        openCreateItem();
        return { handled: true };
      }
      const viewCode = selectorSuffix(params.selector, 'dict-type-view-');
      if (viewCode !== null) {
        const record = await findDictType(viewCode);
        await selectType(record);
        return { handled: true, message: `已选择字典类型「${record.name}」` };
      }
      return false;
    }
    if (step.type === 'confirm') {
      if (params.selector === 'dict-type-save') {
        applyTypeFormParams(workflowParams);
        const isCreate = typeModalMode.value === 'create';
        const typeCode = typeForm.code.trim();
        const saved = await submitType();
        if (!saved) {
          throw new Error('字典类型信息校验未通过，请检查必填项');
        }
        return { handled: true, message: isCreate ? `已新增字典类型「${typeCode}」` : `已更新字典类型「${typeCode}」` };
      }
      if (params.selector === 'dict-item-save') {
        if (!activeType.value) {
          throw new Error('请先选择字典类型');
        }
        applyItemFormParams(workflowParams);
        const isCreate = itemModalMode.value === 'create';
        const label = itemForm.label.trim();
        const saved = await submitItem();
        if (!saved) {
          throw new Error('字典项信息校验未通过，请检查必填项');
        }
        return { handled: true, message: isCreate ? `已新增字典项「${label}」` : `已更新字典项「${label}」` };
      }
      const deleteCode = selectorSuffix(params.selector, 'dict-type-delete-');
      if (deleteCode !== null) {
        const record = await findDictType(deleteCode);
        await systemApi.deleteDictType(record.id);
        if (activeType.value?.id === record.id) {
          activeType.value = null;
          items.value = [];
        }
        message.success('字典类型已删除');
        await loadTypes();
        return { handled: true, message: `已删除字典类型「${deleteCode}」` };
      }
      return false;
    }
    return false;
  },
});

onMounted(async () => {
  await loadTypes();
  if (dictTypes.value.length && !activeType.value) {
    await selectType(dictTypes.value[0]);
  }
});
</script>

<template>
  <div class="page">
    <div class="page-header">
      <div>
        <h2 class="page-title">字典管理</h2>
        <div class="page-subtitle">维护工单状态、优先级、分类与客户区域等数据字典</div>
      </div>
      <a-button v-if="auth.can('system:dict:manage')" id="dict-type-create" type="primary" @click="openCreateType">
        <template #icon><PlusOutlined /></template>
        新增字典类型
      </a-button>
    </div>

    <div class="card card-pad">
      <div class="section-title">字典类型</div>
      <a-table
        :columns="typeColumns"
        :data-source="dictTypes"
        :custom-row="(record: DictType) => ({ onClick: () => selectType(record), style: { cursor: 'pointer' } })"
        :loading="loadingTypes"
        :pagination="false"
        :row-class-name="(record: DictType) => (activeType?.id === record.id ? 'active-dict-row' : '')"
        row-key="id"
        size="middle"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.key === 'code'">
            <span class="code-inline">{{ record.code }}</span>
          </template>
          <template v-else-if="column.key === 'status'">
            <a-tag v-if="record.status === 1" color="green">启用</a-tag>
            <a-tag v-else color="default">禁用</a-tag>
          </template>
          <template v-else-if="column.key === 'actions'">
            <a-space v-if="auth.can('system:dict:manage')" @click.stop>
              <a-button :id="'dict-type-view-' + record.code" size="small" type="link" @click.stop="selectType(record)">
                字典项
              </a-button>
              <a-button size="small" type="link" @click.stop="openEditType(record)">编辑</a-button>
              <a-button
                :id="'dict-type-delete-' + record.code"
                danger
                size="small"
                type="link"
                @click.stop="removeType(record)"
              >
                删除
              </a-button>
            </a-space>
            <span v-else class="muted">只读</span>
          </template>
        </template>
      </a-table>

      <div class="section-title items-title">
        <span>
          字典项
          <a-tag v-if="activeType" :bordered="false" color="blue">{{ activeType.name }}（{{ activeType.code }}）</a-tag>
        </span>
        <a-button
          v-if="auth.can('system:dict:manage')"
          id="dict-item-create"
          :disabled="!activeType"
          type="primary"
          ghost
          @click="openCreateItem"
        >
          <template #icon><PlusOutlined /></template>
          新增字典项
        </a-button>
      </div>
      <a-empty v-if="!activeType" description="请先选择字典类型" />
      <a-table
        v-else
        :columns="itemColumns"
        :data-source="items"
        :loading="loadingItems"
        :pagination="false"
        row-key="id"
        size="middle"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.key === 'status'">
            <a-tag v-if="record.status === 1" color="green">启用</a-tag>
            <a-tag v-else color="default">禁用</a-tag>
          </template>
          <template v-else-if="column.key === 'updatedAt'">
            <span class="muted">{{ formatLocal(record.updatedAt, 'YYYY-MM-DD HH:mm') }}</span>
          </template>
          <template v-else-if="column.key === 'actions'">
            <a-space v-if="auth.can('system:dict:manage')">
              <a-button size="small" type="link" @click="openEditItem(record)">编辑</a-button>
              <a-button danger size="small" type="link" @click="removeItem(record)">删除</a-button>
            </a-space>
            <span v-else class="muted">只读</span>
          </template>
        </template>
      </a-table>
    </div>

    <a-modal
      v-model:open="typeModalOpen"
      :confirm-loading="typeSaving"
      :ok-button-props="{ id: 'dict-type-save' }"
      :title="typeModalMode === 'create' ? '新增字典类型' : '编辑字典类型'"
      ok-text="保存"
      cancel-text="取消"
      @ok="submitType"
    >
      <div id="dict-type-form" class="form-grid">
        <label>
          <span>字典编码</span>
          <a-input v-model:value="typeForm.code" placeholder="例如 ticket_status" />
        </label>
        <label>
          <span>字典名称</span>
          <a-input v-model:value="typeForm.name" placeholder="例如 工单状态" />
        </label>
        <label>
          <span>状态</span>
          <a-select v-model:value="typeForm.status">
            <a-select-option :value="1">启用</a-select-option>
            <a-select-option :value="0">禁用</a-select-option>
          </a-select>
        </label>
        <label>
          <span>备注</span>
          <a-input v-model:value="typeForm.remark" placeholder="备注信息" />
        </label>
      </div>
    </a-modal>

    <a-modal
      v-model:open="itemModalOpen"
      :confirm-loading="itemSaving"
      :ok-button-props="{ id: 'dict-item-save' }"
      :title="itemModalMode === 'create' ? '新增字典项' : '编辑字典项'"
      ok-text="保存"
      cancel-text="取消"
      @ok="submitItem"
    >
      <div id="dict-item-form" class="form-grid">
        <label>
          <span>标签</span>
          <a-input v-model:value="itemForm.label" placeholder="展示名称" />
        </label>
        <label>
          <span>键值</span>
          <a-input v-model:value="itemForm.value" placeholder="实际取值" />
        </label>
        <label>
          <span>排序</span>
          <a-input-number v-model:value="itemForm.sort" :min="0" style="width: 100%" />
        </label>
        <label>
          <span>状态</span>
          <a-select v-model:value="itemForm.status">
            <a-select-option :value="1">启用</a-select-option>
            <a-select-option :value="0">禁用</a-select-option>
          </a-select>
        </label>
        <label class="full">
          <span>备注</span>
          <a-input v-model:value="itemForm.remark" placeholder="备注信息" />
        </label>
      </div>
    </a-modal>
  </div>
</template>

<style scoped>
.items-title {
  margin-top: 20px;
}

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

.form-grid .full {
  grid-column: 1 / -1;
}

:deep(.active-dict-row) {
  background: #eff6ff;
}
</style>
