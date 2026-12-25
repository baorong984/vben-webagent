<script setup lang="ts">
import * as echarts from 'echarts';
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue';

const props = defineProps<{
  result: any;
  view?: string;
  chartTypeOverride?: string;
}>();

const emit = defineEmits<{
  (e: 'update:view', value: 'chart' | 'table'): void;
}>();

const PALETTE = ['#2563eb', '#10b981', '#f59e0b', '#ef4444', '#8b5cf6', '#06b6d4', '#ec4899', '#64748b'];

const chartEl = ref<HTMLDivElement | null>(null);
let chart: echarts.ECharts | null = null;

const columns = computed<Array<{ name: string; label: string }>>(() =>
  Array.isArray(props.result?.columns) ? props.result.columns : [],
);
const rows = computed<any[][]>(() => (Array.isArray(props.result?.rows) ? props.result.rows : []));
const hasChart = computed(() => {
  const spec = props.result?.chart_spec;
  return Boolean(spec && spec.chart_type && Array.isArray(spec.series) && spec.series.length > 0);
});
const currentView = computed<'chart' | 'table'>(() => (props.view === 'chart' && hasChart.value ? 'chart' : 'table'));

const tableColumns = computed(() =>
  columns.value.map((col, idx) => ({
    title: col.label || col.name,
    dataIndex: `c${idx}`,
    key: col.name || `c${idx}`,
    ellipsis: true,
  })),
);

const tableData = computed(() =>
  rows.value.map((row, rowIdx) => {
    const record: Record<string, any> = { key: rowIdx };
    row.forEach((cell, colIdx) => {
      record[`c${colIdx}`] = cell;
    });
    return record;
  }),
);

function buildOption(): any | null {
  const spec = props.result?.chart_spec;
  if (!spec || !columns.value.length) {
    return null;
  }
  const colIndex: Record<string, number> = {};
  columns.value.forEach((col, idx) => {
    colIndex[String(col.name).toLowerCase()] = idx;
  });
  const getCell = (row: any[], key: string): any => {
    const idx = colIndex[String(key).toLowerCase()];
    return idx === undefined ? undefined : row[idx];
  };
  const seriesSpec: Array<{ key: string; label?: string; y_axis_index?: number }> = Array.isArray(spec.series)
    ? spec.series
    : [];
  const categoryKey = spec.category_key || columns.value[0]?.name;
  const categories = rows.value.map((row) => String(getCell(row, categoryKey) ?? ''));
  const chartType: string = props.chartTypeOverride || spec.chart_type;

  if (chartType === 'pie') {
    const first = seriesSpec[0];
    if (!first) {
      return null;
    }
    return {
      tooltip: { trigger: 'item' },
      legend: { bottom: 0, textStyle: { color: '#64748b' } },
      series: [
        {
          name: first.label || first.key,
          type: 'pie',
          radius: ['40%', '68%'],
          center: ['50%', '46%'],
          itemStyle: { borderColor: '#fff', borderRadius: 6, borderWidth: 2 },
          label: { color: '#475569', formatter: '{b}: {d}%' },
          color: PALETTE,
          data: rows.value.map((row) => ({
            name: String(getCell(row, categoryKey) ?? ''),
            value: Number(getCell(row, first.key) ?? 0),
          })),
        },
      ],
    };
  }

  const horizontal = chartType === 'horizontal_bar';
  const numericSeries = seriesSpec.filter((item) => colIndex[String(item.key).toLowerCase()] !== undefined);
  if (!numericSeries.length) {
    return null;
  }
  const dualAxis = chartType === 'dual_axis' || numericSeries.some((item) => item.y_axis_index === 1);
  const echartsType = chartType === 'line' ? 'line' : 'bar';
  const series = numericSeries.map((item, idx) => ({
    name: item.label || item.key,
    type: echartsType,
    stack: chartType === 'stacked_bar' ? 'total' : undefined,
    smooth: echartsType === 'line',
    barMaxWidth: 34,
    yAxisIndex: dualAxis && item.y_axis_index === 1 ? 1 : 0,
    itemStyle: {
      color: PALETTE[idx % PALETTE.length],
      borderRadius: echartsType === 'bar' ? (horizontal ? [0, 4, 4, 0] : [4, 4, 0, 0]) : 0,
    },
    data: rows.value.map((row) => Number(getCell(row, item.key) ?? 0)),
  }));

  const valueAxis = {
    type: 'value',
    splitLine: { lineStyle: { color: '#eef2f7' } },
    axisLabel: { color: '#94a3b8' },
  };
  const categoryAxis = {
    type: 'category',
    data: categories,
    axisLabel: { color: '#64748b' },
    axisLine: { lineStyle: { color: '#e2e8f0' } },
  };

  const yUnits: string[] = Array.isArray(spec.y_axis_units) ? spec.y_axis_units : [];
  return {
    tooltip: { trigger: 'axis' },
    legend: { top: 0, textStyle: { color: '#64748b' } },
    grid: { left: 16, right: dualAxis ? 56 : 20, top: 42, bottom: 12, containLabel: true },
    xAxis: horizontal ? valueAxis : categoryAxis,
    yAxis: horizontal
      ? { ...categoryAxis, inverse: true }
      : [
          { ...valueAxis, name: yUnits[0] || '' },
          ...(dualAxis
            ? [{ ...valueAxis, name: yUnits[1] || '', splitLine: { show: false } }]
            : []),
        ],
    series,
  };
}

function disposeChart() {
  chart?.dispose();
  chart = null;
}

function renderChart() {
  if (currentView.value !== 'chart') {
    disposeChart();
    return;
  }
  void nextTick(() => {
    if (!chartEl.value) {
      return;
    }
    const option = buildOption();
    if (!option) {
      disposeChart();
      return;
    }
    if (!chart) {
      chart = echarts.init(chartEl.value);
    }
    chart.setOption(option, true);
    chart.resize();
  });
}

function handleResize() {
  chart?.resize();
}

function setView(view: 'chart' | 'table') {
  if (view === 'chart' && !hasChart.value) {
    return;
  }
  emit('update:view', view);
}

watch(
  () => [props.result, props.view, props.chartTypeOverride],
  () => {
    renderChart();
  },
  { deep: true },
);

onMounted(() => {
  window.addEventListener('resize', handleResize);
  renderChart();
});

onBeforeUnmount(() => {
  window.removeEventListener('resize', handleResize);
  disposeChart();
});
</script>

<template>
  <div class="data-card">
    <div class="data-head">
      <div class="data-title-row">
        <span class="data-title">{{ result.title || '查询结果' }}</span>
        <a-tag :bordered="false">共 {{ result.total ?? rows.length }} 行</a-tag>
        <a-tag v-if="result.truncated" color="orange">已截断</a-tag>
      </div>
      <div v-if="hasChart" class="view-switch">
        <button
          class="view-btn"
          :class="{ active: currentView === 'chart' }"
          type="button"
          @click="setView('chart')"
        >
          图表
        </button>
        <button
          class="view-btn"
          :class="{ active: currentView === 'table' }"
          type="button"
          @click="setView('table')"
        >
          表格
        </button>
      </div>
    </div>

    <div v-if="result.summary" class="data-summary">
      <span class="summary-mark">解</span>
      <span>{{ result.summary }}</span>
    </div>

    <div v-show="currentView === 'chart'" ref="chartEl" class="chart-box" />

    <div v-show="currentView === 'table'">
      <a-table
        :columns="tableColumns"
        :data-source="tableData"
        :locale="{ emptyText: '未查询到符合条件的数据' }"
        :pagination="false"
        :scroll="{ x: 'max-content' }"
        bordered
        size="small"
      />
    </div>
  </div>
</template>

<style scoped>
.data-card {
  margin-top: 10px;
  padding: 12px 14px 14px;
  border: 1px solid #dbe6f6;
  border-radius: 12px;
  background: #fbfdff;
}

.data-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 8px;
}

.data-title-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}

.data-title {
  color: #0f172a;
  font-size: 14px;
  font-weight: 600;
}

.view-switch {
  display: inline-flex;
  padding: 2px;
  border-radius: 8px;
  background: #e8eef9;
}

.view-btn {
  padding: 3px 12px;
  border: none;
  border-radius: 6px;
  background: transparent;
  color: #64748b;
  font-size: 12px;
  cursor: pointer;
}

.view-btn.active {
  background: #fff;
  color: #2563eb;
  font-weight: 550;
  box-shadow: 0 1px 2px rgb(15 23 42 / 10%);
}

.data-summary {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  margin-bottom: 10px;
  padding: 9px 12px;
  border-radius: 8px;
  background: #eef6ff;
  color: #1e3a8a;
  font-size: 13px;
  line-height: 1.65;
}

.summary-mark {
  display: inline-flex;
  width: 20px;
  height: 20px;
  flex: 0 0 20px;
  align-items: center;
  justify-content: center;
  margin-top: 1px;
  border-radius: 6px;
  background: #2563eb;
  color: #fff;
  font-size: 11px;
  font-weight: 600;
}

.chart-box {
  width: 100%;
  height: 300px;
}
</style>
