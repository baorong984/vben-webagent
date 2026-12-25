import { http, type ListResult } from './request';

export interface ConversationItem {
  id: number;
  title: string;
  scene: string;
  createdAt: string;
  updatedAt: string;
  recordCount: number;
}

export interface ChatRecordItem {
  id: number;
  conversationId: number;
  scene: string;
  question: string;
  answer: string;
  model: string;
  status: string;
  errorMsg: string;
  durationMs: number;
  createdAt: string;
}

export interface AuditItem {
  id: number;
  conversationId: number;
  question: string;
  sqlDraft: string;
  executedSql: string;
  guardStatus: string;
  rowCount: number;
  truncated: boolean;
  errorText: string;
  durationMs: number;
  createdAt: string;
}

export interface TrendPoint {
  date: string;
  total: number;
  ok: number;
  avgDurationMs: number;
}

export interface NameCount {
  name: string;
  count: number;
}

export interface TicketTrendPoint {
  date: string;
  ticketCount: number;
  amount: number;
}

export interface RecentTicket {
  id: number;
  customerId: number;
  customerName: string;
  title: string;
  category: string;
  status: string;
  priority: string;
  amount: number;
  contactPhone: string;
  createdDate: string;
}

export interface BusinessStats {
  customerCount: number;
  ticketCount: number;
  activeTicketCount: number;
  totalAmount: number;
  statusBreakdown: NameCount[];
  categoryBreakdown: NameCount[];
  priorityBreakdown: NameCount[];
  trend: TicketTrendPoint[];
  recentTickets: RecentTicket[];
}

export interface DashboardStats {
  conversationCount: number;
  recordCount: number;
  okCount: number;
  errorCount: number;
  interruptedCount: number;
  dataQueryCount: number;
  successRate: number;
  avgDurationMs: number;
  trend: TrendPoint[];
  recentRecords: ChatRecordItem[];
  business: BusinessStats;
}

export interface GatewayHealth {
  status: string;
  service: string;
  mode: string;
  lab_configured: boolean;
  time: string;
}

export const conversationApi = {
  list: (params: { page?: number; pageSize?: number; keyword?: string }) =>
    http.get<ListResult<ConversationItem>>('/conversations', { params }),
  messages: (id: number, limit = 100) =>
    http.get<{ items: ChatRecordItem[] }>(`/conversations/${id}/messages`, { params: { limit } }),
  remove: (id: number) => http.delete<{ deleted: number }>(`/conversations/${id}`),
  batchRemove: (ids: number[]) =>
    http.post<{ deleted: number }>('/conversations/batch-delete', { ids }),
  records: (params: { page?: number; pageSize?: number; status?: string; scene?: string; keyword?: string }) =>
    http.get<ListResult<ChatRecordItem>>('/records', { params }),
  audits: (params: { page?: number; pageSize?: number; guardStatus?: string }) =>
    http.get<ListResult<AuditItem>>('/audits', { params }),
  dashboard: () => http.get<DashboardStats>('/dashboard/stats'),
  gatewayHealth: () => http.get<GatewayHealth>('/healthz'),
};
