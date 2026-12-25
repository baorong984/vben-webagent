<script setup lang="ts">
import { ReloadOutlined, SearchOutlined } from '@ant-design/icons-vue';
import { onMounted, ref } from 'vue';

import type { OperationLog } from '@/api/system';
import { systemApi } from '@/api/system';
import logsModule from '@/agent/modules/system-logs.js';
import { useAgentRuntime } from '@/agent/runtime.js';
import { registerModule } from '@/agent/toolRegistry.js';
import { formatLocal } from '@/utils/time';

registerModule(logsModule);

const loading = ref(false);
const items = ref<OperationLog[]>([]);
const total = ref(0);
const page = ref(1);
const pageSize = ref(10);
const keyword = ref('');
const moduleFilter = ref<string | undefined>(undefined);
const methodFilter = ref<string | undefined>(undefined);

const moduleOptions = ['客户管理', '工单管理', '用户管理', '角色权限', '菜单管理', '部门管理', '字典管理'];
const methodColor: Record<string, string> = { POST: 'blue', PUT: 'orange', DELETE: 'red' };

const columns = [
  { title: '时间', dataIndex: 'createdAt', key: 'createdAt', width: 150 },
  { title: '操作人', dataIndex: 'username', key: 'username', width: 110 },
  { title: '模块', dataIndex: 'module', key: 'module', width: 110 },
  { title: '动作', dataIndex: 'action', key: 'action', width: 100 },
  { title: '方法', dataIndex: 'method', key: 'method', width: 86 },
  { title: '路径', dataIndex: 'path', key: 'path', ellipsis: true },
  { title: '状态码', dataIndex: 'statusCode', key: 'statusCode', width: 84 },
  { title: '耗时', dataIndex: 'durationMs', key: 'durationMs', width: 86 },
  { title: 'IP', dataIndex: 'ip', key: 'ip', width: 120 },
];

async function load(targetPage = page.value) {
  loading.value = true;
  try {
    const res = await systemApi.logs({
      page: targetPage,
      pageSize: pageSize.value,
      keyword: keyword.value.trim() || undefined,
      module: moduleFilter.value || undefined,
      method: methodFilter.value || undefined,
    });
    items.value = res.items || [];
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

function applyLogFilterParams(params: Record<string, any>) {
  if ('keyword' in params) {
    keyword.value = String(params.keyword ?? '');
  }
  if ('module' in params) {
    moduleFilter.value = params.module ? String(params.module) : undefined;
  }
  if ('method' in params) {
    methodFilter.value = params.method ? String(params.method).toUpperCase() : undefined;
  }
}

function reset() {
  keyword.value = '';
  moduleFilter.value = undefined;
  methodFilter.value = undefined;
  search();
}

function onPageChange(targetPage: number, size: number) {
  pageSize.value = size;
  void load(targetPage);
}

useAgentRuntime('system-logs', {
  getContext: () => ({
    keyword: keyword.value || '',
    module: moduleFilter.value || '',
    method: methodFilter.value || '',
    total: total.value,
    visibleLogs: items.value.slice(0, 5).map((item) => ({
      username: item.username,
      module: item.module,
      action: item.action,
      method: item.method,
      statusCode: item.statusCode,
    })),
  }),
  runStep: async (step: any, ctx: any) => {
    const params = step.params || {};
    const workflowParams = ctx?.params || {};
    if (step.type === 'form_fill') {
      if (params.form !== 'log-filter') {
        return false;
      }
      const value = String(params.value ?? '');
      if (params.field === 'keyword') {
        keyword.value = value;
      } else if (params.field === 'module') {
        moduleFilter.value = value || undefined;
      } else if (params.field === 'method') {
        methodFilter.value = value ? value.toUpperCase() : undefined;
      } else {
        return false;
      }
      return { handled: true };
    }
    if (step.type === 'click' && params.selector === 'log-search') {
      applyLogFilterParams(workflowParams);
      await search();
      return { handled: true, message: `已筛选操作日志，共 ${total.value} 条` };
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
        <h2 class="page-title">操作日志</h2>
        <div class="page-subtitle">记录后台增删改操作（不保存请求体与密码等敏感内容）</div>
      </div>
      <a-button :loading="loading" @click="load()">
        <template #icon><ReloadOutlined /></template>
        刷新
      </a-button>
    </div>

    <div class="card card-pad">
      <div id="log-filter" class="toolbar">
        <a-input
          id="log-filter-keyword"
          v-model:value="keyword"
          allow-clear
          placeholder="用户名 / 模块 / 路径关键字"
          style="width: 240px"
          @press-enter="search"
        >
          <template #prefix><SearchOutlined style="color: #94a3b8" /></template>
        </a-input>
        <a-select v-model:value="moduleFilter" allow-clear placeholder="模块" style="width: 140px">
          <a-select-option v-for="item in moduleOptions" :key="item" :value="item">{{ item }}</a-select-option>
        </a-select>
        <a-select v-model:value="methodFilter" allow-clear placeholder="请求方法" style="width: 120px">
          <a-select-option value="POST">POST</a-select-option>
          <a-select-option value="PUT">PUT</a-select-option>
          <a-select-option value="DELETE">DELETE</a-select-option>
        </a-select>
        <a-button id="log-search" type="primary" @click="search">查询</a-button>
        <a-button @click="reset">重置</a-button>
        <span class="muted" style="margin-left: auto; font-size: 12px">共 {{ total }} 条日志</span>
      </div>

      <a-table
        :columns="columns"
        :data-source="items"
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
          <template v-if="column.key === 'createdAt'">
            <span class="muted">{{ formatLocal(record.createdAt, 'YYYY-MM-DD HH:mm:ss') }}</span>
          </template>
          <template v-else-if="column.key === 'method'">
            <a-tag :color="methodColor[record.method]" :bordered="false">{{ record.method }}</a-tag>
          </template>
          <template v-else-if="column.key === 'path'">
            <span class="mono">{{ record.path }}{{ record.target ? ` / ${record.target}` : '' }}</span>
          </template>
          <template v-else-if="column.key === 'statusCode'">
            <a-tag :color="record.statusCode < 400 ? 'green' : 'red'" :bordered="false">
              {{ record.statusCode }}
            </a-tag>
          </template>
          <template v-else-if="column.key === 'durationMs'">
            <span class="muted">{{ record.durationMs }} ms</span>
          </template>
        </template>
      </a-table>
    </div>
  </div>
</template>
