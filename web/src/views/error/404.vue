<script setup lang="ts">
import { useRouter } from 'vue-router';

const router = useRouter();
</script>

<template>
  <div class="not-found">
    <a-result status="404" sub-title="页面不存在，或当前账号无权访问该页面。" title="404">
      <template #extra>
        <a-button type="primary" @click="router.replace('/dashboard')">返回首页</a-button>
      </template>
    </a-result>
  </div>
</template>

<style scoped>
.not-found {
  display: flex;
  min-height: 70vh;
  align-items: center;
  justify-content: center;
}
</style>
