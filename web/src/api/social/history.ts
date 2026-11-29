import api from '@/api/index';

// 浏览足迹：看过什么、看了多久、看到哪一章。
// 埋点接口对游客静默成功（不落库），所以详情页不必先判断登录态再调用。

export type TrackKind = 'novel' | 'blog' | 'thread' | 'feed';

export interface HistoryItem {
  id: number;
  kind: TrackKind;
  target_id: number;
  title: string;
  cover: string;
  author_id: number;
  author_name: string;
  path: string;
  chapter: number;
  chapter_title: string;
  seconds: number;
  last_seconds: number;
  progress: number;
  opens: number;
  first_at: string;
  last_at: string;
}

export interface TrackViewPayload {
  kind: TrackKind;
  target_id: number;
  chapter?: number;
  progress?: number;
}

export interface TrackDwellPayload {
  kind: TrackKind;
  target_id: number;
  seconds: number;
  progress?: number;
  chapter?: number;
}

export const historyApi = {
  /** 记录一次浏览（服务端 30 分钟内同内容只计一次打开） */
  trackView(payload: TrackViewPayload) {
    return api.post<{ code: number }>('/track/view', payload);
  },
  /** 上报本次停留时长（秒）。小于 3 秒不计。 */
  trackDwell(payload: TrackDwellPayload) {
    return api.post<{ code: number }>('/track/dwell', payload);
  },
  /** 我的足迹，按最近时间倒序 */
  list(params: { kind?: TrackKind | ''; page?: number; page_size?: number } = {}) {
    return api.get<{ code: number; data: { items: HistoryItem[]; total: number; week_seconds: number } }>(
      '/me/history',
      { params },
    );
  },
  remove(id: number) {
    return api.delete<{ code: number }>(`/me/history/${id}`);
  },
  clear(kind?: TrackKind | '') {
    return api.delete<{ code: number }>('/me/history', { params: kind ? { kind } : {} });
  },
};

export const HISTORY_KIND_LABEL: Record<TrackKind, string> = {
  novel: '小说',
  blog: '博客',
  thread: '帖子',
  feed: '动态',
};
