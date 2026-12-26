<script setup lang="ts">
import { PlusOutlined, SearchOutlined } from '@ant-design/icons-vue';
import { Modal, message } from 'ant-design-vue';
import { onMounted, reactive, ref } from 'vue';

import type { CustomerItem, OrderInput, OrderItem } from '@/api/business';
import {
  businessApi,
  ORDER_PRODUCT_TYPES,
  ORDER_STATUSES,
} from '@/api/business';
import ordersModule from '@/agent/modules/orders.js';
import { selectorSuffix, useAgentRuntime } from '@/agent/runtime.js';
import { registerModule } from '@/agent/toolRegistry.js';
import { useAuthStore } from '@/store/auth';

registerModule(ordersModule);

const auth = useAuthStore();
const loading = ref(false);
const orders = ref<OrderItem[]>([]);
const total = ref(0);
const page = ref(1);
const pageSize = ref(10);
const filterKeyword = ref('');
const filterStatus = ref<string | undefined>(undefined);
const filterProductType = ref<string | undefined>(undefined);

const customerOptions = ref<CustomerItem[]>([]);
const modalOpen = ref(false);
const modalMode = ref<'create' | 'edit'>('create');
const editingId = ref<number | null>(null);
const saving = ref(false);
const form = reactive<OrderInput>({
  orderNo: '',
  customerId: 0,
  title: '',
  productType: '企业版',
  status: 'pending',
  amount: 0,
  ownerName: '',
  contactPhone: '',
  signedDate: new Date().toISOString().slice(0, 10),
});

const statusLabel: Record<string, string> = Object.fromEntries(
  ORDER_STATUSES.map((item) => [item.value, item.label]),
);
const statusColor: Record<string, string> = {
  pending: 'gold',
  paid: 'blue',
  delivering: 'cyan',
  completed: 'green',
  cancelled: 'default',
};
const statusCodeByText: Record<string, string> = Object.fromEntries(
  ORDER_STATUSES.flatMap((item) => [
    [item.value, item.value],
    [item.label, item.value],
  ]),
);

function normalizeStatus(value: unknown): string {
  const s = String(value ?? '').trim();
  return statusCodeByText[s] || s;
}

const columns = [
  { title: '订单编号', dataIndex: 'orderNo', key: 'orderNo', width: 158 },
  { title: '合同标题', dataIndex: 'title', key: 'title', ellipsis: true },
  { title: '所属客户', dataIndex: 'customerName', key: 'customerName', width: 150, ellipsis: true },
  { title: '产品类型', dataIndex: 'productType', key: 'productType', width: 100 },
  { title: '状态', dataIndex: 'status', key: 'status', width: 88 },
  { title: '签约金额', dataIndex: 'amount', key: 'amount', width: 112 },
  { title: '负责人', dataIndex: 'ownerName', key: 'ownerName', width: 86 },
  { title: '签约日期', dataIndex: 'signedDate', key: 'signedDate', width: 108 },
  { title: '操作', key: 'actions', width: 120 },
];

async function load(targetPage = page.value) {
  loading.value = true;
  try {
    const res = await businessApi.orders({
      page: targetPage,
      pageSize: pageSize.value,
      keyword: filterKeyword.value.trim() || undefined,
      status: filterStatus.value || undefined,
      productType: filterProductType.value || undefined,
    });
    orders.value = res.items || [];
    total.value = res.total || 0;
    page.value = res.page || targetPage;
  } finally {
    loading.value = false;
  }
}

async function loadCustomers() {
  const res = await businessApi.customers({ page: 1, pageSize: 100 });
  customerOptions.value = res.items || [];
}

async function search() {
  page.value = 1;
  await load(1);
}

function resetFilters() {
  filterKeyword.value = '';
  filterStatus.value = undefined;
  filterProductType.value = undefined;
  void search();
}

function onPageChange(targetPage: number, size: number) {
  pageSize.value = size;
  void load(targetPage);
}

function openCreate() {
  modalMode.value = 'create';
  editingId.value = null;
  form.orderNo = '';
  form.customerId = customerOptions.value[0]?.id || 0;
  form.title = '';
  form.productType = '企业版';
  form.status = 'pending';
  form.amount = 0;
  form.ownerName = auth.userInfo?.realName || auth.userInfo?.username || '';
  form.contactPhone = '';
  form.signedDate = new Date().toISOString().slice(0, 10);
  modalOpen.value = true;
}

function openEdit(record: OrderItem) {
  modalMode.value = 'edit';
  editingId.value = record.id;
  form.orderNo = record.orderNo;
  form.customerId = record.customerId;
  form.title = record.title;
  form.productType = record.productType;
  form.status = record.status;
  form.amount = record.amount;
  form.ownerName = record.ownerName;
  form.contactPhone = record.contactPhone;
  form.signedDate = record.signedDate;
  modalOpen.value = true;
}

async function submit() {
  if (!form.customerId) {
    message.warning('请选择所属客户');
    return false;
  }
  if (!form.title.trim()) {
    message.warning('请填写合同订单标题');
    return false;
  }
  saving.value = true;
  try {
    const payload: OrderInput = {
      orderNo: form.orderNo?.trim() || undefined,
      customerId: form.customerId,
      title: form.title.trim(),
      productType: form.productType,
      status: form.status,
      amount: Number(form.amount) || 0,
      ownerName: form.ownerName.trim() || '系统管理员',
      contactPhone: form.contactPhone.trim(),
      signedDate: form.signedDate,
    };
    if (modalMode.value === 'create') {
      await businessApi.createOrder(payload);
      message.success('合同订单已创建');
    } else if (editingId.value !== null) {
      await businessApi.updateOrder(editingId.value, payload);
      message.success('合同订单已更新');
    }
    modalOpen.value = false;
    await load();
    return true;
  } finally {
    saving.value = false;
  }
}

function remove(record: OrderItem) {
  Modal.confirm({
    title: '删除合同订单',
    content: `确认删除合同订单「${record.title}」（${record.orderNo}）？`,
    okText: '删除',
    okType: 'danger',
    cancelText: '取消',
    onOk: async () => {
      await businessApi.deleteOrder(record.id);
      message.success('合同订单已删除');
      await load();
    },
  });
}

async function findOrder(target: string) {
  await load(1);
  let record = orders.value.find((it) => it.title === target || it.orderNo === target);
  if (!record) {
    filterKeyword.value = target;
    filterStatus.value = undefined;
    filterProductType.value = undefined;
    await load(1);
    record = orders.value.find((it) => it.title === target || it.orderNo === target || it.title.includes(target));
  }
  if (!record) {
    throw new Error(`未找到合同订单「${target}」`);
  }
  return record;
}

useAgentRuntime('orders', {
  getContext: () => ({
    keyword: filterKeyword.value || '',
    status: filterStatus.value || '',
    productType: filterProductType.value || '',
    total: total.value,
    visibleOrders: orders.value.slice(0, 5).map((item) => ({
      orderNo: item.orderNo,
      title: item.title,
      customerName: item.customerName,
      status: statusLabel[item.status] || item.status,
      amount: item.amount,
    })),
  }),
  runStep: async (step: any, ctx: any) => {
    const params = step.params || {};
    const wp = ctx?.params || {};
    if (step.type === 'form_fill') {
      const value = String(params.value ?? '');
      if (params.form === 'order-filter') {
        if (params.field === 'keyword') filterKeyword.value = value;
        else if (params.field === 'status') filterStatus.value = value ? normalizeStatus(value) : undefined;
        else if (params.field === 'product_type') filterProductType.value = value || undefined;
        else return false;
        return { handled: true };
      }
      if (params.form === 'order-form') {
        if (params.field === 'title') form.title = value;
        else if (params.field === 'customer_name') {
          if (!customerOptions.value.length) await loadCustomers();
          const customer = customerOptions.value.find((c) => c.name === value.trim());
          if (!customer) throw new Error(`未找到客户「${value}」`);
          form.customerId = customer.id;
        } else if (params.field === 'product_type') form.productType = value || '企业版';
        else if (params.field === 'status') form.status = normalizeStatus(value) || 'pending';
        else if (params.field === 'amount') form.amount = Number(value) || 0;
        else if (params.field === 'owner_name') form.ownerName = value;
        else return false;
        return { handled: true };
      }
    }
    if (step.type === 'click') {
      if (params.selector === 'order-search') {
        if (ctx?.workflow?.id === 'orders__query') {
          if ('keyword' in wp) filterKeyword.value = String(wp.keyword ?? '');
          if ('status' in wp) filterStatus.value = wp.status ? normalizeStatus(wp.status) : undefined;
          if ('product_type' in wp) filterProductType.value = wp.product_type ? String(wp.product_type) : undefined;
        }
        await search();
        return { handled: true, message: `已筛选合同订单，共 ${total.value} 笔` };
      }
      if (params.selector === 'order-reset') {
        resetFilters();
        return { handled: true, message: '已重置订单筛选' };
      }
      if (params.selector === 'order-create') {
        if (!customerOptions.value.length) await loadCustomers();
        openCreate();
        return { handled: true };
      }
      const editTitle = selectorSuffix(params.selector, 'order-edit-');
      if (editTitle !== null) {
        const record = await findOrder(editTitle);
        openEdit(record);
        return { handled: true };
      }
    }
    if (step.type === 'confirm') {
      if (params.selector === 'order-save') {
        const saved = await submit();
        if (!saved) throw new Error('合同订单信息校验未通过');
        return { handled: true, message: `已保存合同订单「${form.title}」` };
      }
      const delTitle = selectorSuffix(params.selector, 'order-delete-');
      if (delTitle !== null) {
        const record = await findOrder(delTitle);
        await businessApi.deleteOrder(record.id);
        message.success('合同订单已删除');
        await load();
        return { handled: true, message: `已删除合同订单「${record.title}」` };
      }
    }
    return false;
  },
});

onMounted(() => {
  void loadCustomers();
  void load();
});
</script>

<template>
  <div class="page">
    <div class="page-header">
      <div>
        <h2 class="page-title">合同订单</h2>
        <div class="page-subtitle">管理客户签约合同与交付状态；列表可见范围受当前角色的数据权限（DataScope）控制</div>
      </div>
      <a-button v-if="auth.can('biz:order:manage')" id="order-create" type="primary" @click="openCreate">
        <template #icon><PlusOutlined /></template>
        新建订单
      </a-button>
    </div>

    <div class="card card-pad">
      <div id="order-filter" class="toolbar">
        <a-input
          id="order-filter-keyword"
          v-model:value="filterKeyword"
          allow-clear
          placeholder="订单编号 / 标题 / 客户 / 负责人"
          style="width: 240px"
          @press-enter="search"
        >
          <template #prefix><SearchOutlined style="color: #94a3b8" /></template>
        </a-input>
        <a-select v-model:value="filterStatus" allow-clear placeholder="订单状态" style="width: 120px">
          <a-select-option v-for="item in ORDER_STATUSES" :key="item.value" :value="item.value">
            {{ item.label }}
          </a-select-option>
        </a-select>
        <a-select v-model:value="filterProductType" allow-clear placeholder="产品类型" style="width: 130px">
          <a-select-option v-for="item in ORDER_PRODUCT_TYPES" :key="item" :value="item">
            {{ item }}
          </a-select-option>
        </a-select>
        <a-button id="order-search" type="primary" @click="search">查询</a-button>
        <a-button id="order-reset" @click="resetFilters">重置</a-button>
        <span class="muted" style="margin-left: auto; font-size: 12px">共 {{ total }} 笔订单</span>
      </div>

      <a-table
        :columns="columns"
        :data-source="orders"
        :loading="loading"
        :pagination="{
          current: page,
          pageSize,
          total,
          size: 'small',
          showSizeChanger: true,
          showTotal: (t: number) => `共 ${t} 笔`,
        }"
        row-key="id"
        size="middle"
        @change="(pag: any) => onPageChange(pag.current, pag.pageSize)"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.key === 'orderNo'">
            <span class="mono">{{ record.orderNo }}</span>
          </template>
          <template v-else-if="column.key === 'status'">
            <a-tag :color="statusColor[record.status]" :bordered="false">
              {{ statusLabel[record.status] || record.status }}
            </a-tag>
          </template>
          <template v-else-if="column.key === 'amount'">
            ¥{{ Number(record.amount || 0).toLocaleString('zh-CN', { minimumFractionDigits: 2 }) }}
          </template>
          <template v-else-if="column.key === 'actions'">
            <a-space v-if="auth.can('biz:order:manage')">
              <a-button :id="'order-edit-' + record.title" size="small" type="link" @click="openEdit(record)">
                编辑
              </a-button>
              <a-button :id="'order-delete-' + record.title" danger size="small" type="link" @click="remove(record)">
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
      :ok-button-props="{ id: 'order-save' }"
      :title="modalMode === 'create' ? '新建合同订单' : '编辑合同订单'"
      ok-text="保存"
      cancel-text="取消"
      width="680px"
      @ok="submit"
    >
      <div id="order-form" class="form-grid">
        <label class="full">
          <span>合同标题</span>
          <a-input v-model:value="form.title" placeholder="请输入合同订单标题" />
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
          <span>产品类型</span>
          <a-select v-model:value="form.productType">
            <a-select-option v-for="item in ORDER_PRODUCT_TYPES" :key="item" :value="item">
              {{ item }}
            </a-select-option>
          </a-select>
        </label>
        <label>
          <span>订单状态</span>
          <a-select v-model:value="form.status">
            <a-select-option v-for="item in ORDER_STATUSES" :key="item.value" :value="item.value">
              {{ item.label }}
            </a-select-option>
          </a-select>
        </label>
        <label>
          <span>签约金额（元）</span>
          <a-input-number v-model:value="form.amount" :min="0" :precision="2" style="width: 100%" />
        </label>
        <label>
          <span>签约负责人</span>
          <a-input v-model:value="form.ownerName" placeholder="负责人姓名" />
        </label>
        <label>
          <span>联系电话</span>
          <a-input v-model:value="form.contactPhone" placeholder="客户联系电话" />
        </label>
        <label>
          <span>签约日期（YYYY-MM-DD）</span>
          <a-input v-model:value="form.signedDate" placeholder="2026-12-26" />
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
