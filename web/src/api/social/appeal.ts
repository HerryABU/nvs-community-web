import api from '@/api/index';

export interface Appeal {
  id: number;
  appellant_id: number;
  target_type: string;
  target_id: number;
  source: string;
  decision_reason: string;
  reason: string;
  status: 'pending' | 'accepted' | 'rejected';
  verdict: string;
  handler_id?: number;
  resolved_at?: string;
  created_at: string;
}

export const appealApi = {
  /** 提交处置申诉 */
  create(data: {
    target_type: string;
    target_id: number;
    source?: string;
    decision_reason?: string;
    reason: string;
  }) {
    return api.post<{ code: number; data: Appeal }>('/appeals', data);
  },
  /** 我的申诉与处理结果 */
  mine() {
    return api.get<{ code: number; data: { list: Appeal[] } }>('/me/appeals');
  },
};

export const APPEAL_STATUS_LABEL: Record<string, string> = {
  pending: '处理中',
  accepted: '申诉成立',
  rejected: '维持原处理',
};

export const APPEAL_TARGET_LABEL: Record<string, string> = {
  novel: '作品',
  chapter: '章节',
  blog: '博客',
  thread: '帖子',
  post: '回复',
  comment: '评论',
  feed: '动态',
  forum: '论坛',
};
