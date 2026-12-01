<template>
  <div class="blog-editor">
    <!-- 顶部工具栏：三列布局，全部垂直居中 -->
    <div class="be-toolbar">
      <div class="be-toolbar-left">
        <el-button text @click="$router.push('/author')">
          <el-icon><ArrowLeft /></el-icon><span class="be-btn-text">返回工作台</span>
        </el-button>
        <el-button text @click="openAiWrite">
          <el-icon><MagicStick /></el-icon><span class="be-btn-text">AI 写作</span>
        </el-button>
      </div>
      <div class="be-toolbar-center">
        <span class="be-page-title">{{ editingId ? '编辑博客' : '写博客' }}</span>
        <el-radio-group v-model="editorMode" size="small" @change="onModeChange">
          <el-radio-button value="md">Markdown</el-radio-button>
          <el-radio-button value="richtext">富文本</el-radio-button>
        </el-radio-group>
      </div>
      <div class="be-toolbar-right">
        <span v-if="lastSaved" class="be-saved-time">已保存 {{ lastSaved }}</span>
        <el-button :loading="batchImporting" @click="showBatchDialog = true" title="批量导入多个文件为多篇博客">
          <el-icon><UploadFilled /></el-icon><span class="desktop-only"> 批量导入</span>
        </el-button>
        <el-button type="primary" :loading="saving" @click="saveBlog">
          {{ editingId ? '更新博客' : '发布博客' }}
        </el-button>
      </div>
    </div>

    <!-- 站内内容引用选择器（16.2：博客正文引用其他小说/博客/论坛帖，相对路径可跳转） -->
    <ContentRefPicker v-model:visible="showRefPicker" @confirm="insertRefLink" />

    <!-- 编辑器内插入投票：创建后把 [[poll:ID]] 写进光标位置，正文排版内直接显示 -->
    <PollEditor
      v-if="editingId"
      v-model="pollInsertDrawer"
      target-kind="blog"
      :target-id="editingId"
      @created="onPollInserted"
    />

    <!-- AI 写作：浮动可拖拽层，流式直接写入编辑器（ESC 不关闭，仅 X/取消可关） -->
    <AiWriteLayer
      v-model:visible="showAiWrite"
      scene="blog"
      :context-text="aiContextText"
      :selection-text="aiSelectionText"
      @stream-begin="onAiWriteBegin"
      @stream-chunk="onAiWriteChunk"
      @stream-end="onAiWriteEnd"
      @insert-text="onAiWriteInsertText"
    />

    <!-- 批量导入对话框（CSDN 式：可指定导入到哪个专栏） -->
    <el-dialog v-model="showBatchDialog" title="批量导入博客" width="560px" destroy-on-close>
      <el-form label-width="80px">
        <el-form-item label="选择文件">
          <el-upload
            ref="batchUploadRef"
            :auto-upload="false"
            multiple
            :on-change="onBatchFileChange"
            accept=".md,.txt,.docx,.doc"
            drag
          >
            <el-icon class="el-icon--upload"><UploadFilled /></el-icon>
            <div class="el-upload__text">将多个 Word / Markdown / 文本文件拖到此处</div>
            <template #tip>
              <div class="el-upload__tip">每个文件会变成一篇独立博客，标题直接用文件名（去掉后缀）</div>
            </template>
          </el-upload>
        </el-form-item>
        <el-form-item label="导入到分类">
          <el-select v-model="batchCategoryId" placeholder="不选=导入后未分类" clearable style="width: 100%">
            <el-option v-for="c in myCatOptions" :key="c.id" :label="c.label" :value="c.id" />
          </el-select>
          <div class="el-upload__tip">选择后导入的博客将自动归入该分类（个人专栏）</div>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="showBatchDialog = false">取消</el-button>
        <el-button type="primary" :loading="batchImporting" :disabled="batchFiles.length === 0" @click="doBatchImport">
          批量创建（{{ batchFiles.length }} 篇）
        </el-button>
      </template>
    </el-dialog>

    <!-- 标题区：仿 CSDN——编辑区只留标题与正文，其余设置全部收进右侧「发布设置」 -->
    <div class="be-header">
      <el-input v-model="blogTitle" placeholder="请输入文章标题" size="large" class="be-title-input" />
      <div class="be-header-actions">
        <el-button :icon="Setting" @click="metaDrawer = true">
          发布设置
          <span v-if="metaCount > 0" class="be-meta-count">{{ metaCount }}</span>
        </el-button>
        <div class="be-media-btns">
          <el-button size="small" @click="openMedia('video')">🎬 视频</el-button>
          <el-button size="small" @click="openMedia('audio')">🎵 音频</el-button>
        </div>
      </div>
      <div v-if="metaSummary" class="be-meta-summary">{{ metaSummary }}</div>
    </div>

    <!-- 发布设置：摘要 / 标签 / 话题 / 分类 / 置顶 / 阅读权限 / 评论区 / 封面 / 投票 -->
    <!-- 原为侧边抽屉，用户反馈发布设置应居中显示；同时加宽避免表单挤压 -->
    <el-dialog v-model="metaDrawer" title="发布设置" width="680px" class="be-meta-dialog" append-to-body
      :close-on-click-modal="false">
      <div class="be-meta">
        <div class="be-meta-field">
          <div class="be-meta-label">摘要<span class="be-meta-sub">选填。会出现在列表卡片与分享预览里</span></div>
          <el-input
            v-model="blogSummary"
            type="textarea"
            :rows="3"
            maxlength="200"
            show-word-limit
            placeholder="一句话说清这篇文章讲什么"
          />
        </div>

        <div class="be-meta-field">
          <div class="be-meta-label">标签<span class="be-meta-sub">帮读者按兴趣找到这篇文章</span></div>
          <el-select
            v-model="blogTags"
            multiple
            filterable
            allow-create
            default-first-option
            placeholder="输入后回车创建"
            style="width: 100%"
          />
        </div>

        <div class="be-meta-field">
          <div class="be-meta-label">话题<span class="be-meta-sub">参与站内讨论聚合，可多选</span></div>
          <el-select
            v-model="blogTopics"
            multiple
            filterable
            allow-create
            default-first-option
            placeholder="选择已有话题，或输入新建"
            style="width: 100%"
          >
            <el-option v-for="t in topicOptions" :key="t.name" :label="`# ${t.name}`" :value="t.name" />
          </el-select>
        </div>

        <div class="be-meta-field">
          <div class="be-meta-label">分类<span class="be-meta-sub">归到你自己的专栏下</span></div>
          <el-select v-model="blogCategoryId" placeholder="不选则未分类" clearable style="width: 100%">
            <el-option v-for="c in myCatOptions" :key="c.id" :label="c.label" :value="c.id" />
          </el-select>
        </div>

        <div class="be-meta-field is-inline">
          <div>
            <div class="be-meta-label">置顶</div>
            <div class="be-meta-sub">置顶后会排在你的专栏最前面</div>
          </div>
          <el-switch v-model="blogPinned" />
        </div>

        <div class="be-meta-field">
          <div class="be-meta-label">阅读权限<span class="be-meta-sub">决定谁能看全文</span></div>
          <ReadPermissionPicker v-model="readPermission" v-model:price="paidPrice" :disabled="saving" />
        </div>

        <div class="be-meta-field is-inline">
          <div>
            <div class="be-meta-label">评论区</div>
            <div class="be-meta-sub">{{ blogCommentsEnabled ? '读者可以在文末留言' : '文末留言已关闭' }}</div>
          </div>
          <el-switch v-model="blogCommentsEnabled" />
        </div>

        <div class="be-meta-field">
          <div class="be-meta-label">封面图<span class="be-meta-sub">不传则用正文首图</span></div>
          <div class="be-cover">
            <img v-if="blogCover" :src="blogCover" class="be-cover-img" alt="封面预览" />
            <el-upload class="be-cover-upload" :show-file-list="false" :before-upload="beforeUploadCover" accept="image/*">
              <el-button size="small">{{ blogCover ? '更换封面' : '上传封面' }}</el-button>
            </el-upload>
            <el-button v-if="blogCover" size="small" text type="danger" @click="blogCover = ''">移除</el-button>
          </div>
        </div>

        <div class="be-meta-field">
          <div class="be-meta-label">议题投票<span class="be-meta-sub">让读者就文中的问题表态</span></div>
          <div v-if="editingId">
            <el-button size="small" @click="pollDrawer = true">🗳️ {{ pollCount > 0 ? `已有 ${pollCount} 个投票，继续添加` : '发起一个投票' }}</el-button>
            <div class="be-meta-sub" style="margin-top: 6px">发布后读者可在文末投票，你可随时终止</div>
          </div>
          <div v-else class="be-meta-sub">
            投票需要挂在这篇文章上，请先点右上角「保存」存一次草稿，再回到这里发起。
          </div>
          <PollEditor
            v-if="editingId"
            v-model="pollDrawer"
            target-kind="blog"
            :target-id="editingId"
            @created="onPollCreated"
          />
        </div>
      </div>
      <template #footer>
        <el-button @click="metaDrawer = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="saveBlog">
          {{ editingId ? '更新博客' : '发布博客' }}
        </el-button>
      </template>
    </el-dialog>

    <!-- 插入视频/音频弹窗（上传或粘贴 URL，仿 CSDN） -->
    <el-dialog v-model="mediaDialog" :title="mediaType === 'video' ? '🎬 插入视频' : '🎵 插入音频'" width="480px">
      <el-upload
        :auto-upload="false"
        :show-file-list="false"
        accept="video/*,audio/*"
        drag
        :on-change="onMediaFileChange"
      >
        <el-icon class="el-icon--upload"><UploadFilled /></el-icon>
        <div class="el-upload__text">点击或拖拽上传{{ mediaType === 'video' ? '视频' : '音频' }}文件（≤50MB）</div>
      </el-upload>
      <div class="media-or">—— 或粘贴外部链接 ——</div>
      <el-input v-model="mediaUrl" :placeholder="mediaType === 'video' ? 'https://example.com/video.mp4' : 'https://example.com/audio.mp3'" />
      <template #footer>
        <el-button @click="mediaDialog = false">取消</el-button>
        <el-button type="primary" :loading="mediaUploading" @click="insertMedia">插入到正文</el-button>
      </template>
    </el-dialog>

    <!-- 底部插入工具条：所有「往正文里放内容」的入口统一在底部，顶部只留导航与发布 -->
    <div class="be-insert-bar">
      <span class="be-insert-label">插入内容</span>
      <el-button text size="small" :icon="Link" @click="showRefPicker = true">站内链接</el-button>
      <el-button text size="small" @click="openPollInsert">🗳️ 投票</el-button>
      <el-button text size="small" @click="openMedia('video')">🎬 视频</el-button>
      <el-button text size="small" @click="openMedia('audio')">🎵 音频</el-button>
      <span class="be-insert-hint">点击后插入到正文光标处，可插入多个投票</span>
    </div>

    <!-- 编辑器 -->
    <div class="be-editor">
      <div v-show="editorMode === 'md'" class="be-md-wrapper">
        <div ref="cherryContainer" class="be-cherry-container"></div>
      </div>
      <div v-show="editorMode === 'richtext'" class="be-richtext-editor">
        <RichTextEditor v-model="richTextContent" placeholder="开始写作..." @save="saveBlog" />
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted, onBeforeUnmount, nextTick } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { blogApi, uploadApi } from '@/api/social';
import { ElMessage, ElMessageBox } from 'element-plus';
import { ArrowLeft, MagicStick, UploadFilled, Link, Setting } from '@element-plus/icons-vue';
import RichTextEditor from '@/components/editor/RichTextEditor.vue';
import ContentRefPicker from '@/components/frame/ContentRefPicker.vue';
// engineConfig 已内置 physicsKatex（含 mhchem + physics 物理宏包）
import { renderMarkdown, editorEngineConfig } from '@/markdown/renderer';
import AiWriteLayer from '@/components/ai/floating/AiWriteLayer.vue';
import ReadPermissionPicker from '@/components/readperm/ReadPermissionPicker.vue';
import PollEditor from '@/components/poll/PollEditor.vue';
import { pollApi } from '@/api/poll';
import { beginStream, writeStreamChunk, endStream, insertAtCursor, readEditorSelection, type StreamSession, type StreamTarget } from '@/utils/editorStream';
import { guardLeak } from '@/composables/useLeakGuard';
import { htmlToMarkdown } from '@/utils/turndown';

const route = useRoute();
const router = useRouter();

// ====== 批量导入 ======
const showBatchDialog = ref(false);
const batchImporting = ref(false);
const batchUploadRef = ref();
const batchFiles = ref<File[]>([]);
const batchCategoryId = ref<number | undefined>(undefined);

function onBatchFileChange(file: any) {
  if (file.raw) batchFiles.value.push(file.raw);
}

async function doBatchImport() {
  if (batchFiles.value.length === 0) { ElMessage.warning('请选择文件'); return; }
  batchImporting.value = true;
  try {
    const res = await blogApi.importBatch(batchFiles.value, batchCategoryId.value);
    if (res.data.code === 0) {
      const d = res.data.data;
      ElMessage.success(d.message || `成功导入 ${d.count} 篇博客`);
      showBatchDialog.value = false;
      batchFiles.value = [];
      batchCategoryId.value = undefined;
      batchUploadRef.value?.clearFiles();
      // 回到作者工作台，可看到新博客列表
      setTimeout(() => router.push('/author'), 600);
    } else {
      ElMessage.error(res.data.message || '批量导入失败');
    }
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '批量导入失败');
  } finally {
    batchImporting.value = false;
  }
}

const editingId = ref(Number(route.params.id) || 0);

const blogTitle = ref('');
const blogSummary = ref('');
const blogPinned = ref(false);
// 评论区开关：默认开启，作者可关闭本文评论区
const blogCommentsEnabled = ref(true);
// 封面图（头图）：仅允许站内上传路径
const blogCover = ref('');
// #65 作品级阅读权限
const readPermission = ref('public');
const paidPrice = ref(0);
const blogCategoryId = ref<number | undefined>(undefined); // 提交用的分类（个人专栏，一级/二级/三级均可）
const blogTags = ref<string[]>([]); // 博客标签（#tag）
const blogTopics = ref<string[]>([]); // 博客话题（#话题）
const topicOptions = ref<{ name: string }[]>([]);
const myCats = ref<any[]>([]); // 我的分类（个人专栏，含待审核）
const blogContent = ref('');
const richTextContent = ref('');
const editorMode = ref<'md' | 'richtext'>('md');
const saving = ref(false);
const lastSaved = ref('');

// ====== 发布设置抽屉（摘要/标签/话题/分类/置顶/权限/评论/封面/投票）======
const metaDrawer = ref(false);
const pollDrawer = ref(false);
const pollInsertDrawer = ref(false);
const pollCount = ref(0);

// metaCount 只统计「真正填了东西」的项，用来在按钮上提示「还有几项设置」。
// 注意不要把摘要的空串算进去，否则新文章一打开就显示角标，反而误导。
const metaCount = computed(() => {
  let n = 0;
  if (blogSummary.value.trim()) n++;
  if (blogTags.value.length) n++;
  if (blogTopics.value.length) n++;
  if (blogCategoryId.value) n++;
  if (blogPinned.value) n++;
  if (readPermission.value && readPermission.value !== 'public') n++;
  if (!blogCommentsEnabled.value) n++;
  if (blogCover.value) n++;
  if (pollCount.value > 0) n++;
  return n;
});

// metaSummary 是标题下面那行一眼可见的摘要：有摘要显示摘要，没有就提示去哪儿设。
const metaSummary = computed(() => {
  const parts: string[] = [];
  if (blogSummary.value.trim()) parts.push(blogSummary.value.trim());
  if (blogTags.value.length) parts.push(blogTags.value.map((t) => `#${t}`).join(' '));
  if (blogCategoryId.value) {
    const c = myCatOptions.value.find((x) => x.id === blogCategoryId.value);
    if (c) parts.push(`分类：${c.label}`);
  }
  if (blogPinned.value) parts.push('置顶');
  if (readPermission.value && readPermission.value !== 'public') parts.push('限权限阅读');
  if (!blogCommentsEnabled.value) parts.push('评论已关');
  return parts.join(' · ');
});

function onPollCreated() {
  pollCount.value++;
  ElMessage.success('投票已发起');
}

// 从工具栏「插入投票」进入：必须先存一次草稿拿到博客 ID 才能挂投票
function openPollInsert() {
  if (!editingId.value) {
    ElMessageBox.confirm(
      '投票需要挂在这篇博客上，请先保存一次草稿。是否现在保存并继续？',
      '先保存草稿',
      { type: 'info', confirmButtonText: '保存并继续', cancelButtonText: '取消' },
    ).then(async () => {
      await saveBlog();
      if (editingId.value) pollInsertDrawer.value = true;
    }).catch(() => {});
    return;
  }
  pollInsertDrawer.value = true;
}

// 投票创建成功后，在光标处插入占位符；详情页按占位符位置渲染投票卡
function onPollInserted(id: number) {
  pollCount.value++;
  const placeholder = `\n\n[[poll:${id}]]\n\n`;
  // 投票是用户自己插入的结构块，不是 AI 生成内容，不能置 aiUsed 标识（176 号令）
  if (editorMode.value === 'md' && cherryInstance) {
    if (!insertAtCursor(cherryInstance, placeholder)) blogContent.value += placeholder;
  } else {
    // 富文本模式：占位符用 <p> 包住，保存时 htmlToMarkdown 会保留为独立段落
    richTextContent.value += `<p>[[poll:${id}]]</p>`;
  }
  ElMessage.success('投票已插入正文光标处');
}

async function loadPollCount() {
  if (!editingId.value) {
    pollCount.value = 0;
    return;
  }
  try {
    const r = await pollApi.list('blog', editingId.value);
    pollCount.value = (r.data?.data || []).length;
  } catch {
    pollCount.value = 0;
  }
}

// 我的分类平铺选项（带缩进/待审核标注）
const myCatOptions = computed(() =>
  (myCats.value || []).map((c: any) => ({
    id: c.id,
    label: (c.full_name || c.name) + (c.status === 'pending' ? '（待审核）' : ''),
  })),
);

async function loadCategories() {
  try {
    // 个人专栏：只加载自己创建的分类（含待审核/已拒绝状态）
    const res = await blogApi.getManageCategories();
    if (res.data.code === 0) {
      myCats.value = res.data.data?.mine || [];
    }
    // 已有话题（供选择）
    const t = await blogApi.getTopics();
    if (t.data.code === 0) topicOptions.value = t.data.data || [];
  } catch { /* ignore */ }
}

const cherryContainer = ref<HTMLDivElement | null>(null);
let cherryInstance: any = null;
let cherryReady = false;

async function getContentToSave(): Promise<string> {
  if (editorMode.value === 'richtext' && richTextContent.value.trim()) return await htmlToMarkdown(richTextContent.value);
  if (editorMode.value === 'md' && cherryInstance) return cherryInstance.getValue() || blogContent.value;
  return blogContent.value;
}

const editorHeight = computed(() => window.innerHeight - 260);

async function initCherryEditor() {
  if (!cherryContainer.value) return;
  const Cherry = (await import('cherry-markdown')).default;
  cherryInstance = new Cherry({
    el: cherryContainer.value,
    value: blogContent.value,
    editor: { defaultModel: 'edit&preview', height: `${editorHeight.value}px` },
    toolbars: {
      toolbar: ['undo', 'redo', '|', 'bold', 'italic', 'strikethrough', 'underline', '|',
        'header', '|', 'ul', 'ol', 'checklist', 'quote', 'code', '|',
        'table', '|', 'formula', 'graph', '|', 'image', 'link', '|',
        'hr', '|', 'toc', 'switchModel', 'fullScreen'],
      toolbarRight: ['togglePreview'],
    },
    ...editorEngineConfig,
    // CSDN 式图片上传：走统一 /api/upload
    imageUpload: async (file: File, callback: (url: string) => void) => {
      try {
        const res = await uploadApi.upload(file);
        const url = res.data.data?.url;
        callback(url || '');
        if (!url) ElMessage.error('图片上传失败');
      } catch (e: any) {
        ElMessage.error(e?.response?.data?.message || '图片上传失败');
        callback('');
      }
    },
    callback: { afterChange: (text: string) => { blogContent.value = text; } },
  });
  cherryReady = true;
}

// ===== 插入音视频（CSDN 式：上传文件或粘贴 URL）=====
const mediaDialog = ref(false);
const mediaType = ref<'video' | 'audio'>('video');
const mediaUrl = ref('');
const mediaFile = ref<File | null>(null);
const mediaUploading = ref(false);

function openMedia(type: 'video' | 'audio') {
  mediaType.value = type;
  mediaUrl.value = '';
  mediaFile.value = null;
  mediaDialog.value = true;
}

function onMediaFileChange(file: any) {
  if (file.raw) mediaFile.value = file.raw;
}

// ===== 编辑器内 AI 辅助（浮动层，流式写入） =====
const showAiWrite = ref(false);
const aiSelectionText = ref('');
const aiStreamSess = ref<StreamSession | null>(null);
const aiContextText = ref('');
// 打开前：预填全文上下文 + 当前选区
async function openAiWrite() {
  aiSelectionText.value = currentSelectionText();
  try {
    const raw = editorMode.value === 'richtext'
      ? richTextContent.value.replace(/<[^>]+>/g, ' ').replace(/\s+/g, ' ').trim()
      : await getContentToSave();
    aiContextText.value = (raw || '').slice(-4000);
  } catch {
    aiContextText.value = '';
  }
  showAiWrite.value = true;
}

// 取当前编辑器选区（无选区返回空串）
function currentSelectionText(): string {
  return readEditorSelection(cherryInstance);
}

// ── AI 写作流式写入编辑器 ──
function onAiWriteBegin(target: StreamTarget) {
  aiStreamSess.value = beginStream(cherryInstance, editorMode.value, target);
  aiUsed.value = true;
}
function onAiWriteChunk(chunk: string) {
  const sess = aiStreamSess.value;
  if (!sess || sess.rich) {
    if (editorMode.value === 'richtext') richTextContent.value += chunk;
    else blogContent.value += chunk;
    return;
  }
  writeStreamChunk(sess, chunk);
}
function onAiWriteEnd(payload: { content: string; model: string }) {
  aiModelName.value = payload.model;
  if (aiStreamSess.value) endStream(aiStreamSess.value);
  aiStreamSess.value = null;
}

// AI 生成标识（176 号令）：用过 AI 且回填正文后置位，保存时提交
const aiUsed = ref(false);
const aiModelName = ref('');

// 外部 AI 小窗结果回填：复用统一的插入封装，标记为外部 AI
function onAiWriteInsertText(text: string) {
  if (text) insertIntoEditor(text, { model: '外部 AI' });
}

function insertIntoEditor(text: string, meta?: { model?: string }) {
  aiUsed.value = true;
  if (meta?.model) aiModelName.value = meta.model;
  if (editorMode.value === 'md' && cherryInstance) {
    // Cherry 编辑器光标处插入（CM6 适配器优先，退回 Cherry insert API）
    if (!insertAtCursor(cherryInstance, text)) {
      blogContent.value += '\n\n' + text;
    }
  } else {
    richTextContent.value += (richTextContent.value ? '<p></p>' : '') + text;
  }
}

// ===== 站内内容引用（16.2）：正文引用其他小说/博客/论坛帖，相对路径可跳转 =====
const showRefPicker = ref(false);

function insertRefLink(link: string, ref: { type: string; id: number; title: string }) {
  insertIntoEditor(`[${ref.title || link}](${link})`);
  ElMessage.success('已插入引用');
}

async function insertMedia() {
  let url = mediaUrl.value.trim();
  if (!url && mediaFile.value) {
    mediaUploading.value = true;
    try {
      const res = await uploadApi.upload(mediaFile.value);
      url = res.data.data?.url || '';
      if (!url) ElMessage.error('上传失败');
    } catch (e: any) {
      ElMessage.error(e?.response?.data?.message || '上传失败');
      return;
    } finally { mediaUploading.value = false; }
  }
  if (!url) { ElMessage.warning('请先上传文件或粘贴链接'); return; }
  const html = mediaType.value === 'video'
    ? `<video src="${url}" controls preload="metadata" style="max-width:100%"></video>`
    : `<audio src="${url}" controls preload="metadata"></audio>`;
  insertIntoEditor(html);
  mediaDialog.value = false;
  mediaUrl.value = '';
  mediaFile.value = null;
  ElMessage.success('已插入' + (mediaType.value === 'video' ? '视频' : '音频'));
}

function destroyCherryEditor() {
  if (cherryInstance) { try { cherryInstance.destroy?.(); } catch {}; cherryInstance = null; }
  cherryReady = false;
}

async function onModeChange(mode: string) {
  if (mode === 'richtext') {
    const md = cherryInstance ? (cherryInstance.getValue() || '') : blogContent.value;
    richTextContent.value = renderMarkdown(md);
  } else if (mode === 'md') {
    if (richTextContent.value.trim()) {
      const md = await htmlToMarkdown(richTextContent.value);
      blogContent.value = md;
      if (cherryInstance) cherryInstance.setValue(md);
    }
    if (!cherryReady) nextTick(() => initCherryEditor());
  }
}

async function loadBlog() {
  if (!editingId.value) return;
  try {
    const res = await blogApi.getBlog(editingId.value);
    if (res.data.code === 0) {
      const b = res.data.data;
      blogTitle.value = b.title || '';
      blogContent.value = b.content || '';
      blogSummary.value = b.summary || '';
      blogPinned.value = b.is_pinned || false;
      blogCommentsEnabled.value = b.comments_enabled !== false;
      blogCover.value = b.cover_url || '';
      blogCategoryId.value = b.category_id || undefined;
      blogTags.value = (b.tags || []).map((t: any) => t.name);
      blogTopics.value = (b.topics || []).map((t: any) => t.name);
      readPermission.value = b.read_permission || 'public';
      paidPrice.value = b.paid_price || 0;
      // 分类树可能尚未加载完成：重新拉一次（个人专栏）
      await loadCategories();
      if (editorMode.value === 'md') {
        if (cherryInstance) cherryInstance.setValue(b.content || '');
      } else {
        richTextContent.value = renderMarkdown(b.content || '');
      }
    }
  } catch { ElMessage.error('加载博客失败'); router.push('/author'); }
}

// 封面上传：走通用 /upload，服务端解码重编码防图片马；仅收站内 /uploads/images/ 路径
async function beforeUploadCover(file: File): Promise<boolean> {
  try {
    const res = await uploadApi.upload(file);
    const url = res?.data?.data?.url || '';
    if (!url) { ElMessage.error('封面上传失败'); return false; }
    blogCover.value = url;
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '封面上传失败');
  }
  return false; // 阻止 el-upload 自动上传（我们自行调用 uploadApi）
}

async function saveBlog() {
  if (!blogTitle.value.trim()) { ElMessage.warning('请输入标题'); return; }
  const content = await getContentToSave();
  if (!content.trim()) { ElMessage.warning('请输入内容'); return; }
  // 个人信息泄漏提示（本地检测，高危需确认；后端只收命中类型计数）
  if (!(await guardLeak(content, '博客正文'))) return;
  saving.value = true;
  try {
    const payload = {
      title: blogTitle.value,
      content,
      summary: blogSummary.value,
      is_pinned: blogPinned.value,
      category_id: blogCategoryId.value,
      tags: blogTags.value,
      topics: blogTopics.value,
      ai_assisted: aiUsed.value || undefined,
      ai_model: aiUsed.value ? aiModelName.value : undefined,
      read_permission: readPermission.value,
      paid_price: paidPrice.value,
      comments_enabled: blogCommentsEnabled.value,
      cover_url: blogCover.value,
    };
    if (editingId.value) {
      await blogApi.update(editingId.value, payload);
    } else {
      const res = await blogApi.create(payload);
      editingId.value = res.data.data.id;
      router.replace(`/author/blog/edit/${editingId.value}`);
    }
    const now = new Date();
    lastSaved.value = `${now.getHours().toString().padStart(2,'0')}:${now.getMinutes().toString().padStart(2,'0')}:${now.getSeconds().toString().padStart(2,'0')}`;
    ElMessage.success('已保存');
  } catch (e: any) { ElMessage.error(e?.response?.data?.message || '保存失败'); }
  finally { saving.value = false; }
}

function onKeyDown(e: KeyboardEvent) {
  if ((e.ctrlKey || e.metaKey) && e.key === 's') { e.preventDefault(); saveBlog(); }
}

onMounted(() => {
  window.addEventListener('keydown', onKeyDown);
  loadCategories();
  loadBlog().then(() => loadPollCount());
  if (editorMode.value === 'md') nextTick(() => initCherryEditor());
});

onBeforeUnmount(() => {
  window.removeEventListener('keydown', onKeyDown);
  destroyCherryEditor();
});
</script>

<style scoped>
.blog-editor { display: flex; flex-direction: column; height: 100vh; background: var(--bg-color); }

/* 底部插入工具条：内容输入类控件统一在编辑器下方 */
.be-insert-bar {
  display: flex; align-items: center; gap: 6px; flex-wrap: wrap;
  padding: 6px 16px; border-top: 1px solid var(--border-color);
  background: var(--bg-card, #fff); flex-shrink: 0;
}
.be-insert-label { font-size: 0.78rem; color: var(--text-muted); margin-right: 4px; }
.be-insert-hint { font-size: 0.75rem; color: var(--text-muted); margin-left: auto; }

/* 顶部工具栏 */
.be-toolbar {
  display: flex; align-items: center; justify-content: space-between;
  height: 52px; padding: 0 16px;
  background: #fff; border-bottom: 1px solid var(--border-color);
  flex-shrink: 0; z-index: 10;
}
[data-theme="dark"] .be-toolbar { background: #1e293b; border-bottom-color: #334155; }

.be-toolbar-left, .be-toolbar-right { flex: 1; display: flex; align-items: center; }
.be-toolbar-right { justify-content: flex-end; gap: 12px; }
.be-toolbar-center {
  display: flex; align-items: center; gap: 16px;
}
.be-page-title { font-weight: 600; font-size: 0.95rem; color: var(--text-primary); white-space: nowrap; }
.be-saved-time { font-size: 0.8rem; color: #999; }

/* 标题区 */
.be-header {
  padding: 16px 16px 0;
  flex-shrink: 0;
}
.be-title-input { --el-input-focus-border-color: var(--primary-color); }

/* 标题行右侧：发布设置 + 媒体插入 */
.be-header-actions {
  display: flex;
  align-items: center;
  gap: 10px;
  margin-top: 10px;
  flex-wrap: wrap;
}
.be-meta-count {
  display: inline-block;
  min-width: 18px;
  height: 18px;
  line-height: 18px;
  margin-left: 6px;
  padding: 0 5px;
  border-radius: 9px;
  background: var(--primary-color);
  color: #fff;
  font-size: 11px;
  text-align: center;
}
/* 标题下方一眼可见的信息条（摘要 / 标签 / 分类 / 置顶…） */
.be-meta-summary {
  margin-top: 8px;
  font-size: 12px;
  line-height: 1.6;
  color: var(--text-light);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

/* 发布设置抽屉内部 */
.be-meta { display: flex; flex-direction: column; gap: 20px; }
.be-meta-field { display: flex; flex-direction: column; gap: 8px; }
.be-meta-field.is-inline {
  flex-direction: row;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
}
.be-meta-label {
  font-size: 13px;
  font-weight: 600;
  color: var(--text-color);
}
.be-meta-sub {
  display: block;
  margin-top: 2px;
  font-size: 12px;
  font-weight: 400;
  line-height: 1.5;
  color: var(--text-muted);
}
/* 发布设置居中弹窗：内容多时弹窗内部滚动，不要撑破视口 */
:global(.be-meta-dialog) .el-dialog__body { max-height: 70vh; overflow-y: auto; padding-right: 18px; }
@media (max-width: 767px) {
  :global(.be-meta-dialog) { width: 92% !important; }
}
.be-header-row { display: flex; align-items: center; gap: 12px; margin-top: 8px; flex-wrap: wrap; }
.be-summary-input { flex: 1; min-width: 200px; }
.be-tags-select { width: 200px; flex-shrink: 0; }
.be-topics-select { width: 200px; flex-shrink: 0; }
.be-cat-select { width: 200px; flex-shrink: 0; }
.be-media-btns { display: flex; gap: 6px; flex-shrink: 0; }
.be-pinned { display: flex; align-items: center; gap: 6px; flex-shrink: 0; }
.be-pinned-label { font-size: 0.8rem; color: #999; white-space: nowrap; }
.be-perm-row { display: flex; align-items: flex-start; gap: 14px; margin: 10px 0 4px; padding: 10px 12px; border-radius: 8px; background: var(--bg-page, #f7f8fa); }
.be-perm-label { flex-shrink: 0; padding-top: 5px; font-size: 0.84rem; color: var(--text-light, #888); }
.media-or { text-align: center; color: #999; font-size: 0.85rem; margin: 14px 0 8px; }

/* 编辑器区域 */
.be-editor { flex: 1; overflow: hidden; padding: 0 16px 16px; display: flex; }
.be-md-wrapper { flex: 1; overflow: hidden; display: flex; }
.be-cherry-container { flex: 1; overflow: hidden; }
.be-richtext-editor { flex: 1; overflow: auto; }

/* ====== 移动端博客编辑器适配 ====== */
@media (max-width: 768px) {
  .be-toolbar {
    height: auto;
    min-height: 52px;
    padding: 6px 10px;
    flex-wrap: wrap;
    gap: 6px;
  }
  .be-page-title,
  .be-saved-time {
    display: none;
  }
  /* 三列改两行：左/右各占一行，模式切换独占一行居中 */
  .be-toolbar-left {
    order: 1;
    flex: 1 1 auto;
  }
  .be-toolbar-right {
    order: 2;
    flex: 1 1 auto;
    flex-wrap: wrap;
    row-gap: 2px;
  }
  .be-toolbar-center {
    order: 3;
    flex: 1 0 100%;
    justify-content: center;
  }
  /* 左侧按钮只留图标 */
  .be-btn-text {
    display: none;
  }
  .be-header {
    padding: 10px 10px 0;
  }
  .be-header-row {
    flex-wrap: wrap;
  }
  .be-summary-input {
    flex: 1 0 100%;
    min-width: 0;
  }
  .be-cat-select, .be-tags-select, .be-topics-select {
    width: 100%;
    flex: 1 0 100%;
  }
  .be-media-btns {
    flex-wrap: wrap;
  }
  .be-perm-row {
    flex-wrap: wrap;
    gap: 8px;
  }
  .be-editor {
    padding: 0 10px 10px;
  }
  .be-md-wrapper,
  .be-cherry-container {
    min-width: 0;
  }
  /* Cherry 工具栏换行，避免窄屏溢出 */
  .cherry-toolbar {
    flex-wrap: wrap;
  }
}

@media (max-width: 640px) {
  .be-header {
    padding: 8px 8px 0;
  }
  .be-editor {
    padding: 0 8px 8px;
  }
}
</style>