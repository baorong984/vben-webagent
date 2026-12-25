import { http } from './request';

export interface UserInfo {
  userId: number;
  username: string;
  realName: string;
  roles: string[];
  roleName: string;
  homePath: string;
}

export interface MenuNode {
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
  children?: MenuNode[];
}

export const authApi = {
  login: (params: { username: string; password: string }) =>
    http.post<{ accessToken: string }>('/auth/login', params),
  logout: () => http.post<null>('/auth/logout'),
  codes: () => http.get<{ codes: string[] }>('/auth/codes'),
  userInfo: () => http.get<UserInfo>('/user/info'),
  menus: () => http.get<{ menus: MenuNode[]; homePath: string }>('/menu/all'),
};
