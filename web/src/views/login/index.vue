<script setup lang="ts">
import { LockOutlined, SafetyOutlined, UserOutlined } from '@ant-design/icons-vue';
import { reactive, ref } from 'vue';
import { useRoute, useRouter } from 'vue-router';

import { useAccessStore } from '@/store/access';
import { useAuthStore } from '@/store/auth';
import { useTabsStore } from '@/store/tabs';

const route = useRoute();
const router = useRouter();
const auth = useAuthStore();
const access = useAccessStore();
const tabs = useTabsStore();

const form = reactive({ username: 'admin', password: 'admin123' });
const errorMsg = ref('');

function fill(username: string, password: string) {
  form.username = username;
  form.password = password;
  errorMsg.value = '';
}

async function handleSubmit() {
  errorMsg.value = '';
  if (!form.username.trim() || !form.password) {
    errorMsg.value = '请输入用户名和密码';
    return;
  }
  try {
    await auth.login({ username: form.username.trim(), password: form.password });
    access.reset();
    tabs.reset();
    const redirect = typeof route.query.redirect === 'string' ? route.query.redirect : '';
    await router.replace(redirect && redirect.startsWith('/') ? redirect : '/dashboard');
  } catch (error: any) {
    errorMsg.value = error?.message || '登录失败';
  }
}
</script>

<template>
  <div class="login-page">
    <div class="login-hero">
      <div class="hero-brand">
        <div class="brand-mark">WA</div>
        <span>WebAgent Console</span>
      </div>
      <h1>统一流、工作流、问数与评测<br />的开源管理后台</h1>
      <p class="hero-desc">
        借鉴成熟后台管理系统的设计语言，面向 WebAgent 运行期构建的全栈控制台：
        SSE 调试、会话留痕、知识库资产、工具契约与模型档位，一处掌控。
      </p>
      <ul class="hero-points">
        <li>
          <span class="dot" />
          <div>
            <b>统一流调试台</b>
            <span>12 帧 SSE 可视化、原始帧时间线、页面上下文注入</span>
          </div>
        </li>
        <li>
          <span class="dot" />
          <div>
            <b>Go 运行时网关</b>
            <span>鉴权、SSE 心跳、问数只读守卫与审计、零密钥浏览器</span>
          </div>
        </li>
        <li>
          <span class="dot" />
          <div>
            <b>FastAPI 控制面</b>
            <span>双知识库、工作流资产、工具目录、契约与评测追踪</span>
          </div>
        </li>
      </ul>
      <div class="hero-foot">MIT License · Copyright (c) 2026 WebAgent Console Contributors</div>
    </div>

    <div class="login-panel">
      <div class="login-box">
        <h2>欢迎回来</h2>
        <p class="login-sub">登录以进入 WebAgent Console</p>

        <a-alert
          v-if="errorMsg"
          :message="errorMsg"
          class="login-error"
          show-icon
          type="error"
        />

        <form class="login-form" @submit.prevent="handleSubmit">
          <label class="field-label">用户名</label>
          <a-input v-model:value="form.username" autocomplete="username" placeholder="请输入用户名" size="large">
            <template #prefix><UserOutlined style="color: #94a3b8" /></template>
          </a-input>

          <label class="field-label">密码</label>
          <a-input-password
            v-model:value="form.password"
            autocomplete="current-password"
            placeholder="请输入密码"
            size="large"
          >
            <template #prefix><LockOutlined style="color: #94a3b8" /></template>
          </a-input-password>

          <a-button
            :loading="auth.loginLoading"
            block
            class="login-btn"
            html-type="submit"
            size="large"
            type="primary"
          >
            登 录
          </a-button>
        </form>

        <div class="demo-box">
          <div class="demo-title"><SafetyOutlined /> 演示账号（首次启动自动创建）</div>
          <div class="demo-accounts">
            <button class="demo-chip" type="button" @click="fill('admin', 'admin123')">
              admin / admin123（管理员）
            </button>
            <button class="demo-chip" type="button" @click="fill('operator', 'operator123')">
              operator / operator123（运维观察员）
            </button>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.login-page {
  display: flex;
  min-height: 100vh;
  background: #f4f6fb;
}

.login-hero {
  position: relative;
  display: flex;
  width: 52%;
  max-width: 720px;
  flex-direction: column;
  justify-content: center;
  padding: 56px 64px;
  overflow: hidden;
  background:
    radial-gradient(900px 480px at 12% 8%, rgb(59 130 246 / 30%), transparent 60%),
    radial-gradient(700px 500px at 92% 92%, rgb(99 102 241 / 28%), transparent 60%),
    linear-gradient(156deg, #0b1220 0%, #111c33 55%, #172554 100%);
  color: #fff;
}

.hero-brand {
  display: flex;
  align-items: center;
  gap: 10px;
  margin-bottom: 48px;
  color: #e2e8f0;
  font-size: 15px;
  font-weight: 600;
  letter-spacing: 0.01em;
}

.brand-mark {
  display: flex;
  width: 36px;
  height: 36px;
  align-items: center;
  justify-content: center;
  border-radius: 10px;
  background: linear-gradient(135deg, #3b82f6, #6366f1);
  color: #fff;
  font-size: 13px;
  font-weight: 700;
}

.login-hero h1 {
  margin: 0 0 18px;
  font-size: 34px;
  font-weight: 650;
  line-height: 1.35;
  letter-spacing: -0.01em;
}

.hero-desc {
  max-width: 520px;
  margin: 0 0 34px;
  color: #94a3b8;
  font-size: 14px;
  line-height: 1.8;
}

.hero-points {
  display: flex;
  flex-direction: column;
  gap: 18px;
  margin: 0;
  padding: 0;
  list-style: none;
}

.hero-points li {
  display: flex;
  align-items: flex-start;
  gap: 12px;
}

.hero-points .dot {
  width: 8px;
  height: 8px;
  margin-top: 7px;
  flex: 0 0 8px;
  border-radius: 50%;
  background: #60a5fa;
  box-shadow: 0 0 0 4px rgb(96 165 250 / 18%);
}

.hero-points b {
  display: block;
  margin-bottom: 2px;
  color: #f1f5f9;
  font-size: 14px;
  font-weight: 600;
}

.hero-points span {
  color: #94a3b8;
  font-size: 13px;
  line-height: 1.6;
}

.hero-foot {
  position: absolute;
  left: 64px;
  bottom: 28px;
  color: #475569;
  font-size: 12px;
}

.login-panel {
  display: flex;
  flex: 1;
  align-items: center;
  justify-content: center;
  padding: 32px;
}

.login-box {
  width: 100%;
  max-width: 400px;
  padding: 36px 34px 28px;
  background: #fff;
  border: 1px solid var(--wa-border);
  border-radius: 16px;
  box-shadow: 0 24px 60px -30px rgb(15 23 42 / 30%);
}

.login-box h2 {
  margin: 0;
  color: #0f172a;
  font-size: 22px;
  font-weight: 650;
}

.login-sub {
  margin: 6px 0 24px;
  color: #64748b;
  font-size: 13px;
}

.login-error {
  margin-bottom: 14px;
}

.login-form {
  display: flex;
  flex-direction: column;
}

.field-label {
  margin: 12px 0 6px;
  color: #334155;
  font-size: 13px;
  font-weight: 500;
}

.login-btn {
  margin-top: 24px;
  height: 42px;
  font-weight: 550;
}

.demo-box {
  margin-top: 24px;
  padding-top: 18px;
  border-top: 1px dashed #e2e8f0;
}

.demo-title {
  margin-bottom: 10px;
  color: #64748b;
  font-size: 12px;
}

.demo-accounts {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.demo-chip {
  padding: 7px 10px;
  border: 1px solid #e2e8f0;
  border-radius: 8px;
  background: #f8fafc;
  color: #334155;
  font-size: 12px;
  text-align: left;
  cursor: pointer;
  transition: all 0.15s;
}

.demo-chip:hover {
  border-color: #93c5fd;
  background: #eff6ff;
  color: #1d4ed8;
}

@media (max-width: 960px) {
  .login-hero {
    display: none;
  }
}
</style>
