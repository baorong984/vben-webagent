<script setup lang="ts">
import 'dayjs/locale/zh-cn';

import zhCN from 'ant-design-vue/es/locale/zh_CN';
</script>

<template>
  <a-config-provider
    :locale="zhCN"
    :theme="{ token: { colorPrimary: '#2563eb', borderRadius: 8, fontFamily: 'inherit' } }"
  >
    <router-view />
  </a-config-provider>
</template>
