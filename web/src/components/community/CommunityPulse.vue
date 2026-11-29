<script setup lang="ts">
/**
 * CommunityPulse —— 首页顶部那一条「此刻的社区」。
 *
 * 只做两件事：把在线人数/今日新增摆出来（让人感觉有人在），
 * 以及给一个跨类型热榜（把小说、博客、帖子、动态串到同一个入口，
 * 而不是让用户自己一个个频道去找）。
 */
import { ref, computed, onMounted, onBeforeUnmount } from 'vue';
import { communityApi, type CommunityPulse, type HotItem, type HotPeriod } from '@/api/community';

const pulse = ref<CommunityPulse | null>(null);
const hotItems = ref<HotItem[]>([]);
const period = ref<HotPeriod>('week');
const open = ref(false);
const loadingHot = ref(false);
let timer: ReturnType<typeof setInterval> | null = null;

const onlineText = computed(() => {
  const p = pulse.value;
  if (!p) return '';
  if (p.online_total <= 0) return '刚刚还没有人经过';
  return `${p.online_total} 人在线`;
});

const todayText = computed(() => {
  const p = pulse.value;
  if (!p) return '';
  const bits: string[] = [];
  if (p.new_contents > 0) bits.push(`今天新增 ${p.new_contents} 篇`);
  if (p.new_users > 0) bits.push(`${p.new_users} 位新朋友`);
  if (p.checkins > 0) bits.push(`${p.checkins} 人打卡`);
  return bits.join(' · ');
});

const periods: Array<{ key: HotPeriod; label: string }> = [
  { key: 'day', label: '今日' },
  { key: 'week', label: '本周' },
  { key: 'month', label: '本月' },
];

async function loadPulse() {
  try {
    const r = await communityApi.pulse();
    if (r.data?.code === 0) pulse.value = r.data.data;
  } catch {
    /* 静默：氛围条加载失败不该影响首页 */
  }
}

async function loadHot() {
  loadingHot.value = true;
  try {
    const r = await communityApi.hot(period.value, 10);
    if (r.data?.code === 0) hotItems.value = r.data.data.items || [];
  } catch {
    hotItems.value = [];
  } finally {
    loadingHot.value = false;
  }
}

function toggle() {
  open.value = !open.value;
  if (open.value && hotItems.value.length === 0) loadHot();
}

function switchPeriod(p: HotPeriod) {
  if (period.value === p) return;
  period.value = p;
  loadHot();
}

onMounted(() => {
  loadPulse();
  // 在线人数是瞬时指标：一分钟刷一次足够，别让它变成打点工具
  timer = setInterval(loadPulse, 60000);
});

onBeforeUnmount(() => {
  if (timer) clearInterval(timer);
});
</script>

<template>
  <section class="cp-bar">
    <div class="cp-line">
      <span class="cp-dot" aria-hidden="true" />
      <span class="cp-online">{{ onlineText }}</span>
      <span v-if="todayText" class="cp-today">{{ todayText }}</span>
      <button type="button" class="cp-hot-toggle" @click="toggle">
        {{ open ? '收起热榜' : '🔥 看看大家在追什么' }}
      </button>
    </div>

    <div v-if="open" class="cp-hot" v-loading="loadingHot">
      <div class="cp-hot-head">
        <div class="cp-periods">
          <button
            v-for="p in periods"
            :key="p.key"
            type="button"
            class="cp-period"
            :class="{ 'is-active': period === p.key }"
            @click="switchPeriod(p.key)"
          >
            {{ p.label }}
          </button>
        </div>
        <span class="cp-hot-tip">按浏览、点赞、回复综合排序，新内容权重更高</span>
      </div>

      <ol v-if="hotItems.length" class="cp-list">
        <li v-for="(it, i) in hotItems" :key="`${it.kind}-${it.id}`" class="cp-item">
          <span class="cp-rank" :class="{ 'is-top': i < 3 }">{{ i + 1 }}</span>
          <router-link :to="it.path" class="cp-title">{{ it.title || '（无标题）' }}</router-link>
          <span class="cp-kind">{{ it.kind_label }}</span>
          <span v-if="it.author_name" class="cp-author">{{ it.author_name }}</span>
          <span class="cp-stat">{{ it.views }} 浏览</span>
        </li>
      </ol>
      <el-empty v-else :image-size="60" description="还没有足够的热度数据" />
    </div>
  </section>
</template>

<style scoped>
.cp-bar {
  margin: 0 0 16px;
  padding: 10px 14px;
  border: 1px solid var(--border-color);
  border-radius: var(--radius-md, 12px);
  background: var(--bg-card);
}
.cp-line {
  display: flex;
  align-items: center;
  gap: 12px;
  flex-wrap: wrap;
  font-size: 13px;
  color: var(--text-light);
}
.cp-dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: var(--success-color, #10b981);
  box-shadow: 0 0 0 3px color-mix(in srgb, var(--success-color, #10b981) 22%, transparent);
  flex-shrink: 0;
}
.cp-online { font-weight: 600; color: var(--text-color); }
.cp-hot-toggle {
  margin-left: auto;
  border: none;
  background: transparent;
  color: var(--primary-color);
  font-size: 13px;
  cursor: pointer;
  padding: 2px 4px;
}
.cp-hot-toggle:hover { text-decoration: underline; }

.cp-hot { margin-top: 12px; padding-top: 12px; border-top: 1px dashed var(--border-color); }
.cp-hot-head { display: flex; align-items: center; gap: 12px; flex-wrap: wrap; margin-bottom: 8px; }
.cp-periods { display: flex; gap: 6px; }
.cp-period {
  border: 1px solid var(--border-color);
  background: transparent;
  color: var(--text-light);
  font-size: 12px;
  padding: 3px 10px;
  border-radius: var(--radius-full, 999px);
  cursor: pointer;
}
.cp-period.is-active {
  border-color: var(--primary-color);
  color: var(--primary-color);
  background: color-mix(in srgb, var(--primary-color) 10%, transparent);
}
.cp-hot-tip { font-size: 12px; color: var(--text-muted); }

.cp-list { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 2px; }
.cp-item {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 6px 4px;
  border-radius: var(--radius-xs, 6px);
  font-size: 13px;
}
.cp-item:hover { background: var(--bg-hover); }
.cp-rank {
  width: 20px;
  text-align: center;
  font-weight: 700;
  color: var(--text-muted);
  flex-shrink: 0;
}
.cp-rank.is-top { color: var(--danger-color, #ef4444); }
.cp-title {
  flex: 1;
  min-width: 0;
  color: var(--text-color);
  text-decoration: none;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.cp-title:hover { color: var(--primary-color); }
.cp-kind {
  font-size: 11px;
  padding: 1px 6px;
  border-radius: var(--radius-full, 999px);
  background: var(--bg-soft);
  color: var(--text-light);
  flex-shrink: 0;
}
.cp-author { font-size: 12px; color: var(--text-muted); flex-shrink: 0; }
.cp-stat { font-size: 12px; color: var(--text-muted); flex-shrink: 0; }

@media (max-width: 767px) {
  .cp-author, .cp-stat { display: none; }
  .cp-hot-toggle { margin-left: 0; }
}
</style>
