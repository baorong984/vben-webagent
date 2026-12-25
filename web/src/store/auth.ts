import { defineStore } from 'pinia';
import { computed, ref } from 'vue';

import { authApi, type UserInfo } from '@/api/auth';
import { getToken, setToken } from '@/api/request';

export const useAuthStore = defineStore('auth', () => {
  const token = ref(getToken());
  const userInfo = ref<UserInfo | null>(null);
  const codes = ref<string[]>([]);
  const loginLoading = ref(false);
  const isLoggedIn = computed(() => Boolean(token.value));

  async function login(params: { username: string; password: string }) {
    loginLoading.value = true;
    try {
      const { accessToken } = await authApi.login(params);
      setToken(accessToken);
      token.value = accessToken;
    } finally {
      loginLoading.value = false;
    }
  }

  async function fetchUserInfo() {
    const info = await authApi.userInfo();
    userInfo.value = info;
    return info;
  }

  async function fetchCodes() {
    const res = await authApi.codes();
    codes.value = res.codes || [];
    return codes.value;
  }

  function can(code: string): boolean {
    return codes.value.includes('*') || codes.value.includes(code);
  }

  function reset() {
    setToken('');
    token.value = '';
    userInfo.value = null;
    codes.value = [];
  }

  async function logout() {
    try {
      await authApi.logout();
    } catch {
      // stateless token: ignore logout errors
    }
    reset();
  }

  return {
    token,
    userInfo,
    codes,
    loginLoading,
    isLoggedIn,
    login,
    fetchUserInfo,
    fetchCodes,
    can,
    reset,
    logout,
  };
});
