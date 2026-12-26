<script setup lang="ts">
import { PlusOutlined, SearchOutlined } from '@ant-design/icons-vue';
import { Modal, message } from 'ant-design-vue';
import { onMounted, reactive, ref } from 'vue';

import type { SettingItem } from '@/api/system';
import { systemApi } from '@/api/system';
import settingsModule from '@/agent/modules/system-settings.js';
import { selectorSuffix, useAgentRuntime } from '@/agent/runtime.js';
import { registerModule } from '@/agent/toolRegistry.js';
import { useAuthStore } from '@/store/auth';

registerModule(settingsModule);

const auth = useAuthStore();
const loading = ref(false);
const items = ref<SettingItem[]>([]);
const filterKeyword = ref('');
const filterGroup = ref<string | undefined>(undefined);

const modalOpen = ref(false);
const modalMode = ref<'create' | 'edit'>('create');
const editingId = ref<number | null>(null);
const editingBuiltin = ref(false);
const saving = ref(false);
const form = reactive({
  paramKey: '',
  paramName: '',
  paramValue: '',
  groupName: 'assistant',
  valueType: 'string' as 'string' | 'number' | 'boolean',
  remark: '',
});

const groupLabel: Record<string, string> = {
  security: '安全策略',
  assistant: '智能助手',
  mcp: 'MCP 服务',
  ui: '界面展示',
};

const columns = [
  { title: '参数键名', dataIndex: 'paramKey', key: 'paramKey', width: 250 },
  { title: '参数名称', dataIndex: 'paramName', key: 'paramName', width: 170 },
  { title: '当前值', dataIndex: 'paramValue', key: 'paramValue', width: 120 },
  { title: '分组', dataIndex: 'groupName', key: 'groupName', width: 96 },
  { title: '类型', dataIndex: 'valueType', key: 'valueType', width: 84 },
  { title: '说明', dataIndex: 'remark', key: 'remark', ellipsis: true },
  { title: '操作', key: 'actions', width: 120 },
];

async function load() {
  loading.value = true;
  try {
    const res = await systemApi.settings({
      keyword: filterKeyword.value.trim() || undefined,
      groupName: filterGroup.value || undefined,
    });
    items.value = res.items || [];
  } finally {
    loading.value = false;
  }
}

function openCreate() {
  modalMode.value = 'create';
  editingId.value = null;
  editingBuiltin.value = false;
  form.paramKey = '';
  form.paramName = '';
  form.paramValue = '';
  form.groupName = 'assistant';
  form.valueType = 'string';
  form.remark = '';
  modalOpen.value = true;
}

function openEdit(record: SettingItem) {
  modalMode.value = 'edit';
  editingId.value = record.id;
  editingBuiltin.value = record.builtin;
  form.paramKey = record.paramKey;
  form.paramName = record.paramName;
  form.paramValue = record.paramValue;
  form.groupName = record.groupName;
  form.valueType = record.valueType;
  form.remark = record.remark;
  modalOpen.value = true;
}

async function submit() {
  if (!form.paramKey.trim() || !form.paramName.trim()) {
    message.warning('请填写参数键名与名称');
    return false;
  }
  saving.value = true;
  try {
    if (modalMode.value === 'create') {
      await systemApi.createSetting({ ...form });
      message.success('参数已新增');
    } else if (editingId.value !== null) {
      await systemApi.updateSetting(editingId.value, {
        paramName: form.paramName,
        paramValue: form.paramValue,
        groupName: form.groupName,
        valueType: form.valueType,
        remark: form.remark,
      });
      message.success('参数已更新');
    }
    modalOpen.value = false;
    await load();
    return true;
  } finally {
    saving.value = false;
  }
}

function remove(record: SettingItem) {
  Modal.confirm({
    title: '删除参数',
    content: `确认删除自定义参数「${record.paramKey}」？`,
    okText: '删除',
    okType: 'danger',
    cancelText: '取消',
    onOk: async () => {
      await systemApi.deleteSetting(record.id);
      message.success('参数已删除');
      await load();
    },
  });
}

useAgentRuntime('system-settings', {
  getContext: () => ({ count: items.value.length, groupName: filterGroup.value || '' }),
  runStep: async (step: any, ctx: any) => {
    const params = step.params || {};
    const wp = ctx?.params || {};
    if (step.type === 'form_fill') {
      const val = String(params.value ?? '');
      if (params.form === 'setting-filter') {
        if (params.field === 'keyword') filterKeyword.value = val;
        else if (params.field === 'group_name') filterGroup.value = val || undefined;
        else return false;
        return { handled: true };
      }
      if (params.form === 'setting-form' && params.field === 'param_value') {
        form.paramValue = val;
        return { handled: true };
      }
    }
    if (step.type === 'click') {
      if (params.selector === 'setting-search') {
        if ('keyword' in wp) filterKeyword.value = String(wp.keyword ?? '');
        if ('group_name' in wp) filterGroup.value = wp.group_name ? String(wp.group_name) : undefined;
        await load();
        return { handled: true, message: `已查询 ${items.value.length} 项系统参数` };
      }
      const key = selectorSuffix(params.selector, 'setting-edit-');
      if (key !== null) {
        await load();
        const found = items.value.find((it) => it.paramKey === key);
        if (!found) throw new Error(`未找到参数：${key}`);
        openEdit(found);
        return { handled: true };
      }
    }
    if (step.type === 'confirm' && params.selector === 'setting-save') {
      const okSave = await submit();
      if (!okSave) throw new Error('参数值校验未通过');
      return { handled: true, message: `已更新参数 ${form.paramKey} = ${form.paramValue}` };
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
        <h2 class="page-title">参数设置</h2>
        <div class="page-subtitle">集中治理安全策略、删除审批开关、MCP 写操作策略与界面提示开关（实时生效，无需重启网关）</div>
      </div>
      <a-button v-if="auth.can('system:setting:manage')" id="setting-create" type="primary" @click="openCreate">
        <template #icon><PlusOutlined /></template>
        新增参数
      </a-button>
    </div>

    <div class="card card-pad">
      <div id="setting-filter" class="toolbar">
        <a-input v-model:value="filterKeyword" allow-clear placeholder="键名 / 名称 / 说明" style="width: 240px" @press-enter="load">
          <template #prefix><SearchOutlined style="color: #94a3b8" /></template>
        </a-input>
        <a-select v-model:value="filterGroup" allow-clear placeholder="参数分组" style="width: 120px">
          <a-select-option v-for="(label, key) in groupLabel" :key="key" :value="key">{{ label }}</a-select-option>
        </a-select>
        <a-button id="setting-search" type="primary" @click="load">查询</a-button>
      </div>

      <a-table
        :columns="columns"
        :data-source="items"
        :loading="loading"
        :pagination="false"
        row-key="id"
        size="middle"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.key === 'paramKey'">
            <span class="mono">{{ record.paramKey }}</span>
            <a-tag v-if="record.builtin" color="blue" :bordered="false" style="margin-left: 6px">内置</a-tag>
          </template>
          <template v-else-if="column.key === 'paramValue'">
            <a-tag v-if="record.valueType === 'boolean'" :color="record.paramValue === 'true' ? 'green' : 'default'">
              {{ record.paramValue === 'true' ? '开启' : '关闭' }}
            </a-tag>
            <span v-else class="mono">{{ record.paramValue }}</span>
          </template>
          <template v-else-if="column.key === 'groupName'">
            <a-tag :bordered="false">{{ groupLabel[record.groupName] || record.groupName }}</a-tag>
          </template>
          <template v-else-if="column.key === 'actions'">
            <a-space v-if="auth.can('system:setting:manage')">
              <a-button :id="'setting-edit-' + record.paramKey" size="small" type="link" @click="openEdit(record)">
                编辑
              </a-button>
              <a-button v-if="!record.builtin" danger size="small" type="link" @click="remove(record)">删除</a-button>
            </a-space>
            <span v-else class="muted">只读</span>
          </template>
        </template>
      </a-table>
    </div>

    <a-modal
      v-model:open="modalOpen"
      :confirm-loading="saving"
      :ok-button-props="{ id: 'setting-save' }"
      :title="modalMode === 'create' ? '新增参数' : `编辑参数 · ${form.paramKey}`"
      ok-text="保存"
      cancel-text="取消"
      width="560px"
      @ok="submit"
    >
      <div id="setting-form" class="form-grid">
        <label class="full">
          <span>参数键名</span>
          <a-input v-model:value="form.paramKey" :disabled="modalMode === 'edit'" placeholder="如 assistant.timeout_s" />
        </label>
        <label>
          <span>参数名称</span>
          <a-input v-model:value="form.paramName" placeholder="参数中文名称" />
        </label>
        <label>
          <span>分组</span>
          <a-select v-model:value="form.groupName">
            <a-select-option v-for="(label, key) in groupLabel" :key="key" :value="key">{{ label }}</a-select-option>
          </a-select>
        </label>
        <label>
          <span>值类型</span>
          <a-select v-model:value="form.valueType" :disabled="editingBuiltin">
            <a-select-option value="string">string</a-select-option>
            <a-select-option value="number">number</a-select-option>
            <a-select-option value="boolean">boolean</a-select-option>
          </a-select>
        </label>
        <label>
          <span>参数值</span>
          <a-select v-if="form.valueType === 'boolean'" v-model:value="form.paramValue">
            <a-select-option value="true">true（开启）</a-select-option>
            <a-select-option value="false">false（关闭）</a-select-option>
          </a-select>
          <a-input v-else v-model:value="form.paramValue" placeholder="请输入参数值" />
        </label>
        <label class="full">
          <span>说明</span>
          <a-textarea v-model:value="form.remark" :rows="2" placeholder="用途与取值说明" />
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

.form-grid .full {
  grid-column: 1 / -1;
}
</style>
