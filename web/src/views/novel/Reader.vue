<template>
  <div class="reader-page" v-loading="loading" :style="{ '--reader-font-size': fontSizePx }">
    <!-- #65 作品级阅读权限拦截（登录 / 粉丝 / 会员 / 付费 / 私密） -->
    <ReadPermissionGate
      :reason="permDeny.reason"
      :message="permDeny.message"
      :author-id="novelAuthorId"
      content-type="novel"
      :content-id="novelId"
      @close="closePermDeny"
      @purchased="onPurchased"
    />
    <!-- 阅读进度（长章节必备：知道还剩多少） -->
    <div class="reader-progress" :title="`已读 ${progressPct}%`">
      <span class="reader-progress-bar" :style="{ width: progressPct + '%' }" />
    </div>

    <!-- 顶部导航 -->
    <div class="reader-toolbar">
      <el-button text @click="$router.push(`/novel/${novelId}`)">
        <el-icon><ArrowLeft /></el-icon><span class="desktop-only"> 返回</span>
      </el-button>
      <el-button text @click="openToc">
        <el-icon><List /></el-icon><span class="desktop-only"> 目录</span>
      </el-button>
      <!-- 字号调节：小 / 中 / 大，按浏览器记住。中文长章节全靠这个 -->
      <el-tooltip :content="`正文字号：${FONT_LABELS[fontLevel]}（点击切换）`" placement="bottom">
        <el-button text class="reader-font-btn" @click="cycleFont">
          <span class="reader-font-glyph">A</span>
          <span class="reader-font-dot">{{ fontLevel + 1 }}</span>
        </el-button>
      </el-tooltip>
      <span class="reader-title">{{ novelTitle }} · 第{{ chapterNum }}章 {{ chapter?.title }}</span>
      <el-tag v-if="aiMarkLabel" size="small" type="warning" effect="plain" class="reader-ai-mark">{{ aiMarkLabel }}</el-tag>
      <!-- 精读：书签 / 批注 -->
      <template v-if="authStore.isLoggedIn && !isTrialExceeded">
        <el-button
          text
          :class="{ 'note-active': myBookmark }"
          :title="myBookmark ? '已收藏，点击删除书签' : '收藏本章'"
          @click="toggleBookmark"
        >
          <el-icon><Star /></el-icon><span class="desktop-only"> {{ myBookmark ? '已书签' : '书签' }}</span>
        </el-button>
        <el-button text :disabled="!hasSelection && !lastNoteSelection" :title="hasSelection || lastNoteSelection ? '为选中内容添加批注' : '先选中正文文字再批注'" @mousedown.prevent @click="openAnnotationDialog">
          <el-icon><EditPen /></el-icon><span class="desktop-only"> 批注</span>
        </el-button>
        <!-- 本章划线列表：原来只能靠"碰巧点到正文里的下划线"才发现公开批注，
             没人知道自己划了多少、别人划了什么。 -->
        <el-button text :class="{ 'note-active': showNotesPanel }" title="本章划线 / 批注" @click="showNotesPanel = !showNotesPanel">
          <el-icon><Notebook /></el-icon>
          <span class="desktop-only"> 划线</span>
          <span v-if="chapterNotes.length" class="note-count">{{ chapterNotes.length }}</span>
        </el-button>
        <el-button text title="我的笔记（书签与批注）" @click="$router.push('/reading')">
          <el-icon><Collection /></el-icon><span class="desktop-only"> 笔记</span>
        </el-button>
        <!-- 语音朗读（gap-audit #18）：服务端合成，产物落站内 uploads -->
        <el-dropdown trigger="click" @command="ttsEngineCommand">
          <el-button text :loading="ttsLoading" :title="ttsPlaying ? '停止朗读' : '朗读本章'">
            <el-icon><Microphone /></el-icon>
            <span class="desktop-only"> {{ ttsPlaying ? '停止' : '朗读' }}</span>
            <el-icon class="el-icon--right"><ArrowDown /></el-icon>
          </el-button>
          <template #dropdown>
            <el-dropdown-item command="toggle">{{ ttsPlaying ? '停止朗读' : '开始朗读' }}</el-dropdown-item>
            <el-dropdown-item divided disabled>选择引擎</el-dropdown-item>
            <el-dropdown-item command="browser">浏览器朗读（免费）{{ ttsEngine === 'browser' ? ' ✓' : '' }}</el-dropdown-item>
            <el-dropdown-item command="cloud">云端 TTS{{ ttsEngine === 'cloud' ? ' ✓' : '' }}</el-dropdown-item>
          </template>
        </el-dropdown>
      </template>
      <div class="reader-nav desktop-only" v-if="!isTrialExceeded">
        <el-button size="small" :disabled="chapterNum <= 1" @click="goChapter(chapterNum - 1)">
          上一章
        </el-button>
        <el-button size="small" :disabled="chapterNum >= totalChapters" @click="goChapter(chapterNum + 1)">
          下一章
        </el-button>
      </div>
    </div>

    <!-- 自定义模板Header区域 -->
    <div v-if="headerFrames.length > 0" class="template-zone template-header">
      <div v-for="f in headerFrames" :key="f.id" class="template-frame-wrapper">
        <!-- 非沙盒注入：作者本人页面直接同源嵌入（无 sandbox 限制） -->
        <iframe
          v-if="isInlineFrame(f)"
          :src="previewUrl(f.id) + '?chapter=' + chapterNum + '&novel=' + novelId"
          class="template-iframe"
          @load="onFrameLoaded($event)"
        />
        <!-- 沙盒模式：受限 iframe -->
        <iframe
          v-else
          :src="previewUrl(f.id) + '?chapter=' + chapterNum + '&novel=' + novelId"
          :sandbox="f.has_controls ? 'allow-scripts allow-forms allow-popups' : 'allow-scripts'"
          class="template-iframe"
          @load="onFrameLoaded($event)"
        />
      </div>
    </div>

    <ReaderTocDrawer v-model:visible="showToc" :chapters="chapters" :toc-loading="tocLoading" :chapter-num="chapterNum" :novel-title="novelTitle" @jump="jumpToChapter" />

    <!-- 正文 -->
    <div class="reader-body">
      <div v-if="isTrialExceeded" class="trial-notice">
        <el-result icon="warning" title="试读已结束" sub-title="未登录用户仅可阅读前 {{ trialLimit }} 章（约30%）。请登录后继续阅读全文。">
          <template #extra>
            <el-button type="primary" @click="$router.push('/login')">去登录</el-button>
            <el-button @click="$router.push(`/novel/${novelId}`)">返回作品页</el-button>
          </template>
        </el-result>
      </div>
      <div v-else class="reader-content">
        <!-- 图片类形态（漫画体 / 图片模式）：以有序图片集呈现 -->
        <template v-if="isImageModeView">
          <div v-if="chapterImages.length === 0" class="reader-empty-img">本章暂无图片</div>
          <!-- 漫画体：逐页翻看 -->
          <template v-else-if="effectiveMode === 'comic'">
            <div class="reader-comic-page">
              <img :src="chapterImages[comicPage].url" :alt="chapterImages[comicPage].caption || ('第' + (comicPage + 1) + '页')" />
              <p v-if="chapterImages[comicPage].caption" class="reader-img-cap">{{ chapterImages[comicPage].caption }}</p>
            </div>
            <div class="reader-comic-nav">
              <el-button :disabled="comicPage === 0" @click="comicPage--">上一页</el-button>
              <span class="reader-comic-ind">{{ comicPage + 1 }} / {{ chapterImages.length }}</span>
              <el-button :disabled="comicPage === chapterImages.length - 1" @click="comicPage++">下一页</el-button>
            </div>
          </template>
          <!-- 图片模式：流览图集 -->
          <template v-else>
            <div v-for="(img, idx) in chapterImages" :key="idx" class="reader-img-item">
              <img :src="img.url" :alt="img.caption || ('图' + (idx + 1))" />
              <p v-if="img.caption" class="reader-img-cap">{{ img.caption }}</p>
            </div>
          </template>
        </template>
        <!-- 文字类形态：话本气泡体 / 散文 / 混排 -->
        <template v-else>
          <!-- 话本气泡体：气泡视图 / 原文视图切换 -->
          <div v-if="isScriptMode" class="reader-script-switch">
            <el-radio-group v-model="scriptView" size="small" @change="renderCurrent">
              <el-radio-button value="bubble">气泡对话</el-radio-button>
              <el-radio-button value="text">原文</el-radio-button>
            </el-radio-group>
            <span class="rs-tip">
              {{ effectiveMode === 'mixed' ? '混排作品：对话为气泡，其余段落按正文排版' : '话本作品：按「角色：台词」解析为对话气泡' }}
            </span>
          </div>
          <div v-if="chapter?.content" class="reader-md-wrap">
            <div class="reader-md markdown-body cherry-markdown cherry-previewer" data-code-block-theme="default" data-inline-code-theme="red" v-html="renderedHtml" ref="mdContainer"
              @click="onMdClick"
              @pointerdown="onBubbleDown"
              @pointerup="cancelBubblePress"
              @pointercancel="cancelBubblePress"
              @pointermove="onBubbleMove"
              @contextmenu="onBubbleContextMenu"></div>
          </div>
          <p v-else-if="chapter" style="text-align:center;color:var(--warning-color)">章节已加载但内容为空（content长度=0）</p>
          <p v-else style="text-align:center;color:var(--text-muted)">暂无内容（chapter 为 null）</p>
        </template>
      </div>
    </div>

    <!-- ===== 本章划线 / 批注面板 =====
         自建侧栏而不是 el-drawer：本页是沉浸阅读场景，抽屉会挡住正文且要处理遮罩层级；
         这里做成固定右侧窄栏，点条目滚动到正文对应划线并闪一下。 -->
    <transition name="notes-slide">
      <aside v-if="showNotesPanel" class="reader-notes" aria-label="本章划线">
        <header class="rn-head">
          <span class="rn-title">本章划线 <b>{{ chapterNotes.length }}</b></span>
          <el-button text size="small" @click="showNotesPanel = false">收起</el-button>
        </header>

        <div v-if="chapterNotes.length === 0" class="rn-empty">
          <p>还没有划线。</p>
          <p class="rn-empty-hint">用鼠标选中正文里的一句话，在浮出的「批注」里写下想法 —— 公开批注别人也能看到。</p>
        </div>

        <ul v-else class="rn-list">
          <li
            v-for="n in chapterNotes"
            :key="n.id"
            class="rn-item"
            :class="{ 'is-mine': n.user_id === authStore.user?.id }"
            @click="focusNote(n)"
          >
            <p class="rn-quote">{{ n.selected_text }}</p>
            <p class="rn-content">{{ n.content || '（未填写想法）' }}</p>
            <div class="rn-meta">
              <span class="rn-who">{{ n.user_id === authStore.user?.id ? '我' : (n.username || '匿名用户') }}</span>
              <span v-if="n.visibility !== 'public'" class="rn-priv">仅自己可见</span>
              <span class="rn-time">{{ formatNoteTime(n.created_at) }}</span>
            </div>
          </li>
        </ul>
      </aside>
    </transition>

    <!-- 底部导航 -->
    <div v-if="!isTrialExceeded" class="reader-footer">
      <el-button :disabled="chapterNum <= 1" @click="goChapter(chapterNum - 1)">上一章</el-button>
      <el-button :disabled="chapterNum >= totalChapters" @click="goChapter(chapterNum + 1)">下一章</el-button>
    </div>

    <!-- 选区浮动批注按钮：鼠标/手指拉取选中正文文字后，出现在选区旁 -->
    <transition name="anno-float">
      <div
        v-if="showAnnoFloat && authStore.isLoggedIn && !isTrialExceeded"
        class="anno-float-btn"
        :style="{ left: annoFloatPos.x + 'px', top: annoFloatPos.y + 'px' }"
        @mousedown.prevent.stop
        @touchstart.prevent.stop
        @click.stop="onAnnoFloatClick"
      >
        <el-icon :size="14"><EditPen /></el-icon>
        <span>批注</span>
      </div>
    </transition>

    <!-- 自定义模板Footer区域 -->
    <div v-if="footerFrames.length > 0" class="template-zone template-footer">
      <div v-for="f in footerFrames" :key="f.id" class="template-frame-wrapper">
        <iframe
          v-if="isInlineFrame(f)"
          :src="previewUrl(f.id) + '?chapter=' + chapterNum + '&novel=' + novelId"
          class="template-iframe"
          @load="onFrameLoaded($event)"
        />
        <iframe
          v-else
          :src="previewUrl(f.id) + '?chapter=' + chapterNum + '&novel=' + novelId"
          :sandbox="f.has_controls ? 'allow-scripts allow-forms allow-popups' : 'allow-scripts'"
          class="template-iframe"
          @load="onFrameLoaded($event)"
        />
      </div>
    </div>

    <!-- 评论 -->
    <div class="page-container" v-if="!isTrialExceeded">
      <h2 class="section-title">本章评论</h2>
      <CommentSection ref="commentSectionRef" :novel-id="novelId" :chapter-number="chapterNum" :novel-category="novelCategory" :owner-id="novelAuthorId" />
    </div>

    <!-- 书签对话框 -->
    <el-dialog v-model="showBookmarkDialog" title="🔖 添加书签" width="420px">
      <el-form label-width="72px">
        <el-form-item label="位置">第 {{ chapterNum }} 章 · {{ chapter?.title }}</el-form-item>
        <el-form-item label="备注">
          <el-input v-model="bookmarkContent" type="textarea" :rows="3" maxlength="500" placeholder="这本书写到哪里了？可留空" />
        </el-form-item>
        <el-form-item label="可见性">
          <el-switch v-model="bookmarkPublic" active-text="公开" inactive-text="私密" />
          <span class="note-hint">公开书签会展示在作品页和笔记广场</span>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="showBookmarkDialog = false">取消</el-button>
        <el-button type="primary" :loading="savingNote" @click="saveBookmark">保存书签</el-button>
      </template>
    </el-dialog>

    <!-- 批注对话框（新建） -->
    <el-dialog v-model="showAnnotationDialog" title="📝 添加批注" width="460px">
      <div class="note-selected">{{ annotationSelection }}</div>
      <el-input v-model="annotationContent" type="textarea" :rows="4" maxlength="2000" placeholder="写下你的批注/想法…" />
      <div class="note-vis-row">
        <el-switch v-model="annotationPublic" active-text="公开" inactive-text="私密" />
        <span class="note-hint">公开批注对所有人可见</span>
      </div>
      <template #footer>
        <el-button @click="showAnnotationDialog = false">取消</el-button>
        <el-button type="primary" :loading="savingNote" @click="saveAnnotation">保存批注</el-button>
      </template>
    </el-dialog>

    <!-- 批注详情（查看/编辑/删除） -->
    <el-dialog v-model="showNoteDetail" :title="detailNote?.type === 'bookmark' ? '🔖 书签' : '📝 批注'" width="460px">
      <div v-if="detailNote?.selected_text" class="note-selected">{{ detailNote.selected_text }}</div>
      <el-input v-if="detailNote?.user_id === authStore.user?.id" v-model="detailContent" type="textarea" :rows="4" maxlength="2000" />
      <p v-else class="note-detail-content">{{ detailNote?.content || '（无内容）' }}</p>
      <div v-if="detailNote?.user_id === authStore.user?.id" class="note-vis-row">
        <el-switch v-model="detailPublic" active-text="公开" inactive-text="私密" />
        <span class="note-hint">切换可见性</span>
      </div>
      <div class="note-meta">
        <span v-if="detailNote?.username">{{ detailNote.username }} · </span>
        {{ formatNoteTime(detailNote?.created_at) }}
      </div>
      <template #footer>
        <el-button v-if="detailNote?.user_id === authStore.user?.id" type="danger" plain @click="deleteDetailNote">删除</el-button>
        <el-button v-if="detailNote?.user_id === authStore.user?.id" type="primary" :loading="savingNote" @click="updateDetailNote">保存修改</el-button>
        <el-button @click="showNoteDetail = false">关闭</el-button>
      </template>
    </el-dialog>

    <!-- 敏感分区确认弹窗 -->
    <SensitiveZoneGuard
      :visible="showZoneGuard"
      :zone-name="zoneGuardName"
      :is-cross-domain="zoneGuardCross"
      :custom-warning="novelWallWarning"
      @confirm="onZoneConfirmed"
      @cancel="onZoneCancelled"
    />
    <!-- 气泡长按互动（gap-audit #22）：复制 / 引用评论 / 收藏本章 -->
    <div v-if="bubbleSheet.visible" class="bubble-sheet-mask" @click.self="closeBubbleSheet">
      <div class="bubble-sheet">
        <div class="bs-head">
          <span class="bs-speaker">{{ bubbleSheet.speaker || '旁白' }}</span>
          <span class="bs-text">{{ bubbleSheet.text }}</span>
        </div>
        <div class="bs-actions">
          <button class="bs-btn" @click="bubbleCopy">📋 复制台词</button>
          <button class="bs-btn" @click="bubbleQuote">💬 引用评论</button>
          <button class="bs-btn" @click="bubbleBookmark">⭐ 收藏本章</button>
          <button class="bs-btn bs-cancel" @click="closeBubbleSheet">取消</button>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, computed, onMounted, onBeforeUnmount, watch, nextTick } from 'vue';
import ReaderTocDrawer from './parts/ReaderTocDrawer.vue';
import { useReaderTTS } from './parts/useReaderTTS';
import { useAiMark } from '@/composables/useAiMark';
import { useViewTracker } from '@/composables/useViewTracker';
import { useRoute, useRouter } from 'vue-router';
import { novelApi, chapterApi, type Chapter } from '@/api/novel';
import { bookshelfApi } from '@/api/novel/bookshelf';
import { readingApi, type ReadingNote } from '@/api/novel/reading';
import { useAuthStore } from '@/stores/auth';
import { useAppStore } from '@/stores/app';
import { renderMarkdown, renderMermaidBlocks, renderChemfigBlocks } from '@/markdown/renderer';
import CommentSection from '@/components/comment/CommentSection.vue';
import SensitiveZoneGuard from '@/components/common/SensitiveZoneGuard.vue';
import { shouldShowGuard, markZoneConfirmed, setLastZone } from '@/utils/sensitiveZone';
import { frameApi } from '@/api/home/frame';
import { ElMessage } from 'element-plus';
import { aiCostApi } from '@/api/admin/costrisk';
import { ArrowLeft, List, Star, EditPen, Notebook, Microphone, Collection, ArrowDown } from '@element-plus/icons-vue';
import ReadPermissionGate from '@/components/readperm/ReadPermissionGate.vue';
import { parseReadPermDeny } from '@/api/readperm';
import { isImageMode, type ChapterImage } from '@/api/novel/script';

const authStore = useAuthStore();

// #65 权限拒绝状态：有 reason 时由 ReadPermissionGate 接管引导
const permDeny = ref({ reason: '', message: '' });
function closePermDeny() {
  permDeny.value = { reason: '', message: '' };
  router.push(`/novel/${novelId.value}`);
}
// #67 购买成功后整页刷新，让后端重新按「已购」放行
function onPurchased() {
  window.location.reload();
}

const route = useRoute();
const router = useRouter();

const novelId = ref(Number(route.params.id));
const chapterNum = ref(Number(route.params.chapter));
const loading = ref(false);
const chapter = ref<Chapter | null>(null);
// AI 生成标识（章节详情徽标）
const { label: aiMarkLabel, load: loadAiMark } = useAiMark();
const htmlContent = ref('');
const novelTitle = ref('');
const novelCategory = ref('');
const novelCategories = ref<string[]>([]);
const novelAuthorId = ref(0);
const novelWallEnabled = ref(true);
const novelWallWarning = ref('');
const totalChapters = ref(0);

// 足迹埋点：小说按「读到第几章」记录，进度按章节占比算。
// 翻章时先结算上一章的停留时长，再开始记新的一章，否则时长会全算到最后一章头上。
const { begin: trackBegin, flush: trackFlush } = useViewTracker(() => ({
  kind: 'novel',
  targetId: novelId.value,
  chapter: chapterNum.value,
  progress: totalChapters.value > 0 ? Math.round((chapterNum.value * 100) / totalChapters.value) : 0,
}));
watch(chapterNum, () => {
  trackFlush();
  trackBegin();
});

// 章节目录抽屉
// 章节目录抽屉：按需加载；展开与滚动定位由 ReaderTocDrawer 自管
const showToc = ref(false);
const tocLoading = ref(false);
const chapters = ref<Chapter[]>([]);

async function openToc() {
  showToc.value = true;
  if (chapters.value.length > 0) return;
  tocLoading.value = true;
  try {
    const res = await chapterApi.getChapters(novelId.value);
    chapters.value = res.data.data || [];
  } catch { /* 目录加载失败静默 */ }
  tocLoading.value = false;
}

function jumpToChapter(num: number) {
  showToc.value = false;
  if (num === chapterNum.value) return;
  goChapter(num);
}

const headerFrames = ref<any[]>([]);
const footerFrames = ref<any[]>([]);
const frameLoaded = ref<Record<number, boolean>>({});

function previewUrl(frameId: number) { return frameApi.getPreview(frameId); }

// 非沙盒注入判定：仅当模板声明 inline 且当前访问者是模板作者本人时生效
function isInlineFrame(f: any): boolean {
  return f.run_mode === 'inline' && authStore.user?.id === f.user_id;
}

function onFrameLoaded(e: Event) {
  const iframe = e.target as HTMLIFrameElement;
  try {
    // 自适应高度：根据iframe内部内容调整
    const body = iframe.contentDocument?.body;
    if (body) {
      const h = body.scrollHeight;
      if (h > 60) iframe.style.height = h + 'px';
    }
  } catch {
    // 跨域限制下无法读取contentDocument，使用默认高度
    iframe.style.height = '200px';
  }
}

async function loadFrames() {
  try {
    const res = await frameApi.getByNovel(novelId.value);
    if (res.data.code === 0) {
      const frames = res.data.data || [];
      // position 为 footer 的模板放正文下方；空值或其它值默认 header（向后兼容）
      headerFrames.value = frames.filter((f: any) => f.position !== 'footer');
      footerFrames.value = frames.filter((f: any) => f.position === 'footer');
    }
  } catch { /* 静默失败，模板非必需 */ }
}

// 敏感分区确认
const showZoneGuard = ref(false);
const zoneGuardName = ref('');
const zoneGuardCross = ref(false);

const trialLimit = computed(() => Math.min(5, Math.ceil(totalChapters.value * 0.3)));
const isTrialExceeded = computed(() => !authStore.isLoggedIn && chapterNum.value > trialLimit.value);

function goChapter(num: number) {
  router.push(`/author/${novelAuthorId.value}/novel/${novelId.value}/read/${num}`);
}

async function loadChapter() {
  loading.value = true;
  try {
    const [chRes, novelRes] = await Promise.all([
      chapterApi.getChapter(novelId.value, chapterNum.value),
      novelApi.getNovel(novelId.value),
    ]);
    const detail = chRes.data.data;
    chapter.value = detail?.chapter || null;
    // 章节加载后取 AI 生成标识（无标记则徽标不显示）
    if (chapter.value?.id) loadAiMark('novel_chapter', chapter.value.id);
    htmlContent.value = detail?.html_content || '';
    novelMode.value = (detail as any)?.novel_mode || novelRes.data.data.mode || 'prose';
    chapterMode.value = (detail as any)?.chapter_mode || '';
    // 图片类形态：解析章节图片集（有序 [{url,caption}]）
    comicPage.value = 0;
    try {
      const raw = (chapter.value as any)?.images;
      chapterImages.value = Array.isArray(raw) ? raw : (raw ? JSON.parse(raw) : []);
    } catch {
      chapterImages.value = [];
    }
    if (!Array.isArray(chapterImages.value)) chapterImages.value = [];
    if (!chapter.value) {
      console.error('章节内容为空', detail);
    }
    novelTitle.value = novelRes.data.data.title;
    novelCategory.value = novelRes.data.data.category || '';
    novelCategories.value = novelRes.data.data.categories || (novelRes.data.data.category ? [novelRes.data.data.category] : []);
    novelAuthorId.value = novelRes.data.data.author_id || 0;
    novelWallEnabled.value = novelRes.data.data.wall_enabled !== false;
    novelWallWarning.value = novelRes.data.data.wall_warning || '';
    totalChapters.value = novelRes.data.data.total_chapters;
    localStorage.setItem(
      `reading-progress-${novelId.value}`,
      JSON.stringify({ chapter: chapterNum.value, time: Date.now() })
    );
    window.scrollTo(0, 0);

    // 加载自定义模板
    loadFrames();

    // 同步阅读进度到后端书架（静默失败）
    if (authStore.isLoggedIn) {
      try {
        await bookshelfApi.updateProgress(novelId.value, chapterNum.value);
      } catch {
        // 书架同步失败不阻断阅读
      }
    }

    // 敏感分区检查
    await checkSensitiveZone();

    // 精读：加载本章书签/批注 + 公开批注（渲染后高亮）
    loadNotes();
  } catch (e) {
    const deny = parseReadPermDeny(e);
    if (deny) {
      // 受限内容：清空已取到的任何片段，交由引导卡片接管
      chapter.value = null;
      htmlContent.value = '';
      permDeny.value = deny;
    } else {
      console.error(e);
    }
  } finally {
    loading.value = false;
  }
}

async function checkSensitiveZone() {
  // author custom wall: if wall_warning present and wall_enabled, trigger directly
  if (novelWallEnabled.value !== false && novelWallWarning.value) {
    zoneGuardName.value = novelCategory.value || novelTitle.value || 'wall';
    zoneGuardCross.value = false;
    showZoneGuard.value = true;
    return;
  }
  const cats = novelCategories.value.length > 0 ? novelCategories.value : (novelCategory.value ? [novelCategory.value] : []);
  if (cats.length === 0) return;
  const guard = await shouldShowGuard(cats, {
    authorId: novelAuthorId.value,
    userId: authStore.user?.id, wallEnabled: novelWallEnabled.value,
  });
  if (guard?.needed) {
    zoneGuardName.value = guard.zoneName;
    zoneGuardCross.value = guard.isCrossDomain;
    showZoneGuard.value = true;
  }
}

function onZoneConfirmed() {
  markZoneConfirmed(zoneGuardName.value);
  setLastZone(zoneGuardName.value);
  showZoneGuard.value = false;
}

function onZoneCancelled() {
  showZoneGuard.value = false;
  router.push('/');
}

watch(
  () => route.params.chapter,
  (newVal) => {
    chapterNum.value = Number(newVal);
    loadChapter();
  }
);

// ── Markdown 渲染 + Mermaid 异步处理 ──
const mdContainer = ref<HTMLElement | null>(null);
const renderedHtml = ref('');

// ---------- 语音朗读（委托 useReaderTTS，浏览器/云端引擎自管）----------
const { ttsLoading, ttsPlaying, ttsEngine, ttsEngineCommand, toggleTTS, stopTTS } = useReaderTTS(
  () => chapter.value?.content || '',
  () => authStore.isLoggedIn,
);

const FONT_SIZES = ['0.95rem', '1.05rem', '1.2rem'];
const FONT_LABELS = ['小', '中', '大'];
const FONT_KEY = 'nvs_reader_font_level';
const fontLevel = ref(Math.min(2, Math.max(0, Number(localStorage.getItem(FONT_KEY) ?? 1) || 0)));
const fontSizePx = computed(() => FONT_SIZES[fontLevel.value]);

function cycleFont() {
  fontLevel.value = (fontLevel.value + 1) % FONT_SIZES.length;
  localStorage.setItem(FONT_KEY, String(fontLevel.value));
}

// ---------- 阅读进度 ----------
const progressPct = ref(0);
function updateProgress() {
  const doc = document.documentElement;
  const total = doc.scrollHeight - window.innerHeight;
  progressPct.value = total <= 0 ? 0 : Math.min(100, Math.max(0, Math.round((window.scrollY / total) * 100)));
}

const novelMode = ref('prose');
const chapterMode = ref('');
const effectiveMode = computed(() => chapterMode.value || novelMode.value || 'prose');
const isScriptMode = computed(() => effectiveMode.value === 'script' || effectiveMode.value === 'mixed');
const isImageModeView = computed(() => isImageMode(effectiveMode.value));
const chapterImages = ref<ChapterImage[]>([]);
const comicPage = ref(0);
const scriptView = ref<'bubble' | 'text'>('bubble');

// 章节标题大字（明确需求，不可去掉）：
// 阅读器正文必须与编辑器/管理列表一样显示章节标题的大字（一级标题）。
// 规则：
//   1. 参照上传的 md 文件——若正文首个非空行已是标题且包含章节标题 → 原样保留（不重复、不删除）；
//   2. 用户输入/存量数据库章节——正文没有标题时，渲染期前置注入「# 第N章 标题」一级标题。
// 说明：注入发生在渲染期，不改写数据库内容文件，不影响哈希/签名校验；
// 因此「之前已在数据库的章节」同样自动生效，无需逐一改数据。
function ensureChapterTitle(md: string, num: number, title: string): string {
  const t = (title || '').trim();
  if (!t || !md) return md;
  // 首个非空行
  const firstLine = (md.replace(/^\s+/, '').split('\n').find((l) => l.trim() !== '') || '').trim();
  if (/^#{1,6}\s+/.test(firstLine)) {
    const heading = firstLine.replace(/^#{1,6}\s+/, '').replace(/[*_`~#]/g, '').trim();
    if (heading && (heading.includes(t) || t.includes(heading))) {
      return md; // md 已自带标题（上传文件场景），保持原样
    }
  }
  // 前置注入一级标题（用户输入/存量数据兜底）
  const prefix = `第${num}章`;
  const display = t.startsWith(prefix) ? t : `${prefix} ${t}`;
  return `# ${display}\n\n${md}`;
}

// 渲染入口：话本气泡视图直接用服务端渲染结果，其余走 Markdown
function renderCurrent() {
  const content = chapter.value?.content || '';
  if (!content) { renderedHtml.value = ''; return; }
  if (isScriptMode.value && scriptView.value === 'bubble') {
    renderedHtml.value = htmlContent.value || '';
    return;
  }
  try {
    const md = ensureChapterTitle(content, chapterNum.value, chapter.value?.title || '');
    const html = renderMarkdown(md);
    renderedHtml.value = html;
  } catch (e: any) {
    console.error('[NVS] Reader: renderMarkdown error:', e);
    renderedHtml.value = '<p style=color:red>渲染失败: ' + (e.message || String(e)) + '</p>';
  }
  nextTick(() => {
    if (mdContainer.value) {
      renderMermaidBlocks(mdContainer.value);
      renderChemfigBlocks(mdContainer.value);
    }
  });
}

watch(() => chapter.value?.content, () => renderCurrent());

// ── 精读：书签 + 批注（公开/私密） ──
const myBookmark = ref<ReadingNote | null>(null);
const myAnnotations = ref<ReadingNote[]>([]);
const publicNotes = ref<ReadingNote[]>([]);
const showNotesPanel = ref(false);

/**
 * 本章划线（自己的 + 公开的，按创建时间倒序）。
 * 去重：自己已公开的批注会同时出现在 myAnnotations 与 publicNotes 里，
 * 不去重会出现两条一模一样。
 */
const chapterNotes = computed<ReadingNote[]>(() => {
  const seen = new Set<number>();
  const all: ReadingNote[] = [];
  for (const n of [...myAnnotations.value, ...publicNotes.value]) {
    if (!n.selected_text || seen.has(n.id)) continue;
    seen.add(n.id);
    all.push(n);
  }
  return all.sort((a, b) => (b.created_at || '').localeCompare(a.created_at || ''));
});

/** 点侧栏条目：滚动到正文对应划线并闪一下（找不到就提示，不要静默失败） */
async function focusNote(n: ReadingNote) {
  const el = mdContainer.value?.querySelector(`mark.note-ann[data-note-id="${n.id}"]`) as HTMLElement | null;
  if (!el) {
    ElMessage.warning('正文里没找到这条划线（可能改写后文本已变化）');
    return;
  }
  el.scrollIntoView({ block: 'center', behavior: 'smooth' });
  el.classList.add('is-flash');
  window.setTimeout(() => el.classList.remove('is-flash'), 1400);
}

const showBookmarkDialog = ref(false);
const bookmarkContent = ref('');
const bookmarkPublic = ref(false);
const showAnnotationDialog = ref(false);
const annotationSelection = ref('');
const annotationContent = ref('');
const annotationPublic = ref(false);
const showNoteDetail = ref(false);
const detailNote = ref<ReadingNote | null>(null);
const detailContent = ref('');
const detailPublic = ref(false);
const savingNote = ref(false);

// 是否已选中正文文字（批注按钮可用）
// window.getSelection() 不是响应式数据，Vue computed 不会因选区变化自动重算，
// 按钮会一直停在旧的 disabled 状态 → 用 selectionTick 作为显式重算信号。
const selectionTick = ref(0);
// 缓存最近一次有效选区：某些浏览器点击工具条按钮（mousedown）会清空 selection，
// 此时仍能凭缓存打开批注框，避免「明明选了字却提示先选中文字」。
const lastNoteSelection = ref<{ text: string; inMd: boolean } | null>(null);
function captureNoteSelection() {
  const sel = window.getSelection?.();
  const txt = sel?.toString()?.trim() || '';
  if (txt && mdContainer.value?.contains(sel!.anchorNode)) {
    lastNoteSelection.value = { text: txt, inMd: true };
  }
}
const hasSelection = computed(() => {
  selectionTick.value; // 依赖：mouseup / selectionchange 时递增
  const sel = window.getSelection?.();
  const txt = sel?.toString()?.trim();
  return !!txt && !!mdContainer.value && mdContainer.value.contains(sel!.anchorNode);
});

// ====== 选区浮动批注按钮 ======
// 用户用光标/手指拉取选中正文中的一段文字后，在选区旁弹出「批注」按钮，
// 点击即打开批注弹窗（无需到顶部工具栏找灰色按钮）。
const showAnnoFloat = ref(false);
const annoFloatPos = ref({ x: 0, y: 0 });

// 键盘/辅助技术改变选区时也要触发重算与浮动按钮刷新
function onSelectionChange() {
  selectionTick.value++;
  captureNoteSelection();
  updateAnnoFloat();
}

function updateAnnoFloat() {
  // 触发 hasSelection 重算（选区可能刚变化）
  selectionTick.value++;
  const sel = window.getSelection?.();
  const txt = sel?.toString()?.trim();
  if (!txt || !mdContainer.value || !mdContainer.value.contains(sel!.anchorNode)) {
    showAnnoFloat.value = false;
    return;
  }
  try {
    const range = sel!.getRangeAt(0);
    const rect = range.getBoundingClientRect();
    // 选区上方：x 对齐选区末尾，y 在选区上方 8px
    let x = rect.right;
    let y = rect.top - 8;
    // 超出视口右/上边缘时折回，保证按钮可见
    if (x > window.innerWidth - 90) x = rect.left - 8;
    if (y < 70) y = rect.bottom + 10; // 顶部 70px 为工具栏区域
    annoFloatPos.value = { x: Math.max(8, x), y: Math.max(70, y) };
    showAnnoFloat.value = true;
  } catch {
    showAnnoFloat.value = false;
  }
}

function onReaderMouseUp(e: MouseEvent) {
  // 点击批注划线等非选区操作不弹出
  if ((e.target as HTMLElement)?.closest?.('mark.note-ann')) return;
  // 稍作延迟，等待浏览器确定选区
  setTimeout(() => {
    captureNoteSelection();
    updateAnnoFloat();
  }, 20);
}

// ====== 气泡对话长按菜单 ======
// ⚠️ 模板与样式早就写好了，脚本里却一直缺这组状态与方法 —— 渲染时访问 bubbleSheet.visible
// 直接抛 TypeError，整个阅读器白屏（本页对所有人不可用）。这里补齐。
// 评论区实例引用：模板里 ref="commentSectionRef" 需要脚本里有同名 ref 才绑得上
const commentSectionRef = ref<{ setQuote?: (s: string) => void } | null>(null);
const bubbleSheet = reactive({ visible: false, speaker: '', text: '' });
let bubblePressTimer: number | undefined;
let bubblePressFrom: { x: number; y: number } | null = null;

function bubbleElFrom(t: EventTarget | null): HTMLElement | null {
  return ((t as HTMLElement | null)?.closest?.('.script-bubble') as HTMLElement | null) || null;
}

function openBubbleSheet(el: HTMLElement) {
  // 话本气泡结构：.sb-name 角色名 / .sb-text 台词 / .sb-emote 动作描写
  const speaker = el.querySelector('.sb-name')?.textContent?.trim() || '';
  const text = el.querySelector('.sb-text')?.textContent?.trim() || '';
  const emote = el.querySelector('.sb-emote')?.textContent?.trim() || '';
  if (!text && !emote) return;
  bubbleSheet.speaker = speaker;
  bubbleSheet.text = [text, emote].filter(Boolean).join(' ');
  bubbleSheet.visible = true;
  showAnnoFloat.value = false; // 与选区浮动按钮互斥
}

function onBubbleDown(e: PointerEvent) {
  const el = bubbleElFrom(e.target);
  if (!el) return;
  bubblePressFrom = { x: e.clientX, y: e.clientY };
  if (bubblePressTimer) window.clearTimeout(bubblePressTimer);
  // 长按 480ms 弹菜单；期间手指/鼠标移动超过 8px 视为滑动，取消
  bubblePressTimer = window.setTimeout(() => {
    bubblePressTimer = undefined;
    openBubbleSheet(el);
  }, 480);
}

function cancelBubblePress() {
  if (bubblePressTimer) {
    window.clearTimeout(bubblePressTimer);
    bubblePressTimer = undefined;
  }
  bubblePressFrom = null;
}

function onBubbleMove(e: PointerEvent) {
  if (!bubblePressFrom) return;
  if (Math.abs(e.clientX - bubblePressFrom.x) > 8 || Math.abs(e.clientY - bubblePressFrom.y) > 8) {
    cancelBubblePress();
  }
}

/** 桌面端：右键气泡也能唤出同一菜单（长按是移动端习惯） */
function onBubbleContextMenu(e: MouseEvent) {
  const el = bubbleElFrom(e.target);
  if (!el) return;
  e.preventDefault();
  cancelBubblePress();
  openBubbleSheet(el);
}

function closeBubbleSheet() {
  bubbleSheet.visible = false;
}

async function bubbleCopy() {
  const t = bubbleSheet.text;
  closeBubbleSheet();
  try {
    await navigator.clipboard.writeText(t);
    ElMessage.success('台词已复制');
  } catch {
    ElMessage.warning('复制失败，请手动选择');
  }
}

/** 引用评论：把台词填进下方评论区（CommentSection 暴露了 setQuote） */
function bubbleQuote() {
  const t = bubbleSheet.text;
  closeBubbleSheet();
  const cmp = commentSectionRef.value as { setQuote?: (s: string) => void } | null;
  if (cmp?.setQuote) {
    cmp.setQuote(t);
    ElMessage.success('已填入评论框');
  } else {
    ElMessage.info('已复制台词，可在评论区粘贴');
    navigator.clipboard?.writeText(t).catch(() => {});
  }
}

function bubbleBookmark() {
  closeBubbleSheet();
  toggleBookmark();
}

function onAnnoFloatClick() {
  showAnnoFloat.value = false;
  openAnnotationDialog();
}

// 点击页面其他区域时收起浮动按钮（正文容器外）
function onGlobalMouseDown() {
  showAnnoFloat.value = false;
}

function formatNoteTime(iso?: string) {
  if (!iso) return '';
  const d = new Date(iso);
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')} ${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}`;
}

// 加载本章我的书签/批注 + 公开批注，并注入高亮
async function loadNotes() {
  try {
    if (authStore.isLoggedIn) {
      const [mineRes, pubRes] = await Promise.all([
        readingApi.listMine({ novel_id: novelId.value, chapter_number: chapterNum.value }),
        readingApi.listPublic({ novel_id: novelId.value, chapter_number: chapterNum.value }),
      ]);
      const mine = mineRes.data.data || [];
      myBookmark.value = mine.find((n: ReadingNote) => n.type === 'bookmark') || null;
      myAnnotations.value = mine.filter((n: ReadingNote) => n.type === 'annotation');
      publicNotes.value = pubRes.data.data || [];
    } else {
      const pubRes = await readingApi.listPublic({ novel_id: novelId.value, chapter_number: chapterNum.value });
      publicNotes.value = pubRes.data.data || [];
      myBookmark.value = null;
      myAnnotations.value = [];
    }
  } catch {
    publicNotes.value = [];
    myAnnotations.value = [];
    myBookmark.value = null;
  }
  await nextTick();
  applyNoteHighlights();
}

// 在渲染后的正文中注入 <mark> 划线（每笔记标第一个匹配片段）
// 划线批注语义：选中某句子 → 生成下划线标记；公开批注对所有人可见，
// 点击划线可查看「批注内容 + 批注人 + 时间」（悬浮 title 也显示批注人）。
function applyNoteHighlights() {
  const root = mdContainer.value;
  if (!root) return;
  // 清除旧标记（还原文本）
  root.querySelectorAll('mark.note-ann').forEach((el) => {
    const parent = el.parentNode;
    if (parent) {
      parent.replaceChild(document.createTextNode(el.textContent || ''), el);
      parent.normalize();
    }
  });
  const anns = [...myAnnotations.value, ...publicNotes.value];
  // 同一段文字在本章可能出现多次（例如"他笑了"）：只取第一处会导致两条不同批注
  // 叠在同一个位置、后面那条把前面那条顶掉。这里按出现次序依次落位。
  const usedCount = new Map<string, number>();
  for (const n of anns) {
    const target = (n.selected_text || '').trim();
    if (!target) continue;
    const nth = usedCount.get(target) ?? 0;
    usedCount.set(target, nth + 1);

    const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
    let node: Text | null;
    let remain = nth; // 跳过前面 nth 处
    while ((node = walker.nextNode() as Text | null)) {
      let from = 0;
      let idx = -1;
      // 单个文本节点里也可能出现多次
      for (;;) {
        const found = node.textContent?.indexOf(target, from) ?? -1;
        if (found < 0) break;
        if (remain === 0) { idx = found; break; }
        remain -= 1;
        from = found + target.length;
      }
      if (idx < 0) continue;
      const range = document.createRange();
      range.setStart(node, idx);
      range.setEnd(node, idx + target.length);
      const mark = document.createElement('mark');
      mark.className = 'note-ann' + (n.user_id === authStore.user?.id ? ' note-mine' : ' note-public');
      mark.dataset.noteId = String(n.id);
      // 划线悬浮提示：公开批注显示批注人，私有批注标注"仅自己可见"
      const who = n.username || '匿名用户';
      mark.title = n.visibility === 'public'
        ? `✏️ ${who} 的公开批注（点击查看）`
        : `✏️ ${who} 的批注（仅自己可见）`;
      mark.textContent = target;
      try {
        range.deleteContents();
        range.insertNode(mark);
      } catch { /* 忽略单个失败 */ }
      break;
    }
  }
}

// 正文点击委托：点中批注高亮 → 打开详情
function onMdClick(e: MouseEvent) {
  const el = e.target as HTMLElement;
  const mark = el.closest?.('mark.note-ann') as HTMLElement | null;
  if (!mark) return;
  const id = Number(mark.dataset.noteId);
  const note = [...myAnnotations.value, ...publicNotes.value].find((n) => n.id === id);
  if (!note) return;
  detailNote.value = note;
  detailContent.value = note.content || '';
  detailPublic.value = note.visibility === 'public';
  showNoteDetail.value = true;
}

// 书签：已收藏则删除，未收藏则弹窗
function toggleBookmark() {
  if (myBookmark.value) {
    readingApi.remove(myBookmark.value.id).then(() => {
      myBookmark.value = null;
      ElMessage.success('已取消书签');
    }).catch(() => ElMessage.error('操作失败'));
    return;
  }
  bookmarkContent.value = '';
  bookmarkPublic.value = false;
  showBookmarkDialog.value = true;
}

async function saveBookmark() {
  savingNote.value = true;
  try {
    await readingApi.create({
      novel_id: novelId.value, chapter_number: chapterNum.value, type: 'bookmark',
      content: bookmarkContent.value, visibility: bookmarkPublic.value ? 'public' : 'private',
    });
    ElMessage.success('书签已保存');
    showBookmarkDialog.value = false;
    await loadNotes();
  } catch { ElMessage.error('保存失败'); }
  finally { savingNote.value = false; }
}

function openAnnotationDialog() {
  const sel = window.getSelection?.();
  let txt = sel?.toString()?.trim() || '';
  let inMd = !!txt && !!mdContainer.value?.contains(sel!.anchorNode);
  // 缓存兜底：点击工具条按钮时若 selection 被清空，用最近一次有效选区
  if ((!txt || !inMd) && lastNoteSelection.value) {
    txt = lastNoteSelection.value.text;
    inMd = true;
  }
  if (!txt || !inMd) {
    ElMessage.warning('请先在正文中选中文字，再点「批注」');
    return;
  }
  annotationSelection.value = txt;
  annotationContent.value = '';
  annotationPublic.value = false;
  showAnnotationDialog.value = true;
}

async function saveAnnotation() {
  if (!annotationContent.value.trim()) { ElMessage.warning('请填写批注内容'); return; }
  savingNote.value = true;
  try {
    await readingApi.create({
      novel_id: novelId.value, chapter_number: chapterNum.value, type: 'annotation',
      content: annotationContent.value, selected_text: annotationSelection.value,
      visibility: annotationPublic.value ? 'public' : 'private',
    });
    ElMessage.success('批注已保存');
    showAnnotationDialog.value = false;
    await loadNotes();
  } catch { ElMessage.error('保存失败'); }
  finally { savingNote.value = false; }
}

async function updateDetailNote() {
  if (!detailNote.value) return;
  savingNote.value = true;
  try {
    await readingApi.update(detailNote.value.id, {
      content: detailContent.value,
      visibility: detailPublic.value ? 'public' : 'private',
    });
    ElMessage.success('已更新');
    showNoteDetail.value = false;
    await loadNotes();
  } catch { ElMessage.error('更新失败'); }
  finally { savingNote.value = false; }
}

async function deleteDetailNote() {
  if (!detailNote.value) return;
  try {
    await readingApi.remove(detailNote.value.id);
    ElMessage.success('已删除');
    showNoteDetail.value = false;
    await loadNotes();
  } catch { ElMessage.error('删除失败'); }
}

onMounted(() => {
  // 🔀 旧URL格式重定向：/novel/:id → 先获取作者再跳转
  if (!route.params.authorId) {
    novelApi.getNovel(novelId.value).then(res => {
      const aid = res.data?.data?.author_id;
      if (aid) router.replace(`/author/${aid}/novel/${novelId.value}/read/${chapterNum.value}`);
    }).catch(() => {});
  }
  loadChapter();
  // 选区浮动批注按钮：正文 mouseup 检测选区，document mousedown 收起；
  // selectionchange 兜底键盘/辅助技术选区，并触发 hasSelection 重算
  document.addEventListener('mouseup', onReaderMouseUp);
  document.addEventListener('mousedown', onGlobalMouseDown);
  document.addEventListener('selectionchange', onSelectionChange);
  // 阅读进度条
  updateProgress();
  window.addEventListener('scroll', updateProgress, { passive: true });
  window.addEventListener('resize', updateProgress);
});

onBeforeUnmount(() => {
  stopTTS();
  document.removeEventListener('mouseup', onReaderMouseUp);
  document.removeEventListener('mousedown', onGlobalMouseDown);
  document.removeEventListener('selectionchange', onSelectionChange);
  window.removeEventListener('scroll', updateProgress);
  window.removeEventListener('resize', updateProgress);
});
</script>