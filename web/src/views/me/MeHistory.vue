<template>
  <div class="mh-page">
    <!-- 顶部：本周沉浸时长 + 清空 -->
    <div class="mh-head">
      <div>
        <h3 class="mh-title">我的足迹</h3>
        <p class="mh-sub">
          <template v-if="weekSeconds > 0">
            最近七天你在站内沉浸了 <b>{{ weekText }}</b>，看过 {{ total }} 个内容。
          </template>
          <template v-else>你还没留下足迹——去读一章、看一段，这里就会记下来。</template>
        </p>
      </div>
      <div class="mh-head-actions">
        <el-button size="small" :loading="loading" @click="reload">刷新</el-button>
        <el-button size="small" :disabled="total === 0" @click="clearAll">清空足迹</el-button>
      </div>
    </div>

    <!-- 类型筛选 -->
    <el-radio-group v-model="kind" size="small" class="mh-filter" @change="reload">
      <el-radio-button value="">全部</el-radio-button>
      <el-radio-button v-for="k in kinds" :key="k" :value="k">{{ KIND_LABEL[k] }}</el-radio-button>
    </el-radio-group>

    <div v-loading="loading" class="mh-list">
      <div v-for="it in items" :key="it.id" class="mh-item">
        <router-link :to="it.path || fallbackPath(it)" class="mh-cover-wrap">
          <img v-if="it.cover" :src="it.cover" class="mh-cover" :alt="it.title" loading="lazy" />
          <div v-else class="mh-cover mh-cover-empty">{{ KIND_LABEL[it.kind] }}</div>
        </router-link>

        <div class="mh-body">
          <div class="mh-row1">
            <el-tag size="small" :type="kindTagType(it.kind)">{{ KIND_LABEL[it.kind] }}</el-tag>
            <router-link :to="it.path || fallbackPath(it)" class="mh-name">{{ it.title || '（无标题）' }}</router-link>
          </div>
          <div class="mh-meta">
            <span v-if="it.author_name">{{ it.author_name }}</span>
            <span v-if="it.chapter">读到第 {{ it.chapter }} 章{{ it.chapter_title ? ` · ${it.chapter_title}` : '' }}</span>
            <!-- 只在「真的看了」时显示时长，避免一行行都是 0 秒 -->
            <span v-if="it.seconds >= 10">停留 {{ dur(it.seconds) }}</span>
            <span>打开 {{ it.opens }} 次</span>
            <span>{{ relTime(it.last_at) }}</span>
          </div>
          <!-- 小说给进度条：一眼知道读到哪儿了 -->
          <div v-if="it.kind === 'novel' && it.progress > 0" class="mh-progress">
            <el-progress :percentage="it.progress" :stroke-width="5" :show-text="false" />
            <span class="mh-progress-text">{{ it.progress }}%</span>
          </div>
        </div>

        <div class="mh-actions">
          <el-button size="small" type="primary" plain @click="continueRead(it)">
            {{ it.kind === 'novel' ? '继续阅读' : '再看看' }}
          </el-button>
          <el-button size="small" text type="danger" @click="removeOne(it)">移除</el-button>
        </div>
      </div>

      <el-empty v-if="!loading && items.length === 0" description="这里还空着，去发现页逛一圈吧">
        <el-button type="primary" @click="$router.push('/discover')">去发现</el-button>
      </el-empty>

      <div v-if="items.length < total" class="mh-more">
        <el-button :loading="loadingMore" @click="loadMore">加载更多</el-button>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted } from 'vue';
import { useRouter } from 'vue-router';
import { ElMessage, ElMessageBox } from 'element-plus';
import { historyApi, HISTORY_KIND_LABEL, type HistoryItem, type TrackKind } from '@/api/social/history';

const router = useRouter();

const KIND_LABEL = HISTORY_KIND_LABEL;
const kinds: TrackKind[] = ['novel', 'blog', 'thread', 'feed'];

const items = ref<HistoryItem[]>([]);
const total = ref(0);
const weekSeconds = ref(0);
const kind = ref<TrackKind | ''>('');
const page = ref(1);
const pageSize = 20;
const loading = ref(false);
const loadingMore = ref(false);

const weekText = computed(() => dur(weekSeconds.value));

/** dur 把秒数说成人话：<1 分钟按秒，<1 小时按分钟，否则按小时+分钟。 */
function dur(sec: number): string {
  const s = Math.max(0, Math.round(Number(sec) || 0));
  if (s < 60) return `${s} 秒`;
  const m = Math.floor(s / 60);
  if (m < 60) return `${m} 分钟`;
  const h = Math.floor(m / 60);
  const rest = m % 60;
  return rest ? `${h} 小时 ${rest} 分钟` : `${h} 小时`;
}

function relTime(iso: string): string {
  if (!iso) return '';
  const t = new Date(iso).getTime();
  if (!t) return '';
  const diff = Date.now() - t;
  const min = Math.floor(diff / 60000);
  if (min < 1) return '刚刚';
  if (min < 60) return `${min} 分钟前`;
  const h = Math.floor(min / 60);
  if (h < 24) return `${h} 小时前`;
  const d = Math.floor(h / 24);
  if (d < 30) return `${d} 天前`;
  const dt = new Date(iso);
  return `${dt.getFullYear()}-${String(dt.getMonth() + 1).padStart(2, '0')}-${String(dt.getDate()).padStart(2, '0')}`;
}

function kindTagType(k: TrackKind): 'primary' | 'success' | 'warning' | 'info' {
  if (k === 'novel') return 'primary';
  if (k === 'blog') return 'success';
  if (k === 'thread') return 'warning';
  return 'info';
}

// 服务端已算好 path；这里只兜底老数据（没有 path 时按 id 拼）
function fallbackPath(it: HistoryItem): string {
  switch (it.kind) {
    case 'novel':
      return `/novel/${it.target_id}`;
    case 'blog':
      return `/author/${it.author_id}/blogs/${it.target_id}`;
    case 'thread':
      return `/thread/${it.target_id}`;
    default:
      return `/micro/${it.target_id}`;
  }
}

async function fetchPage(p: number) {
  const r = await historyApi.list({ kind: kind.value || undefined, page: p, page_size: pageSize });
  const d = r.data?.data;
  return { rows: d?.items || [], total: d?.total || 0, week: d?.week_seconds || 0 };
}

async function reload() {
  loading.value = true;
  page.value = 1;
  try {
    const { rows, total: t, week } = await fetchPage(1);
    items.value = rows;
    total.value = t;
    weekSeconds.value = week;
  } catch {
    ElMessage.error('足迹加载失败');
  } finally {
    loading.value = false;
  }
}

async function loadMore() {
  loadingMore.value = true;
  try {
    const next = page.value + 1;
    const { rows, total: t } = await fetchPage(next);
    items.value = [...items.value, ...rows];
    total.value = t;
    page.value = next;
  } catch {
    ElMessage.error('加载失败');
  } finally {
    loadingMore.value = false;
  }
}

/** 继续阅读：小说跳到上次读到的那一章，其它类型直接回详情页。 */
function continueRead(it: HistoryItem) {
  const p = it.path || fallbackPath(it);
  router.push(p);
}

async function removeOne(it: HistoryItem) {
  try {
    await historyApi.remove(it.id);
    items.value = items.value.filter((x) => x.id !== it.id);
    total.value = Math.max(0, total.value - 1);
    ElMessage.success('已从足迹中移除');
  } catch {
    ElMessage.error('移除失败');
  }
}

async function clearAll() {
  try {
    await ElMessageBox.confirm(
      kind.value ? `确定清空「${KIND_LABEL[kind.value]}」的足迹？此操作不可恢复。` : '确定清空全部足迹？此操作不可恢复。',
      '清空足迹',
      { type: 'warning', confirmButtonText: '清空', cancelButtonText: '再想想' },
    );
  } catch {
    return;
  }
  try {
    await historyApi.clear(kind.value || undefined);
    items.value = [];
    total.value = 0;
    weekSeconds.value = 0;
    ElMessage.success('足迹已清空');
  } catch {
    ElMessage.error('清空失败');
  }
}

onMounted(reload);
</script>

<style scoped>
.mh-page { display: flex; flex-direction: column; gap: 14px; }
.mh-head { display: flex; align-items: flex-start; justify-content: space-between; gap: 12px; flex-wrap: wrap; }
.mh-title { margin: 0 0 4px; font-size: 16px; font-weight: 700; color: var(--text-color); }
.mh-sub { margin: 0; font-size: 13px; line-height: 1.6; color: var(--text-light); }
.mh-head-actions { display: flex; gap: 8px; }
.mh-filter { flex-wrap: wrap; }

.mh-list { display: flex; flex-direction: column; gap: 10px; min-height: 120px; }
.mh-item {
  display: flex;
  gap: 14px;
  padding: 12px;
  border: 1px solid var(--border-color);
  border-radius: var(--radius-md, 12px);
  background: var(--bg-card);
  transition: box-shadow 0.18s, transform 0.18s;
}
.mh-item:hover { box-shadow: var(--shadow-md, none); transform: translateY(-1px); }
.mh-cover-wrap { flex-shrink: 0; }
.mh-cover {
  width: 76px;
  height: 100px;
  object-fit: cover;
  border-radius: var(--radius-sm, 8px);
  background: var(--bg-soft);
}
.mh-cover-empty {
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 12px;
  color: var(--text-muted);
}
.mh-body { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 6px; }
.mh-row1 { display: flex; align-items: center; gap: 8px; min-width: 0; }
.mh-name {
  font-size: 14px;
  font-weight: 600;
  color: var(--text-color);
  text-decoration: none;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.mh-name:hover { color: var(--primary-color); }
.mh-meta {
  display: flex;
  gap: 12px;
  flex-wrap: wrap;
  font-size: 12px;
  color: var(--text-muted);
}
.mh-progress { display: flex; align-items: center; gap: 8px; max-width: 320px; }
.mh-progress :deep(.el-progress) { flex: 1; }
.mh-progress-text { font-size: 12px; color: var(--text-light); }
.mh-actions { display: flex; flex-direction: column; gap: 6px; justify-content: center; flex-shrink: 0; }
.mh-more { text-align: center; padding: 8px 0; }

@media (max-width: 767px) {
  .mh-item { flex-wrap: wrap; }
  .mh-cover { width: 60px; height: 80px; }
  .mh-actions { flex-direction: row; width: 100%; justify-content: flex-end; }
}
</style>
