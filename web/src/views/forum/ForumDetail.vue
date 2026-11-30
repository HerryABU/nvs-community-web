<template>
  <div class="page-container" v-loading="loading">
    <template v-if="forum">
      <div class="forum-header">
        <h1>{{ forum.name }}</h1>
        <p class="forum-desc">{{ forum.description }}</p>
        <div class="forum-actions">
          <el-button v-if="isModerator" size="small" @click="openMuteManage">禁言管理</el-button>
          <el-button type="primary" @click="openComposer" v-if="authStore.isLoggedIn && !locked">
            发新帖
          </el-button>
          <router-link v-else-if="!authStore.loading && !locked" to="/login" class="login-link">登录后即可发帖</router-link>
        </div>
      </div>

      <!-- 禁言管理弹窗（创建者/管理员） -->
      <el-dialog v-model="showMuteManage" title="🚫 禁言管理" width="560px">
        <el-empty v-if="!muteLoading && mutes.length === 0" description="暂无禁言记录" />
        <div v-else v-loading="muteLoading" class="mute-list">
          <div v-for="m in mutes" :key="m.id" class="mute-item">
            <div class="mute-main">
              <span class="mute-user">{{ m.username || ('用户#' + m.user_id) }}</span>
              <el-tag v-if="m.admin_ban" type="danger" size="small">管理员封禁</el-tag>
              <el-tag v-else type="warning" size="small">创建者禁言</el-tag>
              <span class="mute-reason">{{ m.reason || '未填原因' }}</span>
            </div>
            <div class="mute-meta">
              <span v-if="m.muted_until">{{ m.banned_by }} · 至 {{ formatMuteTime(m.muted_until) }}</span>
              <span v-else>{{ m.banned_by }} · 永久</span>
            </div>
            <el-button
              size="small"
              type="danger"
              plain
              :disabled="m.admin_ban && !isAdmin"
              :title="m.admin_ban && !isAdmin ? '管理员封禁的禁言仅管理员可解除' : ''"
              @click="unmuteUser(m)"
            >
              解禁
            </el-button>
          </div>
        </div>
      </el-dialog>

      <!-- 隔离墙门禁（敏感分区：多步确认弹窗，含输入确认语） -->
      <div v-if="locked && lockType === 'sensitive'" class="password-gate">
        <el-result
          icon="warning"
          title="该分区受隔离墙保护"
          :sub-title="`「${lockZone || '敏感分区'}」需完成进入确认后方可查看内容`"
        >
          <template #extra>
            <el-button type="primary" @click="zoneGuardVisible = true">开始进入确认</el-button>
          </template>
        </el-result>
      </div>

      <!-- 密码门禁（非公开房间号 / 进入密码）：输入在弹窗中 -->
      <div v-else-if="locked" class="password-gate">
        <el-result icon="lock" :title="needRoom ? '该论坛不可见' : '该论坛需要密码'" :sub-title="needRoom ? '请输入房间号（有密码的论坛还需密码）以进入' : '请输入进入密码以查看帖子'">
          <template #extra>
            <el-button type="primary" @click="passwordDialogVisible = true">输入房间号 / 密码</el-button>
          </template>
        </el-result>
      </div>

      <!-- 密码/房间号输入弹窗 -->
      <el-dialog v-model="passwordDialogVisible" :title="needRoom ? '输入房间号进入' : '输入密码进入'" width="420px">
        <el-form label-position="top">
          <el-form-item v-if="needRoom" label="房间号">
            <el-input v-model="roomInput" placeholder="创建者分享给你的房间号" @keyup.enter="submitPassword" />
          </el-form-item>
          <el-form-item :label="forum?.has_password ? '进入密码' : '密码（无密码可留空）'">
            <el-input
              v-model="passwordInput"
              :type="forum?.has_password ? 'password' : 'text'"
              :placeholder="forum?.has_password ? '请输入进入密码' : '该论坛无密码，可留空'"
              show-password
              @keyup.enter="submitPassword"
            />
          </el-form-item>
        </el-form>
        <template #footer>
          <el-button @click="passwordDialogVisible = false">取消</el-button>
          <el-button type="primary" :loading="verifying" @click="submitPassword">进入</el-button>
        </template>
      </el-dialog>

      <!-- 隔离墙多步确认弹窗（含输入确认语） -->
      <SensitiveZoneGuard
        :visible="zoneGuardVisible"
        :zone-name="lockZone || '敏感分区'"
        :is-cross-domain="false"
        @confirm="onZoneGuardConfirm"
        @cancel="zoneGuardVisible = false"
      />


      <!-- 子论坛 -->
      <div v-if="subForums && subForums.length > 0" class="sub-forums">
        <h3 class="section-title">子话题</h3>
        <div class="sub-forum-grid">
          <div
            v-for="sf in subForums"
            :key="sf.id"
            class="sub-forum-card"
            @click="$router.push(`/forum/${sf.id}`)"
          >
            <h4>{{ sf.name }}</h4>
            <p v-if="sf.description">{{ sf.description }}</p>
            <span class="sub-forum-meta">{{ sf.thread_count || 0 }} 帖子</span>
          </div>
        </div>
      </div>

      <!-- 帖子列表 -->
      <div class="thread-list">
        <div v-for="t in threads" :key="t._federated ? 'fed-' + t.id : 'local-' + t.id" class="thread-item" @click="openThread(t)">
          <div class="thread-main">
            <h3><span v-if="t._federated" class="th-fed-badge">🌐 {{ t._site }}</span>{{ t.title }}</h3>
            <div class="thread-meta">
              <span>{{ t.user?.username || '匿名' }}</span>
              <span>{{ formatTime(t.created_at) }}</span>
              <span>{{ t.view_count }} 浏览</span>
              <span>{{ t.post_count }} 回复</span>
            </div>
          </div>
        </div>
        <el-empty v-if="threads.length === 0" description="还没有帖子，来发第一帖" />
      </div>

      <!-- 发帖区：贴吧式底部编辑器。
           不再用弹窗——写帖时还能看到上面的楼层，标题和正文也能一次看全。 -->
      <div v-if="showNewThread" id="thread-composer" class="tb-composer">
        <div class="tb-composer-head">
          <span class="tb-composer-title">发表新帖</span>
          <span class="tb-composer-tip">在「{{ forum.name }}」发帖，请遵守版规</span>
          <el-button text size="small" class="tb-collapse" @click="showNewThread = false">收起</el-button>
        </div>
        <el-input
          v-model="newTitle"
          class="tb-title-input"
          size="large"
          maxlength="100"
          show-word-limit
          placeholder="标题：一句话说清你想聊什么"
        />
        <el-input
          v-model="newContent"
          class="tb-content-input"
          type="textarea"
          :rows="7"
          resize="vertical"
          maxlength="10000"
          show-word-limit
          placeholder="正文…支持 Markdown：**粗体** *斜体* `代码`"
          @keydown.ctrl.enter.prevent="submitThread"
          @keydown.meta.enter.prevent="submitThread"
        />
        <div class="tb-composer-foot">
          <span class="tb-hint">Ctrl + Enter 快速发布</span>
          <div class="tb-actions">
            <el-button @click="showNewThread = false">取消</el-button>
            <el-button
              type="primary"
              :loading="posting"
              :disabled="!newTitle.trim() || !newContent.trim()"
              @click="submitThread"
            >
              发布
            </el-button>
          </div>
        </div>
      </div>
    </template>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted, nextTick } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { novelApi, forumApi } from '@/api/novel';
import { useAuthStore } from '@/stores/auth';
import { ElMessage, ElMessageBox } from 'element-plus';
import { markZoneConfirmed } from '@/utils/sensitiveZone';
import api from '@/api';
import { loadFederated as loadFedItems, mergeFederated, fedHref } from '@/utils/federation';
import SensitiveZoneGuard from '@/components/common/SensitiveZoneGuard.vue';

const route = useRoute();
const router = useRouter();
const authStore = useAuthStore();

// 论坛管理者：管理员 或 论坛创建者
const isAdmin = computed(() => authStore.isAdminElevated);
const isModerator = computed(() => {
  const f = forum.value;
  if (!f) return false;
  if (isAdmin.value) return true;
  return f.type === 'custom' && f.creator_id && f.creator_id === authStore.user?.id;
});

// ====== 禁言管理 ======
const showMuteManage = ref(false);
const mutes = ref<any[]>([]);
const muteLoading = ref(false);

async function openMuteManage() {
  showMuteManage.value = true;
  muteLoading.value = true;
  mutes.value = [];
  try {
    const res = await forumApi.listMutes(Number(route.params.id));
    if (res.data.code === 0) mutes.value = res.data.data || [];
  } catch { ElMessage.error('加载禁言列表失败'); }
  finally { muteLoading.value = false; }
}

function formatMuteTime(iso: string) {
  if (!iso) return '';
  const d = new Date(iso);
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
}

async function unmuteUser(m: any) {
  try {
    await ElMessageBox.confirm(`确定解除「${m.username || ('用户#' + m.user_id)}」的禁言？`, '解除禁言', { type: 'warning' });
    await forumApi.unmuteUser(Number(route.params.id), m.user_id);
    ElMessage.success('已解除禁言');
    openMuteManage();
  } catch (e: any) {
    if (e !== 'cancel') ElMessage.error(e?.response?.data?.message || '解禁失败');
  }
}
const loading = ref(false);
const forum = ref<any>(null);
const threads = ref<any[]>([]);
function openThread(t: any) {
  if (t._federated) { window.open(t.source_url, '_blank', 'noopener'); return; }
  router.push(`/thread/${t.id}`);
}
const subForums = ref<any[]>([]);
const showNewThread = ref(false);
const newTitle = ref('');
const newContent = ref('');
const posting = ref(false);

// 门禁（隔离墙 / 密码分开）
const locked = ref(false);
const lockType = ref(''); // sensitive=隔离墙；password=房间号/密码
const lockZone = ref(''); // 隔离墙分区名（响应顶层 zone）
const passwordInput = ref('');
const roomInput = ref('');
const verifying = ref(false);
const zoneGuardVisible = ref(false); // 隔离墙多步确认弹窗
const passwordDialogVisible = ref(false); // 密码/房间号输入弹窗
// 不可见（非公开）论坛需凭房间号进入；管理员/创建者豁免
const needRoom = computed(() => {
  const f = forum.value;
  if (isModerator.value) return false;
  return !!f && !f.is_public && f.type === 'custom';
});

function formatTime(s: string) {
  return new Date(s).toLocaleDateString('zh-CN');
}

// 🔒 安全审计：论坛密码/房间号不再进 URL——进入成功后存 sessionStorage，请求走自定义头
function getForumAccess(id: number | string) {
  let password = '';
  let room = '';
  try {
    const saved = sessionStorage.getItem(`nvs_forum_${id}`);
    if (saved) {
      const s = JSON.parse(saved);
      password = s.password || '';
      room = s.room || '';
    }
  } catch { /* ignore */ }
  return { password, room };
}
function saveForumAccess(id: number | string, access: { password?: string; room?: string }) {
  sessionStorage.setItem(`nvs_forum_${id}`, JSON.stringify({ password: access.password || '', room: access.room || '' }));
}

async function load() {
  loading.value = true;
  try {
    const { password, room } = getForumAccess(route.params.id);
    const res = await forumApi.getForum(Number(route.params.id), undefined, password, room);
    const d = res.data.data;
    forum.value = d.forum;
    locked.value = !!d.locked;
    lockType.value = d.lock_type || '';
    lockZone.value = d.zone || '';
    const local = d.threads || [];
    const fed = await loadFedItems('forum', 6);
    threads.value = mergeFederated(local, fed, (f: any) => ({
      id: f.id, title: f.title, user: { username: f.author || '友站作者' },
      created_at: '', view_count: 0, post_count: 0,
      _federated: true, _site: f.site_name, source_url: fedHref(f),
    }));
    subForums.value = d.sub_forums || [];
  } catch (e) {
    console.error(e);
  } finally {
    loading.value = false;
  }
}

async function submitPassword() {
  const f = forum.value;
  if (f?.has_password && !passwordInput.value.trim()) { ElMessage.warning('请输入密码'); return; }
  if (needRoom.value && !roomInput.value.trim()) { ElMessage.warning('请输入房间号'); return; }
  verifying.value = true;
  try {
    // 不可见论坛：先校验房间号（enter-by-code），有密码则顺带校验
    if (needRoom.value) {
      const code = roomInput.value.trim().toUpperCase();
      const r = await forumApi.enterByRoomCode(code, passwordInput.value);
      if (r.data.code === 0) {
        locked.value = false;
        passwordDialogVisible.value = false;
        saveForumAccess(route.params.id, { room: code, password: passwordInput.value });
        await load();
        return;
      }
    }
    const res = await forumApi.verifyPassword(Number(route.params.id), passwordInput.value);
    if (res.data.code === 0) {
      locked.value = false;
      passwordDialogVisible.value = false;
      saveForumAccess(route.params.id, { password: passwordInput.value });
      await load();
    }
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '密码错误');
  } finally {
    verifying.value = false;
  }
}

// 隔离墙门禁：完成多步确认（含输入确认语）后进入敏感分区
// （服务端落库 + 本地记录，之后放行 24h）
async function onZoneGuardConfirm() {
  const zone = lockZone.value;
  if (!zone) {
    ElMessage.error('缺少分区信息，请刷新重试');
    return;
  }
  verifying.value = true;
  try {
    await api.post('/zone/enter', { zone });
    markZoneConfirmed(zone);
    zoneGuardVisible.value = false;
    locked.value = false;
    await load();
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '确认失败，请重试');
  } finally {
    verifying.value = false;
  }
}

async function submitThread() {
  if (!newTitle.value.trim() || !newContent.value.trim()) {
    ElMessage.warning('请填写标题和内容');
    return;
  }
  posting.value = true;
  try {
    await forumApi.createThread(Number(route.params.id), { title: newTitle.value, content: newContent.value });
    ElMessage.success('发布成功');
    showNewThread.value = false;
    newTitle.value = '';
    newContent.value = '';
    load();
  } catch (e: any) {
    ElMessage.error(e.response?.data?.message || '发布失败');
  } finally {
    posting.value = false;
  }
}

// 发帖区在列表底部：点顶部按钮时展开并滚过去，避免用户以为「没反应」
function openComposer() {
  showNewThread.value = true;
  nextTick(() => {
    document.getElementById('thread-composer')?.scrollIntoView({ behavior: 'smooth', block: 'center' });
  });
}

onMounted(load);
</script>

<style scoped>
.sub-forums {
  margin-bottom: 24px;
}

.section-title {
  font-size: 1.1rem;
  color: var(--text-color, #333);
  margin-bottom: 12px;
  padding-bottom: 6px;
  border-bottom: 1px solid var(--border-color);
}

.sub-forum-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(240px, 1fr));
  gap: 12px;
}

.sub-forum-card {
  background: var(--bg-soft);
  border: 1px solid var(--border-color);
  border-radius: 8px;
  padding: 14px;
  cursor: pointer;
  transition: box-shadow 0.2s, transform 0.2s;
}

.sub-forum-card:hover {
  box-shadow: 0 2px 8px rgba(0,0,0,0.08);
  transform: translateY(-1px);
}

.sub-forum-card h4 {
  font-size: 1rem;
  color: var(--primary-color);
  margin: 0 0 6px 0;
}

.sub-forum-card p {
  font-size: 0.85rem;
  color: var(--text-light);
  margin: 0 0 8px 0;
  line-height: 1.4;
}

.sub-forum-meta {
  font-size: 0.75rem;
  color: var(--text-muted);
}

.forum-header {
  margin-bottom: 24px;
}

.forum-header h1 {
  font-size: 1.5rem;
  color: var(--primary-color);
  margin-bottom: 8px;
}

.forum-desc {
  color: var(--text-light);
  margin-bottom: 16px;
}

.forum-actions { display: flex; align-items: center; gap: 8px; }
.mute-list { display: flex; flex-direction: column; gap: 8px; }
.mute-item {
  display: flex; align-items: center; gap: 10px; padding: 10px 12px;
  border-radius: 8px; background: var(--bg-card, #f7f7f7);
  border: 1px solid var(--glass-border, #e5e7eb);
}
.mute-main { flex: 1; min-width: 0; display: flex; align-items: center; gap: 8px; }
.mute-user { font-weight: 600; color: var(--text-color, #333); }
.mute-reason { font-size: 0.82rem; color: var(--text-light, #666); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.mute-meta { font-size: 0.75rem; color: var(--text-muted); flex-shrink: 0; }

.thread-item {
  padding: 16px;
  border-bottom: 1px solid var(--border-color);
  cursor: pointer;
  transition: background 0.2s;
}

.thread-item:hover {
  background: var(--bg-soft);
}

.thread-main h3 {
  font-size: 1rem;
  color: var(--primary-color);
  margin-bottom: 6px;
}

.thread-meta {
  display: flex;
  gap: 16px;
  font-size: 0.8rem;
  color: var(--text-light);
}

.login-link {
  color: var(--primary-color);
  font-size: 0.9rem;
}

.password-gate {
  padding: 40px 0;
  text-align: center;
}

/* ====== 移动端论坛详情适配 ====== */
@media (max-width: 640px) {
  .sub-forum-grid {
    grid-template-columns: 1fr 1fr;
    gap: 10px;
  }
  .thread-meta {
    flex-wrap: wrap;
    gap: 6px 12px;
  }
  .forum-actions {
    flex-wrap: wrap;
  }
  .mute-main {
    flex-wrap: wrap;
  }
}

.fed-badge, .bl-fed-badge, .th-fed-badge { display:inline-block; margin:0 6px 4px 0; padding:1px 8px; border-radius:999px; background:rgba(99,102,241,.12); color:var(--primary-color,#6366f1); font-size:.72rem; }

/* ===== 贴吧式发帖区 ===== */
.tb-composer {
  margin-top: 16px;
  padding: 16px;
  background: var(--bg-card);
  border: 1px solid var(--border-color);
  border-radius: var(--radius-md, 12px);
  box-shadow: var(--shadow-sm, none);
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.tb-composer-head {
  display: flex;
  align-items: baseline;
  gap: 10px;
  flex-wrap: wrap;
}
.tb-composer-title {
  font-size: 15px;
  font-weight: 700;
  color: var(--text-color);
}
.tb-composer-tip {
  font-size: 12px;
  color: var(--text-muted);
}
.tb-collapse { margin-left: auto; }
.tb-title-input :deep(.el-input__inner) {
  font-size: 16px;
  font-weight: 600;
}
.tb-content-input :deep(.el-textarea__inner) {
  font-size: 14px;
  line-height: 1.8;
  padding: 12px;
}
.tb-composer-foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}
.tb-hint {
  font-size: 12px;
  color: var(--text-muted);
}
.tb-actions {
  display: flex;
  gap: 8px;
}
@media (max-width: 767px) {
  .tb-composer { padding: 12px; }
  .tb-composer-foot { flex-direction: column; align-items: stretch; }
  .tb-actions { justify-content: flex-end; }
}
</style>

<style>
[data-theme="dark"] .forum-header h1 {
  color: #e2e8f0;
}
[data-theme="dark"] .forum-desc {
  color: #94a3b8;
}
[data-theme="dark"] .thread-item {
  border-bottom-color: rgba(255,255,255,.06);
}
[data-theme="dark"] .thread-item:hover {
  background: #1e293b;
}
[data-theme="dark"] .thread-main h3 {
  color: #e2e8f0;
}
[data-theme="dark"] .thread-meta {
  color: #94a3b8;
}
[data-theme="dark"] .section-title {
  color: #e2e8f0;
  border-bottom-color: rgba(255,255,255,.06);
}
[data-theme="dark"] .sub-forum-card {
  background: #1e293b;
  border-color: rgba(255,255,255,.08);
}
[data-theme="dark"] .sub-forum-card:hover {
  box-shadow: 0 2px 8px rgba(0,0,0,0.4);
}
[data-theme="dark"] .sub-forum-card h4 {
  color: #e2e8f0;
}
[data-theme="dark"] .sub-forum-card p {
  color: #94a3b8;
}
[data-theme="dark"] .sub-forum-meta {
  color: #64748b;
}

.fed-badge, .bl-fed-badge, .th-fed-badge { display:inline-block; margin:0 6px 4px 0; padding:1px 8px; border-radius:999px; background:rgba(99,102,241,.12); color:var(--primary-color,#6366f1); font-size:.72rem; }
</style>
