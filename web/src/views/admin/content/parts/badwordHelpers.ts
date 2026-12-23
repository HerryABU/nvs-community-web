export function searchModeLabel(m?: string) {
  const map: Record<string, string> = {
    endpoint: '/search 检索（先检索公开资料再归纳）',
    native: '模型原生联网（请求带联网检索参数）',
    prompt: '不联网（只用模型自身知识）',
    auto: '自动',
  };
  return map[m || ''] || m || '自动';
}
export function actionTag(a?: string) {
  const map: Record<string, string> = { mark: 'warning', replace: 'warning', delete: 'danger' };
  return (map[a || 'mark'] as any) || 'info';
}
export function actionLabel(a?: string) {
  const map: Record<string, string> = { mark: '标记', replace: '替换', delete: '删除' };
  return map[a || 'mark'] || a || '标记';
}
export function scopeLabel(s: string) {
  const map: Record<string, string> = {
    chapter: '章节', comment: '评论', forum: '论坛', blog: '博客', feed: '动态',
    'topic:二次元区': '二次元', 'topic:二次元同人区': '二次元同人',
    'topic:政治文学区': '键政', 'topic:饭圈': '饭圈',
  };
  return map[s] || s;
}
export function contentTypeLabel(t: string) {
  const map: Record<string, string> = { comment: '评论', chapter: '章节', thread: '帖子', post: '回复', blog: '博客' };
  return map[t] || t;
}
export function flagStatusTag(s: string) {
  const map: Record<string, string> = { pending: 'warning', confirmed: 'danger', dismissed: 'success' };
  return (map[s] as any) || 'info';
}
export function flagStatusLabel(s: string) {
  const map: Record<string, string> = { pending: '待审', confirmed: '已确认违规', dismissed: '已放行' };
  return map[s] || s;
}
export function formatTime(t?: string) {
  if (!t) return '—';
  return t.replace('T', ' ').slice(0, 16);
}

// 分类配色：高危类用 danger/warning，运营类用 info
export function categoryTag(c?: string): string {
  const danger = ['政治', '暴恐', '违禁品', '诈骗', '赌博'];
  const warn = ['色情', '暴力'];
  if (danger.includes(c || '')) return 'danger';
  if (warn.includes(c || '')) return 'warning';
  return 'info';
}