<template>
  <div class="me-works">
    <h2 class="section-title">作品列表</h2>

    <el-tabs v-model="activeTab" class="works-tabs" @tab-change="onTabChange">
      <el-tab-pane name="novel">
        <template #label><span class="tab-label">小说 <em>{{ count.novel }}</em></span></template>
      </el-tab-pane>
      <el-tab-pane name="blog">
        <template #label><span class="tab-label">博客 <em>{{ count.blog }}</em></span></template>
      </el-tab-pane>
      <el-tab-pane name="feed">
        <template #label><span class="tab-label">动态 <em>{{ count.feed }}</em></span></template>
      </el-tab-pane>
      <el-tab-pane name="micro">
        <template #label><span class="tab-label">微文 <em>{{ count.micro }}</em></span></template>
      </el-tab-pane>
      <el-tab-pane name="video">
        <template #label><span class="tab-label">短视频 <em>{{ count.video }}</em></span></template>
      </el-tab-pane>
    </el-tabs>

    <div v-loading="loading" class="works-body">
      <!-- ============ 小说 ============ -->
      <div v-if="activeTab === 'novel'" class="novel-list">
        <div v-for="novel in novels" :key="novel.id" class="novel-item" @click="$router.push(`/novel/${novel.id}`)">
          <div class="novel-cover-sm">
            <el-image v-if="novel.cover_url" :src="novel.cover_url" fit="cover" style="width:64px;height:85px;border-radius:4px">
              <template #error><div class="cover-ph">封</div></template>
            </el-image>
            <div v-else class="cover-ph">封</div>
          </div>
          <div class="novel-body">
            <h3>{{ novel.title }}</h3>
            <div class="novel-meta">
              <el-tag v-if="novel.categories && novel.categories.length" v-for="c in novel.categories" :key="c" size="small" style="margin-right:4px">{{ c }}</el-tag>
              <el-tag v-else size="small">{{ novel.category }}</el-tag>
              <span>{{ novel.total_words?.toLocaleString() || 0 }} 字</span>
              <span>{{ novel.total_chapters || 0 }} 章</span>
              <el-tag size="small" :type="novel.status === 'published' ? 'success' : 'info'">{{ novel.status === 'published' ? '已发布' : '草稿' }}</el-tag>
              <el-tag v-if="novel.source_type === 'reprint'" size="small" type="warning">转载</el-tag>
              <el-tag v-else-if="novel.source_type === 'original'" size="small">原创</el-tag>
              <el-tag v-if="novel.creation_method === 'ai'" size="small" type="info">AI创作</el-tag>
              <el-tag v-else-if="novel.creation_method === 'human_ai_assisted'" size="small" type="info">AI辅助</el-tag>
            </div>
            <p class="novel-summary-line">{{ novel.summary?.slice(0, 120) || '暂无简介' }}</p>
          </div>
        </div>
      </div>

      <!-- ============ 博客 ============ -->
      <div v-else-if="activeTab === 'blog'" class="post-list">
        <div v-for="blog in blogs" :key="blog.id" class="post-item" @click="$router.push(`/blog/${blog.id}`)">
          <div v-if="blog.cover_url" class="post-cover"><el-image :src="blog.cover_url" fit="cover" /></div>
          <div v-else class="post-cover post-cover-ph">博</div>
          <div class="post-body">
            <h3>{{ blog.title }}</h3>
            <div class="novel-meta">
              <el-tag v-if="blog.category" size="small">{{ blog.category }}</el-tag>
              <span v-for="t in blog.tags || []" :key="t" class="tag-text">#{{ t }}</span>
              <span>👁 {{ blog.view_count || 0 }}</span>
              <span>♥ {{ blog.like_count || 0 }}</span>
            </div>
            <p class="novel-summary-line">{{ blog.summary || '暂无摘要' }}</p>
            <time class="post-time">{{ fmtTime(blog.created_at) }}</time>
          </div>
        </div>
      </div>

      <!-- ============ 动态 / 微文 / 短视频 ============ -->
      <div v-else class="post-list">
        <div v-for="post in feedPosts" :key="post.id" class="post-item" @click="$router.push(`/feed/${post.id}`)">
          <div v-if="post.kind === 'video' && post.cover_url" class="post-cover">
            <el-image :src="post.cover_url" fit="cover" />
            <span v-if="post.duration" class="duration-badge">{{ fmtDuration(post.duration) }}</span>
          </div>
          <div v-else-if="post.images?.[0]" class="post-cover">
            <el-image :src="post.images[0]" fit="cover" />
          </div>
          <div v-else class="post-cover post-cover-ph">{{ kindIcon(post.kind) }}</div>
          <div class="post-body">
            <h3>{{ post.title || (post.content || '').slice(0, 60) || '无标题' }}</h3>
            <div class="novel-meta">
              <el-tag size="small" :type="kindTagType(post.kind)">{{ kindName(post.kind) }}</el-tag>
              <span>♥ {{ post.like_count || 0 }}</span>
              <span>💬 {{ post.comment_count || 0 }}</span>
              <span>👁 {{ post.view_count || 0 }}</span>
            </div>
            <p class="novel-summary-line">{{ (post.content || '').slice(0, 120) || '暂无内容' }}</p>
            <time class="post-time">{{ fmtTime(post.created_at) }}</time>
          </div>
        </div>
      </div>

      <el-empty v-if="!loading && currentList.length === 0" :description="emptyText" />

      <div v-if="total > pageSize && activeTab !== 'novel'" class="pager">
        <el-pagination
          v-model:current-page="page"
          :page-size="pageSize"
          :total="total"
          layout="prev, pager, next"
          small
          @current-change="loadTab"
        />
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, inject, onMounted, ref, watch, type Ref } from 'vue';
import { blogApi } from '@/api/social';
import { feedApi, type FeedPost } from '@/api/feed';

const profile = inject<Ref<any>>('meProfile');
const authorId = inject<Ref<number>>('meAuthorId');

type Tab = 'novel' | 'blog' | 'feed' | 'micro' | 'video';
const activeTab = ref<Tab>('novel');
const loading = ref(false);
const page = ref(1);
const pageSize = 12;
const total = ref(0);

const novels = computed(() => profile?.value?.novels || []);
const blogs = ref<any[]>([]);
const feedPosts = ref<FeedPost[]>([]);

const count = computed(() => {
  const n = activeTab.value === 'novel' ? novels.value.length : total.value;
  return { novel: novels.value.length, blog: n, feed: n, micro: n, video: n };
});

const currentList = computed(() => {
  if (activeTab.value === 'novel') return novels.value;
  if (activeTab.value === 'blog') return blogs.value;
  return feedPosts.value;
});

const emptyText = computed(() => ({
  novel: '暂无小说',
  blog: '暂无博客',
  feed: '暂无动态',
  micro: '暂无微文',
  video: '暂无短视频',
}[activeTab.value]));

function fmtTime(ts: string) {
  if (!ts) return '';
  return new Date(ts).toLocaleDateString('zh-CN');
}
function fmtDuration(sec: number) {
  if (!sec) return '';
  const m = Math.floor(sec / 60);
  const s = sec % 60;
  return `${m}:${String(s).padStart(2, '0')}`;
}
function kindName(kind: string) {
  return ({ video: '短视频', micro: '微文', note: '笔记', music: '音乐' } as Record<string, string>)[kind] || '动态';
}
function kindIcon(kind: string) {
  return ({ video: '▶', micro: '文', note: '记', music: '♪' } as Record<string, string>)[kind] || '动';
}
function kindTagType(kind: string) {
  return ({ video: 'danger', micro: 'primary', note: 'success', music: 'warning' } as Record<string, string>)[kind] || 'info';
}

async function loadTab() {
  const id = authorId?.value || 0;
  if (!id) return;
  loading.value = true;
  try {
    if (activeTab.value === 'blog') {
      const res: any = await blogApi.listByAuthor(id, page.value);
      const d = res?.data || {};
      blogs.value = d.items || d.list || d.blogs || [];
      total.value = d.total || blogs.value.length;
    } else if (activeTab.value === 'feed' || activeTab.value === 'micro' || activeTab.value === 'video') {
      const params: any = { author_id: id, page: page.value, page_size: pageSize };
      if (activeTab.value === 'micro') params.kind = 'micro';
      if (activeTab.value === 'video') params.kind = 'video';
      const res: any = await feedApi.list(params);
      const d = res?.data || {};
      feedPosts.value = d.list || [];
      total.value = d.total || feedPosts.value.length;
    } else {
      total.value = novels.value.length;
    }
  } finally {
    loading.value = false;
  }
}

function onTabChange() {
  page.value = 1;
  loadTab();
}

// authorId 在 MeLayout 里是异步拿到的，变了要重新拉
watch(() => authorId?.value, (v) => { if (v) loadTab(); });

onMounted(() => { loadTab(); });
</script>

<style scoped>
.section-title { font-size: 1.15rem; margin-bottom: 12px; color: var(--text-color); }
.works-tabs { margin-bottom: 8px; }
.tab-label { font-size: 0.95rem; }
.tab-label em {
  font-style: normal; font-size: 0.75rem; color: var(--text-light);
  background: var(--bg-color, #f1f5f9); border-radius: 10px; padding: 1px 6px; margin-left: 4px;
}
.works-body { min-height: 160px; }
.novel-item, .post-item {
  display: flex; gap: 16px; padding: 16px;
  background: #fff; border-radius: 8px; margin-bottom: 8px;
  cursor: pointer; transition: background 0.2s;
  box-shadow: 0 1px 4px rgba(0, 0, 0, 0.04);
}
[data-theme="dark"] .novel-item, [data-theme="dark"] .post-item {
  background: #1e293b; box-shadow: 0 1px 4px rgba(0, 0, 0, 0.25);
}
.novel-item:hover, .post-item:hover { background: #f5f7fa; }
[data-theme="dark"] .novel-item:hover, [data-theme="dark"] .post-item:hover { background: #334155; }
.novel-body, .post-body { flex: 1; min-width: 0; }
.novel-body h3, .post-body h3 { font-size: 1.05rem; margin-bottom: 6px; color: var(--text-color); }
.novel-meta {
  display: flex; gap: 8px; align-items: center; flex-wrap: wrap;
  font-size: 0.8rem; color: var(--text-light); margin-bottom: 4px;
}
.tag-text { color: #409eff; }
.novel-summary-line {
  font-size: 0.85rem; color: #888;
  overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
}
[data-theme="dark"] .novel-summary-line { color: #64748b; }
.post-time { font-size: 0.75rem; color: #aaa; }
.cover-ph, .post-cover-ph {
  width: 64px; height: 85px; background: #e2e8f0; border-radius: 4px;
  display: flex; align-items: center; justify-content: center;
  color: #94a3b8; font-size: 1.2rem; flex-shrink: 0;
}
[data-theme="dark"] .cover-ph, [data-theme="dark"] .post-cover-ph { background: #334155; color: #64748b; }
.post-cover { width: 96px; height: 64px; border-radius: 4px; overflow: hidden; position: relative; flex-shrink: 0; }
.post-cover .el-image { width: 100%; height: 100%; }
.post-cover-ph { width: 96px; height: 64px; }
.duration-badge {
  position: absolute; right: 4px; bottom: 4px;
  background: rgba(0,0,0,.7); color: #fff; font-size: 0.7rem;
  padding: 1px 4px; border-radius: 3px;
}
.pager { display: flex; justify-content: flex-end; margin-top: 12px; }
</style>
