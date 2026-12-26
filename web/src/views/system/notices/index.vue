<script setup lang="ts">
import { PlusOutlined, SearchOutlined } from '@ant-design/icons-vue';
import { Modal, message } from 'ant-design-vue';
import { onMounted, reactive, ref } from 'vue';

import type { NoticeItem, NoticePayload } from '@/api/system';
import { systemApi } from '@/api/system';
import noticesModule from '@/agent/modules/system-notices.js';
import { selectorSuffix, useAgentRuntime } from '@/agent/runtime.js';
import { registerModule } from '@/agent/toolRegistry.js';
import { useAuthStore } from '@/store/auth';

registerModule(noticesModule);

const auth = useAuthStore();
const loading = ref(false);
const items = ref<NoticeItem[]>([]);
const total = ref(0);
const page = ref(1);
const pageSize = ref(10);
const filterKeyword = ref('');
const filterCategory = ref<string | undefined>(undefined);

const modalOpen = ref(false);
const modalMode = ref<'create' | 'edit'>('create');
const editingId = ref<number | null>(null);
const saving = ref(false);
const form = reactive<NoticePayload>({
  title: '',
  category: 'system',
  level: 'normal',
  content: '',
  pinned: false,
  status: 'published',
});

const categoryLabel: Record<string, string> = { system: '系统公告', business: '业务通知', security: '安全预警' };
const levelColor: Record<string, string> = { normal: 'default', important: 'blue', urgent: 'red' };
const levelLabel: Record<string, string> = { normal: '普通', important: '重要', urgent: '紧急' };

const columns = [
  { title: '标题', dataIndex: 'title', key: 'title', ellipsis: true },
  { title: '分类', dataIndex: 'category', key: 'category', width: 100 },
  { title: '级别', dataIndex: 'level', key: 'level', width: 84 },
  { title: '状态', dataIndex: 'status', key: 'status', width: 86 },
  { title: '发布人', dataIndex: 'publisher', key: 'publisher', width: 92 },
  { title: '更新时间', dataIndex: 'updatedAt', key: 'updatedAt', width: 158 },
  { title: '操作', key: 'actions', width: 120 },
];

async function load(targetPage = page.value) {
  loading.value = true;
  try {
    const res = await systemApi.notices({
      page: targetPage,
      pageSize: pageSize.value,
      keyword: filterKeyword.value.trim() || undefined,
      category: filterCategory.value || undefined,
    });
    items.value = res.items || [];
    total.value = res.total || 0;
    page.value = res.page || targetPage;
  } finally {
    loading.value = false;
  }
}

function search() {
  page.value = 1;
  void load(1);
}

function openCreate() {
  modalMode.value = 'create';
  editingId.value = null;
  form.title = '';
  form.category = 'system';
  form.level = 'normal';
  form.content = '';
  form.pinned = false;
  form.status = 'published';
  modalOpen.value = true;
}

function openEdit(record: NoticeItem) {
  modalMode.value = 'edit';
  editingId.value = record.id;
  form.title = record.title;
  form.category = record.category;
  form.level = record.level;
  form.content = record.content;
  form.pinned = record.pinned;
  form.status = record.status;
  modalOpen.value = true;
}

async function submit() {
  if (!form.title.trim() || !form.content.trim()) {
    message.warning('请填写公告标题与正文内容');
    return false;
  }
  saving.value = true;
  try {
    if (modalMode.value === 'create') {
      await systemApi.createNotice({ ...form, title: form.title.trim(), content: form.content.trim() });
      message.success('公告已发布');
    } else if (editingId.value !== null) {
      await systemApi.updateNotice(editingId.value, { ...form, title: form.title.trim(), content: form.content.trim() });
      message.success('公告已更新');
    }
    modalOpen.value = false;
    await load();
    return true;
  } finally {
    saving.value = false;
  }
}

function remove(record: NoticeItem) {
  Modal.confirm({
    title: '删除公告',
    content: `确认删除公告「${record.title}」？`,
    okText: '删除',
    okType: 'danger',
    cancelText: '取消',
    onOk: async () => {
      await systemApi.deleteNotice(record.id);
      message.success('公告已删除');
      await load();
    },
  });
}

useAgentRuntime('system-notices', {
  getContext: () => ({ total: total.value, keyword: filterKeyword.value, category: filterCategory.value || '' }),
  runStep: async (step: any, ctx: any) => {
    const params = step.params || {};
    const wp = ctx?.params || {};
    if (step.type === 'form_fill') {
      const val = String(params.value ?? '');
      if (params.form === 'notice-filter') {
        if (params.field === 'keyword') filterKeyword.value = val;
        else if (params.field === 'category') filterCategory.value = val || undefined;
        else return false;
        return { handled: true };
      }
      if (params.form === 'notice-form') {
        if (params.field === 'title') form.title = val;
        else if (params.field === 'category') form.category = val || 'system';
        else if (params.field === 'level') form.level = val || 'normal';
        else if (params.field === 'content') form.content = val;
        else return false;
        return { handled: true };
      }
    }
    if (step.type === 'click') {
      if (params.selector === 'notice-search') {
        if ('keyword' in wp) filterKeyword.value = String(wp.keyword ?? '');
        if ('category' in wp) filterCategory.value = wp.category ? String(wp.category) : undefined;
        await load(1);
        return { handled: true, message: `已筛选公告，共 ${total.value} 条` };
      }
      if (params.selector === 'notice-create') {
        openCreate();
        return { handled: true };
      }
    }
    if (step.type === 'confirm') {
      if (params.selector === 'notice-save') {
        if (!form.content.trim()) form.content = form.title;
        const okSave = await submit();
        if (!okSave) throw new Error('公告表单校验未通过');
        return { handled: true, message: `已发布公告「${form.title}」` };
      }
      const delTitle = selectorSuffix(params.selector, 'notice-delete-');
      if (delTitle !== null) {
        await load(1);
        const target = items.value.find((it) => it.title === delTitle || it.title.includes(delTitle));
        if (!target) throw new Error(`未找到公告「${delTitle}」`);
        await systemApi.deleteNotice(target.id);
        await load();
        return { handled: true, message: `已删除公告「${target.title}」` };
      }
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
        <h2 class="page-title">通知公告</h2>
        <div class="page-subtitle">发布系统公告、业务通知与安全预警；置顶的已发布公告将在工作台顶栏展示提醒</div>
      </div>
      <a-button v-if="auth.can('system:notice:manage')" id="notice-create" type="primary" @click="openCreate">
        <template #icon><PlusOutlined /></template>
        发布公告
      </a-button>
    </div>

    <div class="card card-pad">
      <div id="notice-filter" class="toolbar">
        <a-input v-model:value="filterKeyword" allow-clear placeholder="标题 / 正文关键字" style="width: 240px" @press-enter="search">
          <template #prefix><SearchOutlined style="color: #94a3b8" /></template>
        </a-input>
        <a-select v-model:value="filterCategory" allow-clear placeholder="公告分类" style="width: 120px">
          <a-select-option value="system">系统公告</a-select-option>
          <a-select-option value="business">业务通知</a-select-option>
          <a-select-option value="security">安全预警</a-select-option>
        </a-select>
        <a-button id="notice-search" type="primary" @click="search">查询</a-button>
      </div>

      <a-table
        :columns="columns"
        :data-source="items"
        :loading="loading"
        :pagination="{ current: page, pageSize, total, size: 'small' }"
        row-key="id"
        size="middle"
        @change="(pag: any) => { pageSize = pag.pageSize; load(pag.current); }"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.key === 'title'">
            <a-tag v-if="record.pinned" color="purple" :bordered="false">置顶</a-tag>
            {{ record.title }}
          </template>
          <template v-else-if="column.key === 'category'">
            <a-tag :bordered="false">{{ categoryLabel[record.category] || record.category }}</a-tag>
          </template>
          <template v-else-if="column.key === 'level'">
            <a-tag :color="levelColor[record.level]" :bordered="false">{{ levelLabel[record.level] || record.level }}</a-tag>
          </template>
          <template v-else-if="column.key === 'status'">
            <a-tag :color="record.status === 'published' ? 'green' : 'default'" :bordered="false">
              {{ record.status === 'published' ? '已发布' : '草稿' }}
            </a-tag>
          </template>
          <template v-else-if="column.key === 'actions'">
            <a-space v-if="auth.can('system:notice:manage')">
              <a-button :id="'notice-edit-' + record.title" size="small" type="link" @click="openEdit(record)">编辑</a-button>
              <a-button :id="'notice-delete-' + record.title" danger size="small" type="link" @click="remove(record)">删除</a-button>
            </a-space>
            <span v-else class="muted">只读</span>
          </template>
        </template>
      </a-table>
    </div>

    <a-modal
      v-model:open="modalOpen"
      :confirm-loading="saving"
      :ok-button-props="{ id: 'notice-save' }"
      :title="modalMode === 'create' ? '发布通知公告' : '编辑通知公告'"
      ok-text="保存"
      cancel-text="取消"
      width="620px"
      @ok="submit"
    >
      <div id="notice-form" class="form-grid">
        <label class="full">
          <span>公告标题</span>
          <a-input v-model:value="form.title" placeholder="请输入公告标题" />
        </label>
        <label>
          <span>分类</span>
          <a-select v-model:value="form.category">
            <a-select-option value="system">系统公告</a-select-option>
            <a-select-option value="business">业务通知</a-select-option>
            <a-select-option value="security">安全预警</a-select-option>
          </a-select>
        </label>
        <label>
          <span>级别</span>
          <a-select v-model:value="form.level">
            <a-select-option value="normal">普通</a-select-option>
            <a-select-option value="important">重要</a-select-option>
            <a-select-option value="urgent">紧急</a-select-option>
          </a-select>
        </label>
        <label>
          <span>状态</span>
          <a-select v-model:value="form.status">
            <a-select-option value="published">立即发布</a-select-option>
            <a-select-option value="draft">保存草稿</a-select-option>
          </a-select>
        </label>
        <label style="justify-content: center">
          <a-checkbox v-model:checked="form.pinned">在工作台顶栏置顶展示</a-checkbox>
        </label>
        <label class="full">
          <span>正文内容</span>
          <a-textarea v-model:value="form.content" :rows="4" placeholder="请输入公告详细内容" />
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
