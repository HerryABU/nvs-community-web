import { onMounted, onBeforeUnmount } from 'vue';
import { historyApi, type TrackKind } from '@/api/social/history';
import { useAuthStore } from '@/stores/auth';

/**
 * useViewTracker —— 详情页「看了什么 / 看了多久」埋点。
 *
 * 用法：
 *   useViewTracker(() => ({ kind: 'novel', targetId: id.value, chapter: num.value, progress: pct.value }))
 *
 * 行为：
 *   - 进入页面记一次浏览（服务端按 30 分钟去重，翻章/刷新不会刷爆计数）
 *   - 切后台、离开页面、组件卸载时上报本次停留秒数
 *   - 未登录直接不请求：服务端虽然会静默放行，但没必要每次都打一趟
 */
export interface ViewTarget {
  kind: TrackKind;
  targetId: number;
  chapter?: number;
  progress?: number;
}

export function useViewTracker(getTarget: () => ViewTarget | null) {
  const auth = useAuthStore();
  let since = 0;

  function target(): ViewTarget | null {
    const t = getTarget();
    if (!t || !t.targetId) return null;
    return t;
  }

  function begin() {
    if (!auth.isLoggedIn) return;
    const t = target();
    if (!t) return;
    since = Date.now();
    // 失败忽略：埋点绝不能影响阅读
    historyApi
      .trackView({ kind: t.kind, target_id: t.targetId, chapter: t.chapter, progress: t.progress })
      .catch(() => {});
  }

  function flush() {
    if (!since) return;
    const t = target();
    const seconds = Math.round((Date.now() - since) / 1000);
    since = 0;
    // 3 秒以内视为误触，不上报（与服务端阈值一致）
    if (!t || seconds < 3) return;
    historyApi
      .trackDwell({
        kind: t.kind,
        target_id: t.targetId,
        seconds,
        progress: t.progress,
        chapter: t.chapter,
      })
      .catch(() => {});
  }

  function onVisibility() {
    if (document.visibilityState === 'hidden') {
      flush();
    } else if (!since) {
      // 从后台回来：重新开始计时，但不重复记「打开」
      const t = target();
      if (t && auth.isLoggedIn) since = Date.now();
    }
  }

  onMounted(() => {
    begin();
    document.addEventListener('visibilitychange', onVisibility);
    window.addEventListener('pagehide', flush);
  });

  onBeforeUnmount(() => {
    document.removeEventListener('visibilitychange', onVisibility);
    window.removeEventListener('pagehide', flush);
    flush();
  });

  return { begin, flush };
}
