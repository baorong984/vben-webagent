<script setup lang="ts">
import { ApiOutlined, PlusOutlined, ReloadOutlined, ThunderboltOutlined } from '@ant-design/icons-vue';
import { Modal, message } from 'ant-design-vue';
import { onMounted, reactive, ref } from 'vue';

import type { ForwarderHealth, ModelProfile } from '@/api/control';
import { controlApi } from '@/api/control';
import modelProfilesModule from '@/agent/modules/model-profiles.js';
import { selectorSuffix, useAgentRuntime } from '@/agent/runtime.js';
import { registerModule } from '@/agent/toolRegistry.js';
import { formatLocal } from '@/utils/time';

registerModule(modelProfilesModule);

const loading = ref(false);
const saving = ref(false);
const profiles = ref<ModelProfile[]>([]);
const health = ref<ForwarderHealth | null>(null);
const healthLoading = ref(false);

const modalOpen = ref(false);
const modalMode = ref<'create' | 'edit'>('create');
const editingId = ref<number | null>(null);
const form = reactive({
  name: '',
  base_url: 'http://127.0.0.1:18200/v1',
  model: '',
  api_key: '',
  active: false,
});

const columns = [
  { title: '名称', dataIndex: 'name', key: 'name', width: 150 },
  { title: '模型', dataIndex: 'model', key: 'model', width: 170 },
  { title: 'Base URL', dataIndex: 'base_url', key: 'base_url', ellipsis: true },
  { title: 'API Key', key: 'api_key', width: 110 },
  { title: '状态', key: 'active', width: 90 },
  { title: '更新时间', dataIndex: 'updated_at', key: 'updated_at', width: 160 },
  { title: '操作', key: 'actions', width: 190 },
];

async function loadProfiles() {
  loading.value = true;
  try {
    const res = await controlApi.models();
    profiles.value = res.items || [];
  } finally {
    loading.value = false;
  }
}

async function checkHealth() {
  healthLoading.value = true;
  try {
    health.value = await controlApi.forwarderHealth();
  } finally {
    healthLoading.value = false;
  }
}

function openCreate() {
  modalMode.value = 'create';
  editingId.value = null;
  form.name = '';
  form.base_url = 'http://127.0.0.1:18200/v1';
  form.model = '';
  form.api_key = '';
  form.active = false;
  modalOpen.value = true;
}

function openEdit(profile: ModelProfile) {
  modalMode.value = 'edit';
  editingId.value = profile.id;
  form.name = profile.name;
  form.base_url = profile.base_url;
  form.model = profile.model;
  form.api_key = '';
  form.active = profile.active;
  modalOpen.value = true;
}

async function submit() {
  if (!form.name.trim() || !form.base_url.trim() || !form.model.trim()) {
    message.warning('名称、Base URL 与模型不能为空');
    return false;
  }
  saving.value = true;
  try {
    const payload: {
      name: string;
      base_url: string;
      model: string;
      active: boolean;
      api_key?: string;
    } = {
      name: form.name.trim(),
      base_url: form.base_url.trim(),
      model: form.model.trim(),
      active: form.active,
    };
    if (form.api_key) {
      payload.api_key = form.api_key;
    }
    if (modalMode.value === 'create') {
      await controlApi.createModel(payload);
      message.success('档位已创建');
    } else if (editingId.value !== null) {
      await controlApi.updateModel(editingId.value, payload);
      message.success('档位已更新');
    }
    modalOpen.value = false;
    await loadProfiles();
    return true;
  } finally {
    saving.value = false;
  }
}

function applyProfileFormParams(params: Record<string, any>) {
  if ('name' in params) {
    form.name = String(params.name ?? '');
  }
  if ('model' in params) {
    form.model = String(params.model ?? '');
  }
  if ('base_url' in params && params.base_url) {
    form.base_url = String(params.base_url);
  }
}

async function findProfile(name: string) {
  await loadProfiles();
  const record = profiles.value.find((item) => item.name === name);
  if (!record) {
    throw new Error(`未找到模型档位「${name}」`);
  }
  return record;
}

async function activate(profile: ModelProfile) {
  await controlApi.activateModel(profile.id);
  message.success(`已启用档位 ${profile.name}`);
  await loadProfiles();
}

function remove(profile: ModelProfile) {
  Modal.confirm({
    title: '删除模型档位',
    content: `确认删除档位「${profile.name}」？`,
    okText: '删除',
    okType: 'danger',
    cancelText: '取消',
    onOk: async () => {
      await controlApi.deleteModel(profile.id);
      await loadProfiles();
    },
  });
}

useAgentRuntime('model-profiles', {
  getContext: () => ({
    profiles: profiles.value.map((item) => ({
      name: item.name,
      model: item.model,
      active: item.active,
      hasApiKey: item.has_api_key,
    })),
    forwarder: health.value
      ? {
          reachable: health.value.reachable,
          model: health.value.forwarder?.model || '',
          profile: health.value.forwarder?.profile || '',
        }
      : undefined,
    modal: modalOpen.value ? modalMode.value : '',
  }),
  runStep: async (step: any, ctx: any) => {
    const params = step.params || {};
    const workflowParams = ctx?.params || {};
    if (step.type === 'form_fill') {
      if (params.form !== 'model-profile-form') {
        return false;
      }
      const value = String(params.value ?? '');
      if (params.field === 'name') {
        form.name = value;
        return { handled: true };
      }
      if (params.field === 'model') {
        form.model = value;
        return { handled: true };
      }
      if (params.field === 'base_url') {
        form.base_url = value;
        return { handled: true };
      }
      return false;
    }
    if (step.type === 'click') {
      if (params.selector === 'model-profile-create') {
        openCreate();
        return { handled: true };
      }
      if (params.selector === 'model-health-check') {
        await checkHealth();
        const current = health.value;
        if (!current) {
          return { handled: true, message: '已执行转发器检查，但未取得结果' };
        }
        return {
          handled: true,
          message: current.reachable
            ? `转发器可达${current.forwarder?.model ? `，当前模型 ${current.forwarder.model}` : ''}`
            : `转发器不可达${current.error ? `：${current.error}` : ''}`,
        };
      }
      const activateName = selectorSuffix(params.selector, 'model-profile-activate-');
      if (activateName !== null) {
        const profile = await findProfile(activateName);
        if (profile.active) {
          return { handled: true, message: `档位「${activateName}」已是启用状态` };
        }
        await activate(profile);
        return { handled: true, message: `已启用模型档位「${activateName}」` };
      }
      return false;
    }
    if (step.type === 'confirm' && params.selector === 'model-profile-save') {
      applyProfileFormParams(workflowParams);
      const isCreate = modalMode.value === 'create';
      const profileName = form.name.trim();
      const saved = await submit();
      if (!saved) {
        throw new Error('模型档位信息校验未通过，请填写名称、Base URL 与模型');
      }
      return { handled: true, message: isCreate ? `已新增模型档位「${profileName}」` : `已更新模型档位「${profileName}」` };
    }
    return false;
  },
});

onMounted(() => {
  void loadProfiles();
  void checkHealth();
});
</script>

<template>
  <div class="page">
    <div class="page-header">
      <div>
        <h2 class="page-title">模型与转发</h2>
        <div class="page-subtitle">
          模型档位登记与转发器探活。浏览器零密钥：真实转发档位由 lab / forwarder 的服务端环境变量生效，此处用于统一登记与对照
        </div>
      </div>
      <a-space>
        <a-button id="model-health-check" :loading="healthLoading" @click="checkHealth">
          <template #icon><ThunderboltOutlined /></template>
          检查转发器
        </a-button>
        <a-button :loading="loading" @click="loadProfiles">
          <template #icon><ReloadOutlined /></template>
          刷新
        </a-button>
      </a-space>
    </div>

    <a-alert
      v-if="health"
      :message="
        health.reachable
          ? `转发器可达${health.forwarder?.model ? ' · 当前模型 ' + health.forwarder.model : ''}${health.forwarder?.profile ? ' · 档位 ' + health.forwarder.profile : ''}`
          : `转发器不可达${health.error ? '：' + health.error : ''}`
      "
      :type="health.reachable ? 'success' : 'warning'"
      class="health-alert"
      show-icon
    />

    <div class="card card-pad">
      <div class="toolbar">
        <a-button id="model-profile-create" type="primary" @click="openCreate">
          <template #icon><PlusOutlined /></template>
          新增档位
        </a-button>
        <span class="muted tip">
          API Key 只写不读：列表仅返回是否已配置；编辑时留空表示保持原值
        </span>
      </div>
      <a-table
        :columns="columns"
        :data-source="profiles"
        :loading="loading"
        :pagination="false"
        row-key="id"
        size="middle"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.key === 'name'">
            <a-space>
              <ApiOutlined style="color: #2563eb" />
              <span style="font-weight: 550">{{ record.name }}</span>
            </a-space>
          </template>
          <template v-else-if="column.key === 'api_key'">
            <a-tag v-if="record.has_api_key" color="green" :bordered="false">已配置</a-tag>
            <a-tag v-else :bordered="false">未配置</a-tag>
          </template>
          <template v-else-if="column.key === 'active'">
            <a-tag v-if="record.active" color="blue">启用中</a-tag>
            <span v-else class="muted">停用</span>
          </template>
          <template v-else-if="column.key === 'updated_at'">
            <span class="muted">{{ formatLocal(record.updated_at, 'YYYY-MM-DD HH:mm') }}</span>
          </template>
          <template v-else-if="column.key === 'actions'">
            <a-space>
              <a-button size="small" type="link" @click="openEdit(record)">编辑</a-button>
              <a-button v-if="!record.active" :id="'model-profile-activate-' + record.name" size="small" type="link" @click="activate(record)">
                启用
              </a-button>
              <a-button danger size="small" type="link" @click="remove(record)">删除</a-button>
            </a-space>
          </template>
        </template>
      </a-table>
    </div>

    <a-modal
      v-model:open="modalOpen"
      :confirm-loading="saving"
      :ok-button-props="{ id: 'model-profile-save' }"
      :title="modalMode === 'create' ? '新增模型档位' : '编辑模型档位'"
      ok-text="保存"
      cancel-text="取消"
      @ok="submit"
    >
      <div id="model-profile-form" class="form-grid">
        <label>
          <span>档位名称</span>
          <a-input v-model:value="form.name" placeholder="例如 remote27b" />
        </label>
        <label>
          <span>模型名</span>
          <a-input v-model:value="form.model" placeholder="例如 qwen3.8-27b" />
        </label>
        <label class="full">
          <span>Base URL</span>
          <a-input v-model:value="form.base_url" placeholder="http://127.0.0.1:18200/v1" />
        </label>
        <label class="full">
          <span>API Key（只写，编辑时留空表示不修改）</span>
          <a-input-password
            v-model:value="form.api_key"
            autocomplete="new-password"
            placeholder="请输入模型服务密钥"
          />
        </label>
        <label class="switch-row full">
          <span>设为启用档位</span>
          <a-switch
            :checked="form.active"
            @change="(checked: boolean | string | number) => (form.active = Boolean(checked))"
          />
        </label>
      </div>
    </a-modal>
  </div>
</template>

<style scoped>
.health-alert {
  margin-bottom: 14px;
}

.tip {
  font-size: 12px;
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

.switch-row {
  flex-direction: row !important;
  align-items: center;
  justify-content: space-between;
}
</style>
