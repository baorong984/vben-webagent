<script setup lang="ts">
import { PlusOutlined, SearchOutlined } from '@ant-design/icons-vue';
import { Modal, message } from 'ant-design-vue';
import { onMounted, reactive, ref } from 'vue';

import type { CustomerItem, TicketInput, TicketItem } from '@/api/business';
import {
  businessApi,
  TICKET_CATEGORIES,
  TICKET_PRIORITIES,
  TICKET_STATUSES,
} from '@/api/business';
import ticketsModule from '@/agent/modules/tickets.js';
import { selectorSuffix, useAgentRuntime } from '@/agent/runtime.js';
import { registerModule } from '@/agent/toolRegistry.js';
import { useAuthStore } from '@/store/auth';

registerModule(ticketsModule);

const auth = useAuthStore();
const loading = ref(false);
const tickets = ref<TicketItem[]>([]);
const total = ref(0);
const page = ref(1);
const pageSize = ref(10);
const filterKeyword = ref('');
const filterStatus = ref<string | undefined>(undefined);
const filterCategory = ref<string | undefined>(undefined);
const filterPriority = ref<string | undefined>(undefined);

const customerOptions = ref<CustomerItem[]>([]);
const modalOpen = ref(false);
const modalMode = ref<'create' | 'edit'>('create');
const editingId = ref<number | null>(null);
const saving = ref(false);
const today = new Date().toISOString().slice(0, 10);
const form = reactive<TicketInput>({
  customerId: 0,
  title: '',
  category: '巡检',
  status: 'open',
  priority: 'medium',
  amount: 0,
  contactPhone: '',
  createdDate: today,
});

const statusLabel: Record<string, string> = Object.fromEntries(
  TICKET_STATUSES.map((item) => [item.value, item.label]),
);
const statusColor: Record<string, string> = {
  open: 'blue',
  processing: 'orange',
  resolved: 'green',
  closed: 'default',
};
const priorityLabel: Record<string, string> = Object.fromEntries(
  TICKET_PRIORITIES.map((item) => [item.value, item.label]),
);
const priorityColor: Record<string, string> = { low: 'default', medium: 'blue', high: 'red' };
const statusCodeByText: Record<string, string> = Object.fromEntries(
  TICKET_STATUSES.flatMap((item) => [
    [item.value, item.value],
    [item.label, item.value],
  ]),
);
const priorityCodeByText: Record<string, string> = Object.fromEntries(
  TICKET_PRIORITIES.flatMap((item) => [
    [item.value, item.value],
    [item.label, item.value],
  ]),
);
const categoryByText: Record<string, string> = Object.fromEntries(
  TICKET_CATEGORIES.flatMap((item) => [
    [item, item],
    [item === '巡检' ? 'inspection' : item === '维修' ? 'repair' : 'consult', item],
  ]),
);

function normalizeStatus(value: unknown): string {
  return statusCodeByText[String(value ?? '').trim()] || String(value ?? '').trim();
}

function normalizePriority(value: unknown): string {
  return priorityCodeByText[String(value ?? '').trim()] || String(value ?? '').trim();
}

function normalizeCategory(value: unknown): string {
  return categoryByText[String(value ?? '').trim()] || String(value ?? '').trim();
}

const columns = [
  { title: 'ID', dataIndex: 'id', key: 'id', width: 64 },
  { title: '工单标题', dataIndex: 'title', key: 'title', ellipsis: true },
  { title: '客户', dataIndex: 'customerName', key: 'customerName', width: 150, ellipsis: true },
  { title: '分类', dataIndex: 'category', key: 'category', width: 74 },
  { title: '状态', dataIndex: 'status', key: 'status', width: 86 },
  { title: '优先级', dataIndex: 'priority', key: 'priority', width: 78 },
  { title: '金额', dataIndex: 'amount', key: 'amount', width: 96 },
  { title: '创建日期', dataIndex: 'createdDate', key: 'createdDate', width: 106 },
  { title: '操作', key: 'actions', width: 124 },
];

async function load(targetPage = page.value) {
  loading.value = true;
  try {
    const res = await businessApi.tickets({
      page: targetPage,
      pageSize: pageSize.value,
      keyword: filterKeyword.value.trim() || undefined,
      status: filterStatus.value || undefined,
      category: filterCategory.value || undefined,
      priority: filterPriority.value || undefined,
    });
    tickets.value = res.items || [];
    total.value = res.total || 0;
    page.value = res.page || targetPage;
  } finally {
    loading.value = false;
  }
}

async function loadCustomerOptions() {
  const res = await businessApi.customers({ page: 1, pageSize: 100 });
  customerOptions.value = res.items || [];
}

async function search() {
  page.value = 1;
  await load(1);
}

function applyFilterParams(params: Record<string, any>) {
  if ('keyword' in params) {
    filterKeyword.value = String(params.keyword ?? '');
  }
  if ('status' in params) {
    filterStatus.value = params.status ? normalizeStatus(params.status) : undefined;
  }
  if ('category' in params) {
    filterCategory.value = params.category ? normalizeCategory(params.category) : undefined;
  }
  if ('priority' in params) {
    filterPriority.value = params.priority ? normalizePriority(params.priority) : undefined;
  }
}

async function applyFormParams(params: Record<string, any>) {
  if ('title' in params) {
    form.title = String(params.title ?? '');
  }
  if ('category' in params) {
    form.category = normalizeCategory(params.category) || '巡检';
  }
  if ('status' in params) {
    form.status = normalizeStatus(params.status) || 'open';
  }
  if ('priority' in params) {
    form.priority = normalizePriority(params.priority) || 'medium';
  }
  if ('amount' in params) {
    form.amount = Number(params.amount) || 0;
  }
  if ('contact_phone' in params) {
    form.contactPhone = String(params.contact_phone ?? '');
  } else if ('contactPhone' in params) {
    form.contactPhone = String(params.contactPhone ?? '');
  }
  if ('created_date' in params) {
    form.createdDate = String(params.created_date ?? '');
  } else if ('createdDate' in params) {
    form.createdDate = String(params.createdDate ?? '');
  }
  if ('customer_name' in params) {
    const customerName = String(params.customer_name ?? '').trim();
    await loadCustomerOptions();
    const customer = customerOptions.value.find((item) => item.name === customerName);
    if (!customer) {
      throw new Error(`未找到客户「${customerName}」，请确认客户名称`);
    }
    form.customerId = customer.id;
  }
}

async function findTicket(title: string) {
  await load(1);
  let record = tickets.value.find((item) => item.title === title);
  if (!record) {
    filterKeyword.value = title;
    filterStatus.value = undefined;
    filterCategory.value = undefined;
    filterPriority.value = undefined;
    await load(1);
    record = tickets.value.find((item) => item.title === title);
  }
  if (record) {
    return record;
  }
  const matches = tickets.value.filter((item) => item.title.includes(title) || title.includes(item.title));
  if (matches.length === 1) {
    return matches[0];
  }
  if (matches.length > 1) {
    const names = matches.slice(0, 3).map((item) => `「${item.title}」`).join('、');
    throw new Error(`匹配到多个工单：${names}，请提供完整工单标题`);
  }
  throw new Error(`未找到工单「${title}」`);
}

function resetFilters() {
  filterKeyword.value = '';
  filterStatus.value = undefined;
  filterCategory.value = undefined;
  filterPriority.value = undefined;
  search();
}

function onPageChange(targetPage: number, size: number) {
  pageSize.value = size;
  void load(targetPage);
}

function openCreate() {
  modalMode.value = 'create';
  editingId.value = null;
  form.customerId = customerOptions.value[0]?.id || 0;
  form.title = '';
  form.category = '巡检';
  form.status = 'open';
  form.priority = 'medium';
  form.amount = 0;
  form.contactPhone = '';
  form.createdDate = new Date().toISOString().slice(0, 10);
  modalOpen.value = true;
}

function openEdit(record: TicketItem) {
  modalMode.value = 'edit';
  editingId.value = record.id;
  form.customerId = record.customerId;
  form.title = record.title;
  form.category = record.category;
  form.status = record.status;
  form.priority = record.priority;
  form.amount = record.amount;
  form.contactPhone = record.contactPhone;
  form.createdDate = record.createdDate;
  modalOpen.value = true;
}

async function submit() {
  if (!form.customerId) {
    message.warning('请选择所属客户');
    return false;
  }
  if (!form.title.trim()) {
    message.warning('请填写工单标题');
    return false;
  }
  if (!/^\d{4}-\d{2}-\d{2}$/.test(form.createdDate)) {
    message.warning('创建日期格式必须为 YYYY-MM-DD');
    return false;
  }
  saving.value = true;
  try {
    const payload: TicketInput = {
      customerId: form.customerId,
      title: form.title.trim(),
      category: form.category,
      status: form.status,
      priority: form.priority,
      amount: Number(form.amount) || 0,
      contactPhone: form.contactPhone.trim(),
      createdDate: form.createdDate,
    };
    if (modalMode.value === 'create') {
      await businessApi.createTicket(payload);
      message.success('工单已创建');
    } else if (editingId.value !== null) {
      await businessApi.updateTicket(editingId.value, payload);
      message.success('工单已更新');
    }
    modalOpen.value = false;
    await load();
    return true;
  } finally {
    saving.value = false;
  }
}

function remove(record: TicketItem) {
  Modal.confirm({
    title: '删除工单',
    content: `确认删除工单「${record.title}」？`,
    okText: '删除',
    okType: 'danger',
    cancelText: '取消',
    onOk: async () => {
      await businessApi.deleteTicket(record.id);
      message.success('工单已删除');
      await load();
    },
  });
}

useAgentRuntime('tickets', {
  getContext: () => ({
    keyword: filterKeyword.value || '',
    status: filterStatus.value || '',
    category: filterCategory.value || '',
    priority: filterPriority.value || '',
    total: total.value,
    page: page.value,
    visibleTickets: tickets.value.slice(0, 5).map((item) => ({
      title: item.title,
      customerName: item.customerName,
      status: statusLabel[item.status] || item.status,
      priority: priorityLabel[item.priority] || item.priority,
      amount: item.amount,
    })),
    modal: modalOpen.value ? modalMode.value : '',
  }),
  runStep: async (step: any, ctx: any) => {
    const params = step.params || {};
    const workflowParams = ctx?.params || {};
    if (step.type === 'form_fill') {
      if (params.form === 'ticket-filter') {
        const value = String(params.value ?? '');
        if (params.field === 'keyword') {
          filterKeyword.value = value;
        } else if (params.field === 'status') {
          filterStatus.value = value ? normalizeStatus(value) : undefined;
        } else if (params.field === 'category') {
          filterCategory.value = value ? normalizeCategory(value) : undefined;
        } else if (params.field === 'priority') {
          filterPriority.value = value ? normalizePriority(value) : undefined;
        } else {
          return false;
        }
        return { handled: true };
      }
      if (params.form === 'ticket-form') {
        const value = String(params.value ?? '');
        if (params.field === 'title') {
          form.title = value;
        } else if (params.field === 'customer_name') {
          await ensureTicketFieldOptions();
          const customer = customerOptions.value.find((item) => item.name === value.trim());
          if (!customer) {
            throw new Error(`未找到客户「${value}」，请确认客户名称`);
          }
          form.customerId = customer.id;
        } else if (params.field === 'category') {
          form.category = normalizeCategory(value) || '巡检';
        } else if (params.field === 'status') {
          form.status = normalizeStatus(value) || 'open';
        } else if (params.field === 'priority') {
          form.priority = normalizePriority(value) || 'medium';
        } else if (params.field === 'amount') {
          form.amount = Number(value) || 0;
        } else if (params.field === 'contact_phone' || params.field === 'contactPhone') {
          form.contactPhone = value;
        } else if (params.field === 'created_date' || params.field === 'createdDate' || params.field === 'date') {
          form.createdDate = value;
        } else {
          return false;
        }
        return { handled: true };
      }
      return false;
    }
    if (step.type === 'click') {
      if (params.selector === 'ticket-search') {
        if (ctx?.workflow?.id === 'tickets__query') {
          applyFilterParams(workflowParams);
        } else {
          // Update/delete flows search by the title filled into keyword; status/priority are payload, not filters.
          filterStatus.value = undefined;
          filterCategory.value = undefined;
          filterPriority.value = undefined;
        }
        await search();
        return { handled: true, message: `已筛选工单，共 ${total.value} 条` };
      }
      if (params.selector === 'ticket-create') {
        await ensureTicketFieldOptions();
        openCreate();
        return { handled: true };
      }
      const editTitle = selectorSuffix(params.selector, 'ticket-edit-');
      if (editTitle !== null) {
        const record = await findTicket(editTitle);
        openEdit(record);
        return { handled: true };
      }
      return false;
    }
    if (step.type === 'confirm') {
      if (params.selector === 'ticket-save') {
        await applyFormParams(workflowParams);
        const isCreate = modalMode.value === 'create';
        const ticketTitle = form.title.trim();
        const saved = await submit();
        if (!saved) {
          throw new Error('工单信息校验未通过，请检查必填项');
        }
        return { handled: true, message: isCreate ? `已新建工单「${ticketTitle}」` : `已更新工单「${ticketTitle}」` };
      }
      const deleteTitle = selectorSuffix(params.selector, 'ticket-delete-');
      if (deleteTitle !== null) {
        const record = await findTicket(deleteTitle);
        await businessApi.deleteTicket(record.id);
        message.success('工单已删除');
        await load();
        return { handled: true, message: `已删除工单「${deleteTitle}」` };
      }
      return false;
    }
    return false;
  },
});

async function ensureTicketFieldOptions() {
  if (!customerOptions.value.length) {
    await loadCustomerOptions();
  }
}

onMounted(() => {
  void loadCustomerOptions();
  void load();
});
</script>

<template>
  <div class="page">
    <div class="page-header">
      <div>
        <h2 class="page-title">工单管理</h2>
        <div class="page-subtitle">维护演示业务工单：按客户、分类、优先级与状态筛选，支持新建、编辑与删除</div>
      </div>
      <a-button v-if="auth.can('biz:ticket:manage')" id="ticket-create" type="primary" @click="openCreate">
        <template #icon><PlusOutlined /></template>
        新建工单
      </a-button>
    </div>

    <div class="card card-pad">
      <div id="ticket-filter" class="toolbar">
        <a-input
          id="ticket-filter-keyword"
          v-model:value="filterKeyword"
          allow-clear
          placeholder="工单标题 / 客户 / 联系电话"
          style="width: 240px"
          @press-enter="search"
        >
          <template #prefix><SearchOutlined style="color: #94a3b8" /></template>
        </a-input>
        <a-select v-model:value="filterStatus" allow-clear placeholder="状态" style="width: 120px">
          <a-select-option v-for="item in TICKET_STATUSES" :key="item.value" :value="item.value">
            {{ item.label }}
          </a-select-option>
        </a-select>
        <a-select v-model:value="filterCategory" allow-clear placeholder="分类" style="width: 110px">
          <a-select-option v-for="item in TICKET_CATEGORIES" :key="item" :value="item">
            {{ item }}
          </a-select-option>
        </a-select>
        <a-select v-model:value="filterPriority" allow-clear placeholder="优先级" style="width: 110px">
          <a-select-option v-for="item in TICKET_PRIORITIES" :key="item.value" :value="item.value">
            {{ item.label }}
          </a-select-option>
        </a-select>
        <a-button id="ticket-search" type="primary" @click="search">查询</a-button>
        <a-button @click="resetFilters">重置</a-button>
        <span class="muted" style="margin-left: auto; font-size: 12px">共 {{ total }} 条工单</span>
      </div>

      <a-table
        :columns="columns"
        :data-source="tickets"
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
          <template v-if="column.key === 'status'">
            <a-tag :color="statusColor[record.status]" :bordered="false">
              {{ statusLabel[record.status] || record.status }}
            </a-tag>
          </template>
          <template v-else-if="column.key === 'priority'">
            <a-tag :color="priorityColor[record.priority]" :bordered="false">
              {{ priorityLabel[record.priority] || record.priority }}
            </a-tag>
          </template>
          <template v-else-if="column.key === 'amount'">
            ¥{{ Number(record.amount || 0).toFixed(2) }}
          </template>
          <template v-else-if="column.key === 'actions'">
            <a-space v-if="auth.can('biz:ticket:manage')">
              <a-button :id="'ticket-edit-' + record.title" size="small" type="link" @click="openEdit(record)">
                编辑
              </a-button>
              <a-button
                :id="'ticket-delete-' + record.title"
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
      :ok-button-props="{ id: 'ticket-save' }"
      :title="modalMode === 'create' ? '新建工单' : '编辑工单'"
      ok-text="保存"
      cancel-text="取消"
      width="680px"
      @ok="submit"
    >
      <div id="ticket-form" class="form-grid">
        <label class="full">
          <span>工单标题</span>
          <a-input v-model:value="form.title" placeholder="请输入工单标题" />
        </label>
        <label>
          <span>所属客户</span>
          <a-select v-model:value="form.customerId" placeholder="请选择客户">
            <a-select-option v-for="c in customerOptions" :key="c.id" :value="c.id">
              {{ c.name }}
            </a-select-option>
          </a-select>
        </label>
        <label>
          <span>分类</span>
          <a-select v-model:value="form.category">
            <a-select-option v-for="item in TICKET_CATEGORIES" :key="item" :value="item">
              {{ item }}
            </a-select-option>
          </a-select>
        </label>
        <label>
          <span>状态</span>
          <a-select v-model:value="form.status">
            <a-select-option v-for="item in TICKET_STATUSES" :key="item.value" :value="item.value">
              {{ item.label }}
            </a-select-option>
          </a-select>
        </label>
        <label>
          <span>优先级</span>
          <a-select v-model:value="form.priority">
            <a-select-option v-for="item in TICKET_PRIORITIES" :key="item.value" :value="item.value">
              {{ item.label }}
            </a-select-option>
          </a-select>
        </label>
        <label>
          <span>金额（元）</span>
          <a-input-number v-model:value="form.amount" :min="0" :precision="2" style="width: 100%" />
        </label>
        <label>
          <span>联系电话</span>
          <a-input v-model:value="form.contactPhone" placeholder="联系人电话" />
        </label>
        <label class="full">
          <span>创建日期（YYYY-MM-DD）</span>
          <a-input v-model:value="form.createdDate" placeholder="2026-12-23" />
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
