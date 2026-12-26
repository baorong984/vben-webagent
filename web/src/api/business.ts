import { http, type ListResult } from './request';

export interface CustomerItem {
  id: number;
  name: string;
  region: string;
  contactPhone: string;
  ticketCount: number;
  orderCount?: number;
}

export interface CustomerInput {
  name: string;
  region: string;
  contactPhone: string;
}

export interface TicketItem {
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

export interface TicketInput {
  customerId: number;
  title: string;
  category: string;
  status: string;
  priority: string;
  amount: number;
  contactPhone: string;
  createdDate: string;
}

export interface TicketQuery {
  page?: number;
  pageSize?: number;
  keyword?: string;
  status?: string;
  category?: string;
  priority?: string;
  customerId?: number;
}

export interface OrderItem {
  id: number;
  orderNo: string;
  customerId: number;
  customerName: string;
  title: string;
  productType: string;
  status: string;
  amount: number;
  ownerName: string;
  contactPhone: string;
  signedDate: string;
}

export interface OrderInput {
  orderNo?: string;
  customerId: number;
  title: string;
  productType: string;
  status: string;
  amount: number;
  ownerName: string;
  contactPhone: string;
  signedDate: string;
}

export interface OrderQuery {
  page?: number;
  pageSize?: number;
  keyword?: string;
  status?: string;
  productType?: string;
  customerId?: number;
}

export const businessApi = {
  customers: (params: { page?: number; pageSize?: number; keyword?: string; region?: string }) =>
    http.get<ListResult<CustomerItem>>('/biz/customers', { params }),
  createCustomer: (payload: CustomerInput) => http.post<{ id: number }>('/biz/customers', payload),
  updateCustomer: (id: number, payload: CustomerInput) =>
    http.put<{ id: number }>(`/biz/customers/${id}`, payload),
  deleteCustomer: (id: number) => http.delete<{ deleted: number }>(`/biz/customers/${id}`),
  tickets: (params: TicketQuery) => http.get<ListResult<TicketItem>>('/biz/tickets', { params }),
  createTicket: (payload: TicketInput) => http.post<{ id: number }>('/biz/tickets', payload),
  updateTicket: (id: number, payload: TicketInput) =>
    http.put<{ id: number }>(`/biz/tickets/${id}`, payload),
  deleteTicket: (id: number) => http.delete<{ deleted: number }>(`/biz/tickets/${id}`),
  orders: (params: OrderQuery) => http.get<ListResult<OrderItem>>('/biz/orders', { params }),
  createOrder: (payload: OrderInput) => http.post<{ id: number; orderNo: string }>('/biz/orders', payload),
  updateOrder: (id: number, payload: OrderInput) =>
    http.put<{ id: number; orderNo: string }>(`/biz/orders/${id}`, payload),
  deleteOrder: (id: number) => http.delete<{ deleted: number }>(`/biz/orders/${id}`),
};

export const CUSTOMER_REGIONS = ['华东', '华北', '华南', '西南'];
export const ORDER_PRODUCT_TYPES = ['标准版', '企业版', '私有化部署'];
export const ORDER_STATUSES = [
  { value: 'pending', label: '待付款' },
  { value: 'paid', label: '已付款' },
  { value: 'delivering', label: '交付中' },
  { value: 'completed', label: '已完成' },
  { value: 'cancelled', label: '已取消' },
];
export const TICKET_CATEGORIES = ['巡检', '维修', '咨询'];
export const TICKET_STATUSES = [
  { value: 'open', label: '待处理' },
  { value: 'processing', label: '处理中' },
  { value: 'resolved', label: '已解决' },
  { value: 'closed', label: '已关闭' },
];
export const TICKET_PRIORITIES = [
  { value: 'low', label: '低' },
  { value: 'medium', label: '中' },
  { value: 'high', label: '高' },
];
