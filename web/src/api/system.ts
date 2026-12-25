import { http, type ListResult } from './request';

export interface SystemUser {
  id: number;
  username: string;
  realName: string;
  roleId: number;
  roleName: string;
  deptId: number;
  deptName: string;
  status: number;
  createdAt: string;
}

export interface SystemRole {
  id: number;
  code: string;
  name: string;
  permissions: string[];
}

export interface RolePayload {
  code: string;
  name: string;
  permissions: string[];
}

export interface PermissionItem {
  code: string;
  label: string;
}

export interface PermissionGroup {
  group: string;
  items: PermissionItem[];
}

export interface SystemMenu {
  id: number;
  parentId: number;
  name: string;
  title: string;
  path: string;
  component: string;
  icon: string;
  type: 'dir' | 'menu';
  sort: number;
  permissionCode: string;
  keepAlive: boolean;
  children?: SystemMenu[];
}

export interface MenuPayload {
  parentId: number;
  name: string;
  title: string;
  path: string;
  component: string;
  icon: string;
  type: 'dir' | 'menu';
  sort: number;
  permissionCode: string;
  keepAlive: boolean;
}

export interface SystemDept {
  id: number;
  parentId: number;
  name: string;
  code: string;
  leader: string;
  phone: string;
  sort: number;
  status: number;
  userCount: number;
  createdAt: string;
  updatedAt: string;
  children?: SystemDept[];
}

export interface DeptPayload {
  parentId: number;
  name: string;
  code: string;
  leader: string;
  phone: string;
  sort: number;
  status: number;
}

export interface DictType {
  id: number;
  code: string;
  name: string;
  status: number;
  remark: string;
  itemCount: number;
  createdAt: string;
  updatedAt: string;
}

export interface DictTypePayload {
  code: string;
  name: string;
  status: number;
  remark: string;
}

export interface DictItem {
  id: number;
  typeId: number;
  label: string;
  value: string;
  sort: number;
  status: number;
  remark: string;
  createdAt: string;
  updatedAt: string;
}

export interface DictItemPayload {
  label: string;
  value: string;
  sort: number;
  status: number;
  remark: string;
}

export interface OperationLog {
  id: number;
  userId: number;
  username: string;
  module: string;
  action: string;
  method: string;
  path: string;
  target: string;
  statusCode: number;
  durationMs: number;
  ip: string;
  createdAt: string;
}

export interface UserPayload {
  username?: string;
  realName?: string;
  password?: string;
  roleId?: number;
  deptId?: number;
  status?: number;
}

export const systemApi = {
  users: (params: { page?: number; pageSize?: number; keyword?: string }) =>
    http.get<ListResult<SystemUser>>('/system/users', { params }),
  createUser: (payload: UserPayload) => http.post<{ id: number }>('/system/users', payload),
  updateUser: (id: number, payload: UserPayload) =>
    http.put<{ id: number }>(`/system/users/${id}`, payload),
  deleteUser: (id: number) => http.delete<{ deleted: number }>(`/system/users/${id}`),
  roles: () => http.get<{ items: SystemRole[] }>('/system/roles'),
  createRole: (payload: RolePayload) => http.post<{ id: number }>('/system/roles', payload),
  updateRole: (id: number, payload: RolePayload) =>
    http.put<{ id: number }>(`/system/roles/${id}`, payload),
  deleteRole: (id: number) => http.delete<{ deleted: number }>(`/system/roles/${id}`),
  permissions: () => http.get<{ groups: PermissionGroup[] }>('/system/permissions'),
  menus: () => http.get<{ items: SystemMenu[] }>('/system/menus'),
  createMenu: (payload: MenuPayload) => http.post<{ id: number }>('/system/menus', payload),
  updateMenu: (id: number, payload: MenuPayload) =>
    http.put<{ id: number }>(`/system/menus/${id}`, payload),
  deleteMenu: (id: number) => http.delete<{ deleted: number }>(`/system/menus/${id}`),
  departments: () => http.get<{ items: SystemDept[] }>('/system/departments'),
  createDepartment: (payload: DeptPayload) => http.post<{ id: number }>('/system/departments', payload),
  updateDepartment: (id: number, payload: DeptPayload) =>
    http.put<{ id: number }>(`/system/departments/${id}`, payload),
  deleteDepartment: (id: number) => http.delete<{ deleted: number }>(`/system/departments/${id}`),
  dictTypes: () => http.get<{ items: DictType[] }>('/system/dicts'),
  createDictType: (payload: DictTypePayload) => http.post<{ id: number }>('/system/dicts', payload),
  updateDictType: (id: number, payload: DictTypePayload) =>
    http.put<{ id: number }>(`/system/dicts/${id}`, payload),
  deleteDictType: (id: number) => http.delete<{ deleted: number }>(`/system/dicts/${id}`),
  dictItems: (typeId: number) => http.get<{ items: DictItem[] }>(`/system/dicts/${typeId}/items`),
  createDictItem: (typeId: number, payload: DictItemPayload) =>
    http.post<{ id: number }>(`/system/dicts/${typeId}/items`, payload),
  updateDictItem: (typeId: number, itemId: number, payload: DictItemPayload) =>
    http.put<{ id: number }>(`/system/dicts/${typeId}/items/${itemId}`, payload),
  deleteDictItem: (typeId: number, itemId: number) =>
    http.delete<{ deleted: number }>(`/system/dicts/${typeId}/items/${itemId}`),
  logs: (params: { page?: number; pageSize?: number; keyword?: string; module?: string; method?: string }) =>
    http.get<ListResult<OperationLog>>('/system/logs', { params }),
};
