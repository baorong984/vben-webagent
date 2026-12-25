<script setup lang="ts">
import { PlusOutlined, SearchOutlined } from '@ant-design/icons-vue';
import { Modal, message } from 'ant-design-vue';
import { onMounted, reactive, ref } from 'vue';

import type { CustomerInput, CustomerItem } from '@/api/business';
import { businessApi, CUSTOMER_REGIONS } from '@/api/business';
import customersModule from '@/agent/modules/customers.js';
import { selectorSuffix, useAgentRuntime } from '@/agent/runtime.js';
import { registerModule } from '@/agent/toolRegistry.js';
import { useAuthStore } from '@/store/auth';

registerModule(customersModule);

const auth = useAuthStore();
const loading = ref(false);
const customers = ref<CustomerItem[]>([]);
const total = ref(0);
const page = ref(1);
const pageSize = ref(10);
const filterKeyword = ref('');
const filterRegion = ref<string | undefined>(undefined);

const modalOpen = ref(false);
const modalMode = ref<'create' | 'edit'>('create');
const editingId = ref<number | null>(null);
const saving = ref(false);
const form = reactive<CustomerInput>({ name: '', region: '华东', contactPhone: '' });

const columns = [
  { title: 'ID', dataIndex: 'id', key: 'id', width: 70 },
  { title: '客户名称', dataIndex: 'name', key: 'name', ellipsis: true },
  { title: '所属区域', dataIndex: 'region', key: 'region', width: 100 },
  { title: '联系电话', dataIndex: 'contactPhone', key: 'contactPhone', width: 140 },
  { title: '关联工单数', dataIndex: 'ticketCount', key: 'ticketCount', width: 100 },
  { title: '操作', key: 'actions', width: 130 },
];

async function load(targetPage = page.value) {
  loading.value = true;
  try {
    const res = await businessApi.customers({
      page: targetPage,
      pageSize: pageSize.value,
      keyword: filterKeyword.value.trim() || undefined,
      region: filterRegion.value || undefined,
    });
    customers.value = res.items || [];
    total.value = res.total || 0;
    page.value = res.page || targetPage;
  } finally {
    loading.value = false;
  }
}

async function search() {
  page.value = 1;
  await load(1);
}

function applyFilterParams(params: Record<string, any>) {
  if ('keyword' in params) {
    filterKeyword.value = String(params.keyword ?? '');
  }
  if ('region' in params) {
    filterRegion.value = String(params.region || '') || undefined;
  }
}

function applyFormParams(params: Record<string, any>) {
  if (modalMode.value === 'create' && 'name' in params) {
    form.name = String(params.name ?? '');
  }
  if ('region' in params) {
    form.region = String(params.region || '');
  }
  if ('contact_phone' in params) {
    form.contactPhone = String(params.contact_phone ?? '');
  } else if ('contactPhone' in params) {
    form.contactPhone = String(params.contactPhone ?? '');
  }
}

async function findCustomer(name: string) {
  await load(1);
  let record = customers.value.find((item) => item.name === name);
  if (!record) {
    filterKeyword.value = name;
    filterRegion.value = undefined;
    await load(1);
    record = customers.value.find((item) => item.name === name);
  }
  if (!record) {
    throw new Error(`未找到客户「${name}」`);
  }
  return record;
}

function onPageChange(targetPage: number, size: number) {
  pageSize.value = size;
  void load(targetPage);
}

function openCreate() {
  modalMode.value = 'create';
  editingId.value = null;
  form.name = '';
  form.region = '华东';
  form.contactPhone = '';
  modalOpen.value = true;
}

function openEdit(record: CustomerItem) {
  modalMode.value = 'edit';
  editingId.value = record.id;
  form.name = record.name;
  form.region = record.region;
  form.contactPhone = record.contactPhone;
  modalOpen.value = true;
}

async function submit() {
  if (!form.name.trim()) {
    message.warning('请填写客户名称');
    return false;
  }
  if (!form.region.trim()) {
    message.warning('请选择所属区域');
    return false;
  }
  saving.value = true;
  try {
    const payload: CustomerInput = {
      name: form.name.trim(),
      region: form.region,
      contactPhone: form.contactPhone.trim(),
    };
    if (modalMode.value === 'create') {
      await businessApi.createCustomer(payload);
      message.success('客户已创建');
    } else if (editingId.value !== null) {
      await businessApi.updateCustomer(editingId.value, payload);
      message.success('客户已更新');
    }
    modalOpen.value = false;
    await load();
    return true;
  } finally {
    saving.value = false;
  }
}

function remove(record: CustomerItem) {
  Modal.confirm({
    title: '删除客户',
    content: `确认删除客户「${record.name}」？存在关联工单的客户无法删除。`,
    okText: '删除',
    okType: 'danger',
    cancelText: '取消',
    onOk: async () => {
      await businessApi.deleteCustomer(record.id);
      message.success('客户已删除');
      await load();
    },
  });
}

useAgentRuntime('customers', {
  getContext: () => ({
    keyword: filterKeyword.value || '',
    region: filterRegion.value || '',
    total: total.value,
    page: page.value,
    visibleCustomers: customers.value.slice(0, 5).map((item) => ({
      name: item.name,
      region: item.region,
      ticketCount: item.ticketCount,
    })),
    modal: modalOpen.value ? modalMode.value : '',
  }),
  runStep: async (step: any, ctx: any) => {
    const params = step.params || {};
    const workflowParams = ctx?.params || {};
    if (step.type === 'form_fill') {
      if (params.form === 'customer-filter') {
        if (params.field === 'keyword') {
          filterKeyword.value = String(params.value ?? '');
          return { handled: true };
        }
        if (params.field === 'region') {
          filterRegion.value = String(params.value ?? '') || undefined;
          return { handled: true };
        }
        return false;
      }
      if (params.form === 'customer-form') {
        const value = String(params.value ?? '');
        if (params.field === 'name') {
          form.name = value;
        } else if (params.field === 'region') {
          form.region = value || '华东';
        } else if (params.field === 'contact_phone' || params.field === 'contactPhone') {
          form.contactPhone = value;
        } else {
          return false;
        }
        return { handled: true };
      }
      return false;
    }
    if (step.type === 'click') {
      if (params.selector === 'customer-search') {
        if (ctx?.workflow?.id === 'customers__query') {
          applyFilterParams(workflowParams);
        } else {
          // Update/delete flows search by the name filled into keyword; other params are payload, not filters.
          filterRegion.value = undefined;
        }
        await search();
        return { handled: true, message: `已筛选客户，共 ${total.value} 位` };
      }
      if (params.selector === 'customer-create') {
        openCreate();
        return { handled: true };
      }
      const editName = selectorSuffix(params.selector, 'customer-edit-');
      if (editName !== null) {
        const record = await findCustomer(editName);
        openEdit(record);
        return { handled: true };
      }
      return false;
    }
    if (step.type === 'confirm') {
      if (params.selector === 'customer-save') {
        applyFormParams(workflowParams);
        const isCreate = modalMode.value === 'create';
        const customerName = form.name.trim();
        const saved = await submit();
        if (!saved) {
          throw new Error('客户信息校验未通过，请检查必填项');
        }
        return { handled: true, message: isCreate ? `已新增客户「${customerName}」` : `已更新客户「${customerName}」` };
      }
      const deleteName = selectorSuffix(params.selector, 'customer-delete-');
      if (deleteName !== null) {
        const record = await findCustomer(deleteName);
        await businessApi.deleteCustomer(record.id);
        message.success('客户已删除');
        await load();
        return { handled: true, message: `已删除客户「${deleteName}」` };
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
        <h2 class="page-title">客户管理</h2>
        <div class="page-subtitle">维护客户档案与所属区域，查看每个客户的关联工单数量</div>
      </div>
      <a-button v-if="auth.can('biz:customer:manage')" id="customer-create" type="primary" @click="openCreate">
        <template #icon><PlusOutlined /></template>
        新增客户
      </a-button>
    </div>

    <div class="card card-pad">
      <div id="customer-filter" class="toolbar">
        <a-input
          id="customer-filter-keyword"
          v-model:value="filterKeyword"
          allow-clear
          placeholder="客户名称或联系电话"
          style="width: 240px"
          @press-enter="search"
        >
          <template #prefix><SearchOutlined style="color: #94a3b8" /></template>
        </a-input>
        <a-select v-model:value="filterRegion" allow-clear placeholder="所属区域" style="width: 140px">
          <a-select-option v-for="region in CUSTOMER_REGIONS" :key="region" :value="region">
            {{ region }}
          </a-select-option>
        </a-select>
        <a-button id="customer-search" type="primary" @click="search">查询</a-button>
        <a-button @click="() => { filterKeyword = ''; filterRegion = undefined; search(); }">重置</a-button>
        <span class="muted" style="margin-left: auto; font-size: 12px">共 {{ total }} 位客户</span>
      </div>

      <a-table
        :columns="columns"
        :data-source="customers"
        :loading="loading"
        :pagination="{
          current: page,
          pageSize,
          total,
          size: 'small',
          showSizeChanger: true,
          showTotal: (t: number) => `共 ${t} 条`,
        }"
        row-key="id"
        size="middle"
        @change="(pag: any) => onPageChange(pag.current, pag.pageSize)"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.key === 'actions'">
            <a-space v-if="auth.can('biz:customer:manage')">
              <a-button :id="'customer-edit-' + record.name" size="small" type="link" @click="openEdit(record)">
                编辑
              </a-button>
              <a-button
                :id="'customer-delete-' + record.name"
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
      :ok-button-props="{ id: 'customer-save' }"
      :title="modalMode === 'create' ? '新增客户' : '编辑客户'"
      ok-text="保存"
      cancel-text="取消"
      @ok="submit"
    >
      <div id="customer-form" class="form-grid">
        <label class="full">
          <span>客户名称</span>
          <a-input v-model:value="form.name" placeholder="请输入客户名称" />
        </label>
        <label>
          <span>所属区域</span>
          <a-select v-model:value="form.region" placeholder="请选择区域">
            <a-select-option v-for="region in CUSTOMER_REGIONS" :key="region" :value="region">
              {{ region }}
            </a-select-option>
          </a-select>
        </label>
        <label>
          <span>联系电话</span>
          <a-input v-model:value="form.contactPhone" placeholder="请输入联系电话" />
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
