import api from '@/api/index';

// 社区氛围：此刻的社区（在线/今日新增）与跨类型热榜。
// 两者都是公开接口，游客也能看——这正是「让路过的人觉得这里有人」的目的。

export interface CommunityPulse {
  online_users: number;
  online_visitors: number;
  online_total: number;
  active_today: number;
  new_users: number;
  new_contents: number;
  checkins: number;
  total_users: number;
  total_contents: number;
}

export interface HotItem {
  kind: 'novel' | 'blog' | 'thread' | 'feed';
  kind_label: string;
  id: number;
  title: string;
  cover: string;
  author_id: number;
  author_name: string;
  views: number;
  likes: number;
  comments: number;
  path: string;
  score: number;
}

export type HotPeriod = 'day' | 'week' | 'month';

export const communityApi = {
  pulse() {
    return api.get<{ code: number; data: CommunityPulse }>('/community/pulse');
  },
  hot(period: HotPeriod = 'week', limit = 10) {
    return api.get<{ code: number; data: { period: string; items: HotItem[] } }>('/community/hot', {
      params: { period, limit },
    });
  },
};
