<template>
  <!-- ====== 动态区块（F15）：把图文/短视频/音乐混成一条流，
      让首页除了长篇作品之外也能看到社区里正在发生什么 ====== -->
  <section class="home-block block-feed">
    <header class="bf-header">
      <h2>{{ title || '大家的动态' }}</h2>
      <el-button text type="primary" @click="$router.push('/feed')">
        全部动态 <el-icon><ArrowRight /></el-icon>
      </el-button>
    </header>
    <div v-loading="loading" class="bf-list">
      <template v-if="!loading && items.length">
        <article v-for="p in items" :key="p.id" class="bf-item" @click="$router.push(postPath(p))">
          <el-tag size="small" effect="plain" class="bf-kind">{{ POST_KIND_LABEL[p.kind] || '动态' }}</el-tag>
          <img v-if="cover(p)" :src="cover(p)" class="bf-cover" alt="" loading="lazy" />
          <span class="bf-text">{{ summary(p) }}</span>
          <span class="bf-meta">
            {{ p.author?.nickname || p.author?.username || '匿名' }} ·
            {{ p.like_count || 0 }} 赞 · {{ p.comment_count || 0 }} 评
          </span>
        </article>
      </template>
      <p v-else-if="!loading" class="home-block-empty">还没有动态。随手发一句、一张图都能开个头。</p>
    </div>
  </section>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue';
import { ArrowRight } from '@element-plus/icons-vue';
import api from '@/api/index';
import { postPath, POST_KIND_LABEL } from '@/utils/feedRoute';

const props = defineProps<{
  title?: string;
  /** {limit: 8} */
  config: string;
}>();

const items = ref<any[]>([]);
const loading = ref(true);

const parsed = (() => {
  try {
    return JSON.parse(props.config || '{}');
  } catch {
    return {};
  }
})();
const limit = Math.min(Math.max(Number(parsed.limit) || 8, 1), 20);

function summary(p: any): string {
  const t = String(p.content || '').replace(/\s+/g, ' ').trim();
  return t ? (t.length > 60 ? `${t.slice(0, 60)}…` : t) : '（无正文）';
}
function cover(p: any): string {
  if (p.cover_url) return p.cover_url;
  const imgs = Array.isArray(p.images) ? p.images : [];
  return imgs[0] || '';
}

onMounted(async () => {
  try {
    const res = await api.get('/feed', { params: { page: 1, page_size: limit } });
    items.value = res.data?.data?.list || [];
  } catch (e) {
    console.error('[BlockFeed] load failed', e);
  } finally {
    loading.value = false;
  }
});
</script>

<style scoped>
.home-block {
  background: var(--bg-card);
  border-radius: var(--radius-lg);
  padding: 22px 26px;
  margin-bottom: 26px;
  box-shadow: var(--shadow-card);
}
.bf-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 12px;
}
.bf-header h2 {
  margin: 0;
  font-size: 1.15rem;
  font-weight: 600;
}
.bf-list { display: flex; flex-direction: column; }
.bf-item {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 11px 4px;
  border-bottom: 1px dashed var(--el-border-color-lighter);
  cursor: pointer;
  font-size: 0.92rem;
}
.bf-item:last-child { border-bottom: none; }
.bf-item:hover .bf-text { color: var(--el-color-primary); }
.bf-kind { flex-shrink: 0; }
.bf-cover {
  flex-shrink: 0;
  width: 34px;
  height: 34px;
  object-fit: cover;
  border-radius: var(--radius-sm);
}
.bf-text {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  transition: color 0.2s;
}
.bf-meta {
  flex-shrink: 0;
  font-size: 0.76rem;
  color: var(--text-light);
}
</style>
