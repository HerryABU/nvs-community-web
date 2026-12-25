import api from '@/api/index';

export interface LoginAnomaly {
  level: 'normal' | 'suspicious' | 'anomaly';
  reasons: string[];
  summary: string;
  risky: boolean;
  record_id: number;
}

export interface LoginRecordItem {
  id: number;
  user_id: number;
  method: string;
  browser: string;
  os: string;
  device_type: string;
  ip: string;
  region: string;
  risk_level: 'normal' | 'suspicious' | 'anomaly';
  /** 后端为 JSON 字符串数组，前端解析后展示 */
  reasons: string;
  user_agent: string;
  created_at: string;
}

export const loginSecurityApi = {
  /** 本人登录记录（分页，按时间倒序） */
  records(page = 1, pageSize = 20) {
    return api.get<{
      code: number;
      message: string;
      data: { total: number; anomaly_count: number; items: LoginRecordItem[] };
    }>('/me/login-records', { params: { page, page_size: pageSize } });
  },

  /** 主动退出所有设备（撤销全部刷新令牌并清除当前 HttpOnly Cookie） */
  logoutAll() {
    return api.post<{ code: number; message: string }>('/me/logout-all');
  },
};

/** 安全解析 reasons 字段（兼容空串 / 非法 JSON） */
export function parseReasons(raw?: string): string[] {
  if (!raw) return [];
  try {
    const parsed = JSON.parse(raw);
    return Array.isArray(parsed) ? parsed.filter((x): x is string => typeof x === 'string') : [];
  } catch {
    return [];
  }
}
