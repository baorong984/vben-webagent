import axios, { type AxiosRequestConfig } from 'axios';
import { message } from 'ant-design-vue';

import { getToken } from './request';

const control = axios.create({ baseURL: '/admin-api', timeout: 30000 });

control.interceptors.request.use((config) => {
  const token = getToken();
  if (token) {
    config.headers.Authorization = `Bearer ${token}`;
  }
  return config;
});

control.interceptors.response.use(
  (resp) => resp.data,
  (error) => {
    const data = error?.response?.data;
    let msg: string = data?.detail ?? data?.message ?? error?.message ?? '控制面请求失败';
    if (typeof msg !== 'string') {
      msg = '控制面请求失败';
    }
    message.error(msg);
    return Promise.reject(new Error(msg));
  },
);

function request<T = unknown>(config: AxiosRequestConfig): Promise<T> {
  return control.request(config) as unknown as Promise<T>;
}

export interface KbStatus {
  ok: boolean;
  issues: string[];
  frontend: {
    project?: string;
    branch?: string;
    version?: string;
    generatedAt?: string;
    totalModules?: number;
  };
  backend: {
    project?: string;
    branch?: string;
    version?: string;
    generatedAt?: string;
    dialect?: string;
    migrationBaseline?: string;
    totalModules?: number;
    totalTables?: number;
  };
}

export interface KbModuleSummary {
  name: string;
  description: string;
  routePath?: string;
  capabilities?: string[];
  workflowCount?: number;
  actionCount?: number;
  hasWorkflows?: boolean;
  endpoints?: string[];
  permissionCodes?: string[];
  factTables?: string[];
  tableCount?: number;
  columnCount?: number;
}

export interface FrontendKbOverview {
  metadata: Record<string, any>;
  modules: KbModuleSummary[];
  validation: { ok: boolean; issues: string[] };
}

export interface BackendKbOverview {
  metadata: Record<string, any>;
  modules: KbModuleSummary[];
  validation: { ok: boolean; issues: string[] };
}

export interface WorkflowStep {
  type: string;
  description: string;
  params?: Record<string, any>;
}

export interface WorkflowParam {
  type?: string;
  description?: string;
  required?: boolean;
  enum?: string[];
  format?: string;
}

export interface WorkflowDef {
  id: string;
  name: string;
  description: string;
  crud: string;
  keywords?: string[];
  steps?: WorkflowStep[];
  params_schema?: Record<string, WorkflowParam>;
}

export interface WorkflowGroup {
  module: string;
  description: string;
  routePath: string;
  workflows: WorkflowDef[];
}

export interface ToolDef {
  name: string;
  title?: string;
  description?: string;
  stage?: string;
  access?: string;
  requires_confirm?: boolean;
  result_frame?: string;
  parameters?: any;
  outputs?: Array<{ name: string; type?: string; unit?: string; exposure?: string; description?: string }>;
  error_codes?: Array<{ code: string; retryable?: boolean; description?: string }>;
  example_tool_call?: any;
}

export interface ToolCatalog {
  catalog_version?: string;
  kind?: string;
  description?: string;
  handle_policy?: string;
  stages?: string[];
  exposure_classes?: string[];
  tools: ToolDef[];
}

export interface ContractItem {
  name: string;
  file: string;
  title?: string;
  version?: string;
  description?: string;
  source: string;
  frame_count?: number;
  frames?: string[];
}

export interface ModelProfile {
  id: number;
  name: string;
  base_url: string;
  model: string;
  has_api_key: boolean;
  active: boolean;
  updated_at: string;
}

export interface ModelProfileInput {
  name: string;
  base_url: string;
  model: string;
  api_key?: string;
  active: boolean;
}

export interface ForwarderHealth {
  reachable: boolean;
  error?: string;
  forwarder?: {
    status?: string;
    profile?: string;
    model?: string;
    profiles?: Record<string, string>;
  };
}

export interface EvalResultItem {
  file: string;
  task?: string;
  status?: string;
  finished_at?: string;
  metrics?: Record<string, any> | null;
  size: number;
  error?: string;
}

export interface TraceItem {
  file: string;
  size: number;
  modified_at: string;
}

export interface EvalsOverview {
  configured: boolean;
  tests: string[];
  results: EvalResultItem[];
  traces: TraceItem[];
}

export interface TraceDetail {
  file: string;
  entries: any[];
  total_lines: number;
  truncated: boolean;
}

export interface ControlStatus {
  status: string;
  service: string;
  version: string;
  kb: {
    ok: boolean;
    issues: number;
    frontend_version?: string;
    backend_version?: string;
  };
  forwarder: ForwarderHealth;
  lab: { root_configured: boolean };
}

export const controlApi = {
  kbStatus: () => request<KbStatus>({ method: 'GET', url: '/kb/status' }),
  frontendKb: () => request<FrontendKbOverview>({ method: 'GET', url: '/kb/frontend' }),
  frontendModule: (name: string) =>
    request<any>({ method: 'GET', url: `/kb/frontend/modules/${encodeURIComponent(name)}` }),
  frontendWorkflows: () =>
    request<{ metadata: Record<string, any>; groups: WorkflowGroup[] }>({
      method: 'GET',
      url: '/kb/frontend/workflows',
    }),
  backendKb: () => request<BackendKbOverview>({ method: 'GET', url: '/kb/backend' }),
  backendModule: (name: string) =>
    request<any>({ method: 'GET', url: `/kb/backend/modules/${encodeURIComponent(name)}` }),
  tools: () => request<ToolCatalog>({ method: 'GET', url: '/kb/tools' }),
  contracts: () => request<{ items: ContractItem[]; source: string }>({ method: 'GET', url: '/contracts' }),
  contract: (name: string) =>
    request<any>({ method: 'GET', url: `/contracts/${encodeURIComponent(name)}` }),
  models: () => request<{ items: ModelProfile[] }>({ method: 'GET', url: '/models/profiles' }),
  createModel: (payload: ModelProfileInput) =>
    request<ModelProfile>({ method: 'POST', url: '/models/profiles', data: payload }),
  updateModel: (id: number, payload: ModelProfileInput) =>
    request<ModelProfile>({ method: 'PUT', url: `/models/profiles/${id}`, data: payload }),
  deleteModel: (id: number) =>
    request<{ deleted: number }>({ method: 'DELETE', url: `/models/profiles/${id}` }),
  activateModel: (id: number) =>
    request<ModelProfile>({ method: 'POST', url: `/models/profiles/${id}/activate` }),
  forwarderHealth: () => request<ForwarderHealth>({ method: 'GET', url: '/models/health' }),
  evalsOverview: () => request<EvalsOverview>({ method: 'GET', url: '/evals/overview' }),
  evalResult: (file: string) =>
    request<any>({ method: 'GET', url: `/evals/results/${encodeURIComponent(file)}` }),
  trace: (file: string) =>
    request<TraceDetail>({ method: 'GET', url: `/traces/${encodeURIComponent(file)}` }),
  systemStatus: () => request<ControlStatus>({ method: 'GET', url: '/system/status' }),
};
