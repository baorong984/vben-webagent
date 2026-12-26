import { http, type ListResult } from './request';

export interface ApprovalItem {
  id: number;
  title: string;
  source: string;
  workflowId: string;
  module: string;
  actionType: string;
  riskLevel: 'low' | 'medium' | 'high';
  payload: Record<string, any>;
  reason: string;
  requesterId: number;
  requesterName: string;
  status: 'pending' | 'approved' | 'rejected' | 'cancelled';
  reviewerId: number;
  reviewerName: string;
  reviewComment: string;
  execResult: string;
  createdAt: string;
  reviewedAt: string;
}

export interface ApprovalListResult extends ListResult<ApprovalItem> {
  summary: { pending: number; approved: number; rejected: number };
}

export interface MCPToolDef {
  name: string;
  title?: string;
  description: string;
  category?: 'builtin' | 'data_tool' | 'workflow';
  inputSchema: Record<string, any>;
  annotations?: Record<string, any>;
}

export interface MCPOverview {
  serverName: string;
  serverVersion: string;
  protocolVersion: string;
  endpointPath: string;
  enabled: boolean;
  writeMode: string;
  counts: {
    totalTools: number;
    workflowTools: number;
    dataTools: number;
    builtinTools: number;
    resources: number;
    prompts: number;
    activeTokens: number;
    totalCalls: number;
  };
  tools: MCPToolDef[];
  resources: Array<{ uri: string; name: string; description: string; mimeType: string }>;
  prompts: Array<{ name: string; description: string; arguments: Array<{ name: string; description: string; required?: boolean }> }>;
}

export interface MCPTokenItem {
  id: number;
  name: string;
  tokenPrefix: string;
  userId: number;
  username: string;
  roleName: string;
  status: number;
  callCount: number;
  lastUsedAt: string;
  expiresAt: string;
  createdAt: string;
}

export interface MCPCallLogItem {
  id: number;
  userId: number;
  username: string;
  authMode: string;
  method: string;
  toolName: string;
  status: string;
  durationMs: number;
  summary: string;
  createdAt: string;
}

export interface BuiltinBenchmarkResult {
  task: string;
  status: 'passed' | 'failed';
  finishedAt: string;
  durationMs: number;
  metrics: { total: number; passed: number; failed: number; passRate: number };
  cases: Array<{ name: string; category: string; passed: boolean; detail: string }>;
}

export const governanceApi = {
  approvals: (params: { page?: number; pageSize?: number; keyword?: string; status?: string; riskLevel?: string; source?: string }) =>
    http.get<ApprovalListResult>('/approvals', { params }),
  createApproval: (payload: {
    title?: string;
    source?: string;
    workflowId?: string;
    module?: string;
    actionType?: string;
    riskLevel?: string;
    payload?: Record<string, any>;
    reason?: string;
  }) => http.post<ApprovalItem>('/approvals', payload),
  reviewApproval: (id: number, payload: { decision: 'approve' | 'reject'; comment?: string }) =>
    http.post<{ id: number; status: string; execResult: string }>(`/approvals/${id}/review`, payload),
  cancelApproval: (id: number) => http.post<{ id: number; status: string }>(`/approvals/${id}/cancel`),

  mcpOverview: () => http.get<MCPOverview>('/mcp/overview'),
  mcpTokens: () => http.get<{ items: MCPTokenItem[] }>('/mcp/tokens'),
  createMCPToken: (payload: { name: string; expiresInDays?: number }) =>
    http.post<{ id: number; name: string; token: string; tokenPrefix: string; expiresAt: string; createdAt: string }>('/mcp/tokens', payload),
  deleteMCPToken: (id: number) => http.delete<{ deleted: number }>(`/mcp/tokens/${id}`),
  mcpLogs: (params: { page?: number; pageSize?: number; keyword?: string; status?: string }) =>
    http.get<ListResult<MCPCallLogItem>>('/mcp/logs', { params }),
  mcpRpc: (payload: Record<string, any>) => http.post<any>('/mcp', payload),

  runRuntimeTool: (tool: string, args: Record<string, any>) =>
    http.post<any>('/tools/execute', { tool, args }),
  exportEvalDataset: (limit = 100) =>
    http.get<{ datasetVersion: string; generatedAt: string; totalCases: number; cases: any[] }>('/evals/dataset', {
      params: { limit },
    }),
  runBuiltinBenchmark: () => http.post<BuiltinBenchmarkResult>('/evals/benchmark'),
};
