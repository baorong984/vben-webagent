import axios, { type AxiosRequestConfig } from 'axios';
import { message } from 'ant-design-vue';

import { TOKEN_KEY } from '@/config/app';

export interface ApiEnvelope<T> {
  code: number;
  data: T;
  message: string;
}

export interface ListResult<T> {
  items: T[];
  total: number;
  page: number;
  pageSize: number;
}

const instance = axios.create({ baseURL: '/api', timeout: 30000 });

export function getToken(): string {
  return localStorage.getItem(TOKEN_KEY) || '';
}

export function setToken(token: string): void {
  if (token) {
    localStorage.setItem(TOKEN_KEY, token);
  } else {
    localStorage.removeItem(TOKEN_KEY);
  }
}

function extractErrorMessage(error: any): string {
  const data = error?.response?.data;
  const raw = data?.message ?? data?.detail ?? error?.message ?? '网络错误';
  return typeof raw === 'string' ? raw : '请求失败';
}

instance.interceptors.request.use((config) => {
  const token = getToken();
  if (token) {
    config.headers.Authorization = `Bearer ${token}`;
  }
  config.headers['Accept-Language'] = 'zh-CN';
  return config;
});

instance.interceptors.response.use(
  (resp) => {
    const body = resp.data;
    if (body && typeof body === 'object' && 'code' in body) {
      if (body.code === 0) {
        return body.data;
      }
      const msg = body.message || '请求失败';
      message.error(msg);
      return Promise.reject(new Error(msg));
    }
    return body;
  },
  (error) => {
    const status = error?.response?.status;
    const msg = extractErrorMessage(error);
    if (status === 401) {
      setToken('');
      if (!window.location.pathname.startsWith('/login')) {
        const redirect = encodeURIComponent(window.location.pathname + window.location.search);
        window.location.replace(`/login?redirect=${redirect}`);
      }
    }
    message.error(msg);
    return Promise.reject(new Error(msg));
  },
);

export function request<T = unknown>(config: AxiosRequestConfig): Promise<T> {
  return instance.request(config) as unknown as Promise<T>;
}

export const http = {
  get<T>(url: string, config?: AxiosRequestConfig): Promise<T> {
    return request<T>({ ...config, method: 'GET', url });
  },
  post<T>(url: string, data?: unknown, config?: AxiosRequestConfig): Promise<T> {
    return request<T>({ ...config, method: 'POST', url, data });
  },
  put<T>(url: string, data?: unknown, config?: AxiosRequestConfig): Promise<T> {
    return request<T>({ ...config, method: 'PUT', url, data });
  },
  delete<T>(url: string, config?: AxiosRequestConfig): Promise<T> {
    return request<T>({ ...config, method: 'DELETE', url });
  },
};
