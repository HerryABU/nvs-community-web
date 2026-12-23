<template>
  <div class="wd page-container">
    <!-- 密码公开的世界：先要访问码 -->
    <el-card v-if="locked" class="wd-lock" shadow="never">
      <template #header><b>「{{ project?.title || '这个世界' }}」需要访问密码</b></template>
      <div class="wd-lock-row">
        <el-input v-model="pwd" type="password" show-password placeholder="访问密码" @keyup.enter="submitPwd" />
        <el-button type="primary" :loading="pwdLoading" @click="submitPwd">进入</el-button>
      </div>
      <el-alert type="info" :closable="false" title="站长或负责人可提供访问密码；密码只用于本世界，7 天内免重复输入。" />
    </el-card>

    <template v-else>
      <!-- 面包屑 -->
      <div class="wd-crumb">
        <router-link to="/subculture">亚文化创作区</router-link>
        <span class="wd-sep">/</span>
        <span class="wd-crumb-cur">{{ project?.title || '世界' }}</span>
      </div>

      <!-- 世界头 -->
      <header v-loading="loading" class="wd-hero">
        <div class="wd-cover">
          <img v-if="project?.cover_url" :src="mediaUrl(project.cover_url)" :alt="project.title" />
          <span v-else class="wd-cover-ph">🗺️</span>
        </div>
        <div class="wd-hero-main">
          <h1 class="wd-title">
            {{ project?.title || '加载中…' }}
            <el-tag v-if="project" size="small" :type="visType">{{ visLabel }}</el-tag>
            <el-tag v-if="project?.category" size="small" type="info">{{ project.category }}</el-tag>
          </h1>
          <p class="wd-summary">{{ project?.summary || '还没有简介，点右侧「编辑世界」写下世界观梗概。' }}</p>
          <div class="wd-stats">
            <span><b>{{ chars.length }}</b> 角色</span>
            <span><b>{{ worlds.length }}</b> 世界书</span>
            <span><b>{{ arts.length }}</b> 形象图</span>
            <span><b>{{ members.length }}</b> 成员</span>
            <span v-if="project?.owner_name" class="wd-owner">负责人 {{ project.owner_name }}</span>
          </div>
        </div>
        <div class="wd-hero-act">
          <el-button v-if="canEdit" size="small" @click="openSetting">编辑世界</el-button>
        </div>
      </header>

      <el-tabs v-model="tab" class="wd-tabs">
        <!-- ============ 角色 ============ -->
        <el-tab-pane label="角色" name="chars">
          <el-alert
            v-if="worlds.length === 0"
            class="wd-hint"
            type="warning"
            :closable="false"
            title="本世界还没有世界书，角色需要先归属一个世界书；正在自动创建…"
          />
          <CharacterManager
            ref="charMgr"
            :group-id="0"
            :can-bind="false"
            :project-id="projectId"
            @changed="reloadChars"
          />
        </el-tab-pane>

        <!-- ============ 形象图库 ============ -->
        <el-tab-pane label="形象图库" name="gallery">
          <div class="wd-gbar">
            <el-select v-model="galFilter" size="small" clearable placeholder="全部角色" style="width: 180px">
              <el-option v-for="c in chars" :key="c.id" :label="c.name" :value="c.id" />
            </el-select>
            <span class="wd-gtip">每张图可标注「这张图强调的外貌特征」，配合角色的样子与性格一起看。</span>
            <el-button size="small" type="primary" plain :disabled="!chars.length" @click="artRef.open(chars[0])">
              ＋ 添加形象图
            </el-button>
          </div>

          <el-empty v-if="!chars.length" description="先在「角色」里创建角色，再回来放立绘" :image-size="70" />

          <section v-for="c in galChars" :key="c.id" class="wd-gsec">
            <div class="wd-ghead">
              <el-avatar :size="40" :src="mediaUrl(c.avatar_url)" :alt="c.name">{{ (c.name || '?')[0] }}</el-avatar>
              <div class="wd-ginfo">
                <div class="wd-gname">
                  {{ c.name }}
                  <el-tag v-if="c.oc_kind === 'furry'" size="small" type="warning">🐾 FURRY</el-tag>
                  <el-tag v-if="c.species" size="small" type="info">{{ c.species }}</el-tag>
                </div>
                <div class="wd-gmeta">
                  <span v-if="c.species_traits">动物特征：{{ c.species_traits }}</span>
                  <span v-else>形象图 {{ artsOf(c.id).length }} 张</span>
                </div>
              </div>
              <el-button size="small" type="primary" plain @click="artRef.open(c)">＋ 添加</el-button>
            </div>

            <div class="wd-traits">
              <div class="wd-trait">
                <span class="wd-trait-k">样子</span>
                <span class="wd-trait-v">{{ c.appearance || '（未填外貌）' }}</span>
              </div>
              <div class="wd-trait">
                <span class="wd-trait-k">性格</span>
                <span class="wd-trait-v">{{ c.persona || '（未填人设）' }}</span>
              </div>
            </div>

            <div v-if="artsOf(c.id).length" class="wd-arts">
              <figure v-for="a in artsOf(c.id)" :key="a.id" class="wd-art">
                <el-image
                  :src="mediaUrl(a.url)"
                  :preview-src-list="artUrlsOf(c.id)"
                  fit="cover"
                  preview-teleported
                  hide-on-click-modal
                  class="wd-art-img"
                />
                <figcaption class="wd-art-cap">
                  <div class="wd-art-line">
                    <span class="wd-art-t">{{ a.title || kindLabel(a.kind) }}</span>
                    <el-tag size="small" effect="plain">{{ kindLabel(a.kind) }}</el-tag>
                  </div>
                  <div v-if="a.traits" class="wd-art-x">{{ a.traits }}</div>
                  <div v-if="a.note" class="wd-art-n">{{ a.note }}</div>
                  <div class="wd-art-act">
                    <el-button size="small" text @click="artRef.open(c, a)">编辑</el-button>
                    <el-popconfirm title="删除这张形象图？" @confirm="artRef.remove(a)">
                      <template #reference><el-button size="small" text type="danger">删除</el-button></template>
                    </el-popconfirm>
                  </div>
                </figcaption>
              </figure>
            </div>
            <div v-else class="wd-art-empty">还没有形象图。点「＋ 添加」放一张立绘，或让 AI 先出一版设定稿。</div>
          </section>
        </el-tab-pane>

        <!-- ============ 世界书 ============ -->
        <el-tab-pane label="世界书" name="books">
          <div class="wd-books">
            <aside class="wd-blist">
              <div class="wd-blist-h">世界书（{{ worlds.length }}）</div>
              <div
                v-for="b in worlds"
                :key="b.id"
                class="wd-bitem"
                :class="{ on: activeBookId === b.id }"
                @click="selectBook(b)"
              >
                <div class="wd-btitle">{{ b.title }}</div>
                <div class="wd-bsub">v{{ b.version }} · {{ b.summary || '无简介' }}</div>
              </div>
              <div class="wd-bnew">
                <el-input v-model="newBookTitle" size="small" placeholder="新世界书名称" @keyup.enter="createBook" />
                <el-button size="small" :loading="bookSaving" @click="createBook">新建</el-button>
              </div>
            </aside>

            <main class="wd-bmain">
              <template v-if="activeBook">
                <div class="wd-bmain-h">
                  <b>{{ activeBook.title }}</b>
                  <span class="wd-bsub">条目 {{ entries.length }} · 分类覆盖 世界/势力/地点/规则/事件</span>
                  <span class="wd-grow" />
                  <el-button size="small" type="primary" @click="entryRef.open()">＋ 新增条目</el-button>
                </div>
                <el-table :data="entries" size="small" empty-text="还没有条目，先加「世界背景」这类常驻设定">
                  <el-table-column label="分类" width="86">
                    <template #default="{ row }"><el-tag size="small" effect="plain">{{ entryKindLabel(row.kind) }}</el-tag></template>
                  </el-table-column>
                  <el-table-column label="触发词" min-width="140">
                    <template #default="{ row }">
                      <span class="wd-key">{{ row.key || '（常驻）' }}</span>
                      <span v-if="row.secondary_keys" class="wd-key2"> / {{ row.secondary_keys }}</span>
                    </template>
                  </el-table-column>
                  <el-table-column prop="content" label="内容" min-width="240" show-overflow-tooltip />
                  <el-table-column label="常驻" width="66" align="center">
                    <template #default="{ row }">{{ row.constant ? '是' : '—' }}</template>
                  </el-table-column>
                  <el-table-column label="操作" width="128" align="right">
                    <template #default="{ row }">
                      <el-button size="small" text @click="entryRef.open(row)">编辑</el-button>
                      <el-popconfirm title="删除该条目？" @confirm="entryRef.remove(row)">
                        <template #reference><el-button size="small" text type="danger">删除</el-button></template>
                      </el-popconfirm>
                    </template>
                  </el-table-column>
                </el-table>
              </template>
              <el-empty v-else description="左侧选一本世界书开始设计条目" :image-size="60" />
            </main>
          </div>
        </el-tab-pane>

        <!-- ============ 成员 / 跨世界 ============ -->
        <el-tab-pane label="成员 / 跨世界" name="community">
          <div class="wd-two">
            <section class="wd-panel">
              <div class="wd-panel-h">成员（{{ members.length }}）</div>
              <div v-for="m in members" :key="m.id" class="wd-mrow">
                <el-avatar :size="28" :src="mediaUrl(m.avatar_url)">{{ (m.nickname || m.username || '?')[0] }}</el-avatar>
                <span class="wd-mname">{{ m.nickname || m.username || ('用户' + m.user_id) }}</span>
                <el-tag size="small" :type="m.role === 'owner' ? 'warning' : 'info'">{{ roleLabel(m.role) }}</el-tag>
                <el-button v-if="isOwner && m.user_id !== myId" size="small" text type="danger" @click="removeMember(m)">
                  移除
                </el-button>
              </div>
              <div v-if="isOwner" class="wd-madd">
                <el-input v-model="memberName" size="small" placeholder="用户名或邮箱" style="width: 170px" />
                <el-select v-model="memberRole" size="small" style="width: 96px">
                  <el-option label="编辑" value="editor" />
                  <el-option label="只读" value="viewer" />
                </el-select>
                <el-button size="small" type="primary" :loading="memberSaving" @click="addMember">添加</el-button>
              </div>
            </section>

            <section class="wd-panel">
              <div class="wd-panel-h">
                跨世界链接
                <el-select v-model="linkBookId" size="small" placeholder="选择世界书" style="width: 160px" @change="loadLinks">
                  <el-option v-for="b in worlds" :key="b.id" :label="b.title" :value="b.id" />
                </el-select>
              </div>
              <template v-if="linkBookId">
                <div v-for="l in links" :key="l.id" class="wd-lrow">
                  <span class="wd-llabel">{{ l.label || '关联' }}</span>
                  <span class="wd-ltext">
                    {{ l.from_book_id === linkBookId ? l.from_title : l.to_title }} ↔
                    {{ l.from_book_id === linkBookId ? l.to_title : l.from_title }}
                  </span>
                  <el-button size="small" text type="danger" @click="removeLink(l)">删除</el-button>
                </div>
                <el-empty v-if="!links.length" description="还没有链接" :image-size="50" />
                <div class="wd-ladd">
                  <el-select v-model="linkTarget" size="small" placeholder="链接到世界" style="flex: 1">
                    <el-option v-for="b in linkCandidates" :key="b.id" :label="b.title" :value="b.id" />
                  </el-select>
                  <el-input v-model="linkLabel" size="small" placeholder="标签" style="width: 110px" />
                  <el-button size="small" type="primary" :disabled="!linkTarget" :loading="linkSaving" @click="addLink">
                    建立
                  </el-button>
                </div>
              </template>
              <div v-else class="wd-mute">先选一本世界书（没有就在「世界书」里新建）</div>
            </section>
          </div>
        </el-tab-pane>

        <!-- ============ 设置 ============ -->
        <el-tab-pane label="设置" name="settings">
          <el-form v-if="canEdit" class="wd-setform" label-width="96px">
            <el-form-item label="世界名称"><el-input v-model="setForm.title" maxlength="60" show-word-limit /></el-form-item>
            <el-form-item label="类别">
              <el-select v-model="setForm.category" allow-create filterable placeholder="选择或输入" style="width: 100%">
                <el-option v-for="c in CATEGORIES" :key="c" :label="c" :value="c" />
              </el-select>
            </el-form-item>
            <el-form-item label="简介">
              <el-input v-model="setForm.summary" type="textarea" :rows="4" maxlength="2000" show-word-limit />
            </el-form-item>
            <el-form-item label="封面 URL"><el-input v-model="setForm.cover_url" placeholder="封面图片链接" /></el-form-item>
            <el-form-item label="可见性">
              <el-radio-group v-model="setForm.visibility">
                <el-radio-button value="private">私有（仅成员）</el-radio-button>
                <el-radio-button value="public">公开</el-radio-button>
                <el-radio-button value="password">密码公开</el-radio-button>
              </el-radio-group>
            </el-form-item>
            <el-form-item v-if="setForm.visibility === 'password'" label="访问密码">
              <el-input v-model="setForm.password" type="password" show-password placeholder="至少 6 位；留空表示不修改" />
            </el-form-item>
            <el-form-item>
              <el-button type="primary" :loading="setSaving" @click="saveSetting">保存设置</el-button>
              <el-popconfirm title="确认删除这个世界？（世界书与角色会解绑保留）" @confirm="removeProject">
                <template #reference><el-button type="danger" plain>删除世界</el-button></template>
              </el-popconfirm>
            </el-form-item>
          </el-form>
          <el-empty v-else description="只有负责人/编辑可以修改世界设置" :image-size="60" />
        </el-tab-pane>
      </el-tabs>
    </template>

    <CharacterArtDialog ref="artRef" :token="projectToken() || ''" @changed="reloadArts" />
    <WorldEntryDialog ref="entryRef" :book-id="activeBookId" @changed="loadEntries" />
  </div>
</template>
<script setup lang="ts">
import { ref, reactive, computed, watch, nextTick, onMounted } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { ElMessage } from 'element-plus';
import CharacterManager from '@/components/oc/CharacterManager.vue';
import api from '@/api/index';
import { mediaUrl } from '@/utils/prefix';
import { useAuthStore } from '@/stores/auth';
import {
  ocApi,
  ocProjectApi,
  type OcProject,
  type OcProjectMember,
  type OcWorldBook,
  type OcWorldEntry,
  type OcWorldLink,
  type OcCharacter,
  type OcCharacterArt,
} from '@/api/oc';

/**
 * 世界详情（亚文化创作区）
 *
 * 设计的出发点：立项（创建世界）之后不该继续待在列表页/抽屉里，
 * 而应该进入一个"世界自己的地方"——在这个路由下写角色、放形象图、设计世界书、
 * 管成员与跨世界链接。所以这里把原先挤在 ProjectManager 抽屉里的东西全部展开成 4 个区块。
 */
import CharacterArtDialog from './parts/CharacterArtDialog.vue';
import WorldEntryDialog from './parts/WorldEntryDialog.vue';
const route = useRoute();
const router = useRouter();

const CATEGORIES = ['原创世界', 'furry 兽人', '现代都市', '奇幻', '科幻', '古风', '武侠', '末日', '校园', '其他'];

const auth = useAuthStore();
const projectId = computed(() => Number(route.params.id) || 0);
const project = ref<OcProject | null>(null);
const worlds = ref<OcWorldBook[]>([]);
const chars = ref<OcCharacter[]>([]);
const arts = ref<OcCharacterArt[]>([]);
const members = ref<OcProjectMember[]>([]);
const loading = ref(false);
const tab = ref('chars');
const charMgr = ref<InstanceType<typeof CharacterManager> | null>(null);

const locked = ref(false);
const pwd = ref('');
const pwdLoading = ref(false);

const myId = computed(() => auth.user?.id || 0);
/** 负责人或成员编辑权才能改世界本身（公开世界的访客只能看） */
const canEdit = computed(() => {
  if (!project.value) return false;
  if (project.value.user_id === myId.value) return true;
  return myRole.value === 'owner' || myRole.value === 'editor';
});
const isOwner = computed(() => !!project.value && project.value.user_id === myId.value);
const myRole = computed(() => {
  const m = members.value.find((x) => x.user_id === myId.value);
  return m?.role || '';
});

const visLabel = computed(() =>
  project.value?.visibility === 'public' ? '公开' : project.value?.visibility === 'password' ? '密码公开' : '私有',
);
const visType = computed<'success' | 'warning' | 'info'>(() =>
  project.value?.visibility === 'public' ? 'success' : project.value?.visibility === 'password' ? 'warning' : 'info',
);

function tokenKey(id: number) {
  return `oc_project_token_${id}`;
}
function projectToken() {
  return localStorage.getItem(tokenKey(projectId.value)) || '';
}

// ---------- 加载 ----------
async function loadAll() {
  loading.value = true;
  try {
    const [p, w, c, a, m] = await Promise.all([
      ocProjectApi.get(projectId.value, projectToken() || undefined),
      ocProjectApi.worlds(projectId.value),
      ocApi.listCharacters({ scope: 'project', project_id: projectId.value, page_size: 50 }),
      ocApi.listProjectArts(projectId.value, projectToken() || undefined),
      ocProjectApi.members(projectId.value),
    ]);
    project.value = p.data?.data || null;
    worlds.value = w.data?.data?.list || [];
    chars.value = c.data?.data?.list || [];
    arts.value = a.data?.data?.list || [];
    members.value = m.data?.data?.list || [];
    locked.value = false;
    // 有世界之后才能建角色：项目刚建、还没有世界书时自动补一本同名世界书
    await ensureDefaultBook();
    // 默认选中第一本世界书，省一次手动点击
    if (worlds.value.length && !activeBookId.value) selectBook(worlds.value[0]);
    // 子组件可能早于上面这步就加载过（拿到空的世界书列表），这里让它重取一次，
    // 否则「新建角色卡」会被误判成「还没有世界」。
    await nextTick();
    charMgr.value?.reloadBooks();
    charMgr.value?.reload();
  } catch (e: any) {
    const code = e?.response?.status;
    const msg = e?.response?.data?.message || '';
    if (code === 403 && /密码|访问码|token/i.test(msg)) {
      locked.value = true;
      // 拿不到项目也能显示标题：密码框提示用
      project.value = project.value || null;
    } else if (code === 403) {
      locked.value = true;
    } else {
      ElMessage.error(msg || '加载世界失败');
    }
  } finally {
    loading.value = false;
  }
}

async function submitPwd() {
  if (!pwd.value.trim()) return;
  pwdLoading.value = true;
  try {
    const r = await ocProjectApi.access(projectId.value, pwd.value);
    const t = r.data?.data?.token;
    if (t) localStorage.setItem(tokenKey(projectId.value), t);
    pwd.value = '';
    await loadAll();
    ElMessage.success('已进入世界');
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '密码错误');
  } finally {
    pwdLoading.value = false;
  }
}

/** 角色必须归属世界书；项目刚建立时自动补一本，避免「请先创建世界」的死循环 */
async function ensureDefaultBook() {
  if (worlds.value.length > 0 || !project.value) return;
  try {
    await ocApi.createBook({
      title: project.value.title || '世界设定',
      summary: project.value.summary || '',
      visibility: 'private',
      project_id: projectId.value,
    });
    const w = await ocProjectApi.worlds(projectId.value);
    worlds.value = w.data?.data?.list || [];
  } catch {
    /* 只读成员建不了，忽略 */
  }
}

/** 角色 tab 内增删角色后同步本页的角色列表（形象图库按它分组） */
async function reloadChars() {
  try {
    const r = await ocApi.listCharacters({ scope: 'project', project_id: projectId.value, page_size: 50 });
    chars.value = r.data?.data?.list || [];
  } catch {
    /* 静默：图库沿用旧列表 */
  }
}

// ---------- 形象图库 ----------
const galFilter = ref<number | undefined>(undefined);
const galChars = computed(() => (galFilter.value ? chars.value.filter((c) => c.id === galFilter.value) : chars.value));

function artsOf(cid: number) {
  return arts.value.filter((a) => a.character_id === cid);
}
function artUrlsOf(cid: number) {
  return artsOf(cid).map((a) => mediaUrl(a.url));
}
const activeBookId = ref(0);
const activeBook = computed(() => worlds.value.find((b) => b.id === activeBookId.value) || null);
const entries = ref<OcWorldEntry[]>([]);
const newBookTitle = ref('');
const bookSaving = ref(false);

function selectBook(b: OcWorldBook) {
  activeBookId.value = b.id;
  loadEntries();
}

async function loadEntries() {
  if (!activeBookId.value) return;
  try {
    const r = await ocApi.getBook(activeBookId.value, projectToken() || undefined);
    entries.value = r.data?.data?.entries || [];
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '加载条目失败');
  }
}

async function createBook() {
  const title = newBookTitle.value.trim();
  if (!title) {
    ElMessage.warning('请填写世界书名称');
    return;
  }
  bookSaving.value = true;
  try {
    const r: any = await ocApi.createBook({ title, visibility: 'private', project_id: projectId.value });
    newBookTitle.value = '';
    const w = await ocProjectApi.worlds(projectId.value);
    worlds.value = w.data?.data?.list || [];
    const id = r?.data?.data?.id;
    if (id) selectBook({ id, title } as OcWorldBook);
    ElMessage.success('已创建世界书');
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '创建失败');
  } finally {
    bookSaving.value = false;
  }
}

// ---------- 成员 / 跨世界 ----------
const memberName = ref('');
const memberRole = ref('editor');
const memberSaving = ref(false);

async function addMember() {
  if (!memberName.value.trim()) return;
  memberSaving.value = true;
  try {
    await ocProjectApi.addMember(projectId.value, memberName.value.trim(), memberRole.value);
    memberName.value = '';
    const m = await ocProjectApi.members(projectId.value);
    members.value = m.data?.data?.list || [];
    ElMessage.success('已添加成员');
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '添加失败');
  } finally {
    memberSaving.value = false;
  }
}

async function removeMember(m: OcProjectMember) {
  try {
    await ocProjectApi.removeMember(projectId.value, m.user_id);
    const r = await ocProjectApi.members(projectId.value);
    members.value = r.data?.data?.list || [];
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '移除失败');
  }
}

function roleLabel(r: string) {
  return r === 'owner' ? '负责人' : r === 'viewer' ? '只读' : '编辑';
}

const linkBookId = ref<number | undefined>(undefined);
const links = ref<OcWorldLink[]>([]);
const linkCandidates = ref<OcWorldBook[]>([]);
const linkTarget = ref<number | undefined>(undefined);
const linkLabel = ref('');
const linkSaving = ref(false);

async function loadLinks() {
  if (!linkBookId.value) return;
  try {
    const r = await ocProjectApi.listLinks(linkBookId.value);
    links.value = r.data?.data?.list || [];
    const mine = await ocApi.listBooks({ scope: 'usable', page_size: 50 });
    linkCandidates.value = (mine.data?.data?.list || []).filter((b: OcWorldBook) => b.id !== linkBookId.value);
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '加载链接失败');
  }
}

async function addLink() {
  if (!linkBookId.value || !linkTarget.value) return;
  linkSaving.value = true;
  try {
    await ocProjectApi.addLink(linkBookId.value, linkTarget.value, linkLabel.value.trim());
    linkTarget.value = undefined;
    linkLabel.value = '';
    await loadLinks();
    ElMessage.success('已建立跨世界链接');
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '建立链接失败');
  } finally {
    linkSaving.value = false;
  }
}

async function removeLink(l: OcWorldLink) {
  try {
    await ocProjectApi.removeLink(l.id);
    await loadLinks();
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '删除失败');
  }
}

// ---------- 世界设置 ----------
const setDlg = ref(false);
const setSaving = ref(false);
const setForm = reactive({ title: '', summary: '', cover_url: '', category: '', visibility: 'private', password: '' });

function openSetting() {
  if (!project.value) return;
  Object.assign(setForm, {
    title: project.value.title,
    summary: project.value.summary || '',
    cover_url: project.value.cover_url || '',
    category: project.value.category || '',
    visibility: project.value.visibility,
    password: '',
  });
  setDlg.value = true;
  tab.value = 'settings';
}

async function saveSetting() {
  if (!setForm.title.trim()) {
    ElMessage.warning('请填写世界名称');
    return;
  }
  setSaving.value = true;
  try {
    await ocProjectApi.update(projectId.value, {
      title: setForm.title,
      summary: setForm.summary,
      cover_url: setForm.cover_url,
      category: setForm.category,
      visibility: setForm.visibility,
      password: setForm.password || undefined,
    });
    setDlg.value = false;
    ElMessage.success('已保存');
    const p = await ocProjectApi.get(projectId.value, projectToken() || undefined);
    project.value = p.data?.data || project.value;
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '保存失败');
  } finally {
    setSaving.value = false;
  }
}

async function removeProject() {
  try {
    await ocProjectApi.remove(projectId.value);
    ElMessage.success('世界已删除');
    router.push('/subculture');
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '删除失败');
  }
}

// 同一组件被不同 :id 复用时不会重新 mount（Vue Router 同记录复用实例），
// 必须监听参数变化手动重载，否则从 A 世界跳 B 世界会看到 A 的数据。
watch(
  () => route.params.id,
  (v) => {
    if (!v) return;
    activeBookId.value = 0;
    entries.value = [];
    linkBookId.value = undefined;
    links.value = [];
    tab.value = 'chars';
    loadAll();
  },
);

onMounted(() => {
  loadAll();
});
const artRef = ref<any>(null);
const entryRef = ref<any>(null);

async function reloadArts() {
  try {
    const r = await ocApi.listProjectArts(projectId.value, projectToken() || undefined);
    arts.value = r.data?.data?.list || [];
  } catch { /* 忽略 */ }
}

function kindLabel(k: string) {
  return k === 'emote' ? '表情' : k === 'ref' ? '设定参考' : k === 'scene' ? '场景' : '立绘';
}
function entryKindLabel(k: string) {
  return k === 'faction' ? '势力' : k === 'place' ? '地点' : k === 'rule' ? '规则' : k === 'event' ? '事件' : '世界';
}
</script>

<style scoped src="./parts/world.css"></style>
