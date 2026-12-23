<template>
  <div class="page-container">
    <div class="editor-header">
      <h1>{{ isEditing ? '编辑作品' : '新建作品' }}</h1>
      <div class="header-actions">
        <el-button @click="$router.back()">返回</el-button>
        <el-button type="primary" :loading="saving" @click="saveNovel">保存</el-button>
      </div>
    </div>

    <!-- 作品基本信息 -->
    <el-card class="editor-section">
      <template #header>作品信息</template>
      <el-form :model="form" label-width="80px">
        <el-row :gutter="20">
          <el-col :span="16">
            <el-form-item label="标题" required>
              <el-input v-model="form.title" placeholder="请输入作品标题" />
            </el-form-item>
          </el-col>
          <el-col :span="8">
            <el-form-item label="分类">
              <el-select v-model="form.categories" multiple placeholder="可选择多个分类" style="width:100%" filterable allow-create>
                <el-option v-for="cat in categories" :key="cat" :label="cat" :value="cat" />
              </el-select>
            </el-form-item>
          </el-col>
        </el-row>
        <el-form-item label="简介">
          <el-input v-model="form.summary" type="textarea" :rows="4" placeholder="作品简介" />
        </el-form-item>
        <el-row :gutter="20">
          <el-col :span="12">
            <el-form-item label="封面URL">
              <el-input v-model="form.cover_url" placeholder="封面图片链接（可选）">
                <template #append>
                  <el-button @click="coverRef.open()">AI 生成</el-button>
                </template>
              </el-input>
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="定价(元/章)">
              <el-input-number v-model="form.price_per_chapter" :min="0" :precision="2" :step="0.5" />
            </el-form-item>
          </el-col>
        </el-row>
        <el-form-item label="状态">
          <el-radio-group v-model="form.status">
            <el-radio value="draft">草稿</el-radio>
            <el-radio value="published">发布</el-radio>
          </el-radio-group>
        </el-form-item>
        <el-row :gutter="20">
          <el-col :span="12">
            <el-form-item label="作品来源">
              <el-radio-group v-model="form.source_type">
                <el-radio value="original">原创</el-radio>
                <el-radio value="reprint">转载</el-radio>
              </el-radio-group>
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="创作方式">
              <el-radio-group v-model="form.creation_method">
                <el-radio value="human">人工</el-radio>
                <el-radio value="ai">AI</el-radio>
                <el-radio value="human_ai_assisted">人工借助AI</el-radio>
              </el-radio-group>
            </el-form-item>
          </el-col>
        </el-row>
        <el-form-item label="叙事形态">
          <el-radio-group v-model="form.mode">
            <el-radio value="prose">散文体</el-radio>
            <el-radio value="script">话本气泡体</el-radio>
            <el-radio value="comic">漫画体</el-radio>
            <el-radio value="image">图片模式</el-radio>
          </el-radio-group>
          <span style="margin-left:12px;font-size:0.8rem;color: var(--text-light, #999)">
            话本气泡体：正文按「角色：台词」逐行解析为对话气泡；漫画体/图片模式：每章以有序图片集呈现（漫画页或插画）
          </span>
        </el-form-item>
        <!-- #76 同人衍生 -->
        <el-divider content-position="left">同人衍生</el-divider>
        <el-form-item label="作品性质">
          <el-radio-group v-model="form.derivative_type">
            <el-radio value="">原创</el-radio>
            <el-radio value="site">站内同人</el-radio>
            <el-radio value="external">站外同人</el-radio>
          </el-radio-group>
        </el-form-item>
        <el-form-item label="引用原著" v-if="form.derivative_type === 'site'">
          <el-select
            v-model="form.derivative_origin_id"
            filterable
            remote
            :remote-method="searchOrigin"
            placeholder="搜索站内已发布原著"
            style="width:100%"
            clearable
          >
            <el-option v-for="o in originOptions" :key="o.id" :label="o.title" :value="o.id" />
          </el-select>
          <span v-if="originTitle" style="margin-left:8px;font-size:0.8rem;color: var(--text-light, #999)">
            已选：《{{ originTitle }}》
          </span>
        </el-form-item>
        <el-form-item label="来源标注" v-if="form.derivative_type === 'external'">
          <el-input
            v-model="form.derivative_external_source"
            placeholder="例如：原作《XXX》/ 作者 YYY / 来源平台 ZZ"
            maxlength="256"
            show-word-limit
          />
        </el-form-item>
        <!-- 隔离墙开关（仅编辑模式可见） -->
        <template v-if="isEditing">
          <el-divider content-position="left">隔离墙设置</el-divider>
          <el-form-item label="启用隔离">
            <el-switch v-model="form.wall_enabled" size="small" />
            <span style="margin-left:8px;font-size:0.8rem;color: var(--text-light, #999)">{{ form.wall_enabled !== false ? '已启用 - 读者进入需确认' : '已关闭 - 读者可直接阅读' }}</span>
          </el-form-item>
          <el-form-item label="警告语" v-if="form.wall_enabled !== false">
            <el-input v-model="form.wall_warning" type="textarea" :rows="3" placeholder="自定义读者进入时的隔离警告语（如：本作品涉及敏感题材，请确认您年满18周岁并愿意承担阅读风险）" maxlength="512" show-word-limit />
          </el-form-item>
        </template>
        <!-- #65 作品级阅读权限（可选等级由站长在后台配置） -->
          <el-form-item label="阅读权限">
            <ReadPermissionPicker v-model="form.read_permission" v-model:price="form.paid_price" :disabled="saving" />
          </el-form-item>
          <!-- 评论区开关：作者可关闭本作品评论区（含章评） -->
          <el-form-item label="评论区">
            <el-switch v-model="form.comments_enabled" size="small" />
            <span style="margin-left:8px;font-size:0.8rem;color: var(--text-light, #999)">{{ form.comments_enabled !== false ? '开启 - 读者可评论' : '已关闭 - 读者无法评论' }}</span>
          </el-form-item>
      </el-form>
    </el-card>

    <!-- 章节管理（仅编辑模式） -->
    <template v-if="isEditing && novelId">
      <el-card class="editor-section">
        <template #header>
          <div class="section-header">
            <span>章节管理（共 {{ chapters.length }} 章）</span>
            <div class="section-actions">
              <el-button type="success" size="small" @click="importRef.open()">
                <el-icon><Upload /></el-icon>导入文件
              </el-button>
              <el-button type="warning" size="small" @click="batchRef.open()">
                <el-icon><Upload /></el-icon>批量导入
              </el-button>
              <el-button type="primary" size="small" @click="goWriteFirst">
                <el-icon><Plus /></el-icon>新增章节
              </el-button>
            </div>
          </div>
        </template>
        <el-empty v-if="chapters.length === 0" description="暂无章节，点击「新增章节」或「导入文件」开始创作" />
        <div v-else class="chapter-list">
          <div v-for="ch in chapters" :key="ch.chapter_number" class="chapter-item">
            <span class="ch-num">第{{ ch.chapter_number }}章</span>
            <span class="ch-title">{{ ch.title }}</span>
            <span class="ch-words">{{ ch.word_count }}字</span>
            <div class="ch-actions">
              <el-button size="small" text @click="goWrite(ch.chapter_number)">编辑</el-button>
              <el-button size="small" text type="danger" @click="deleteChapter(ch)">删除</el-button>
            </div>
          </div>
        </div>
      </el-card>

      <!-- 设定集 / 文档（与小说绑定的资料） -->
      <el-card class="editor-section">
        <template #header>
          <div class="section-header">
            <span>设定集 / 文档（{{ documents.length }}）</span>
            <div class="section-actions">
              <el-button type="primary" size="small" @click="docRef.openCreate()">
                <el-icon><Plus /></el-icon>新建文档
              </el-button>
            </div>
          </div>
        </template>
        <el-empty v-if="documents.length === 0" description="暂无文档：可放设定集、大纲、人物小传、时间线、故事线、资料等" />
        <div v-else class="chapter-list">
          <div v-for="d in documents" :key="d.id" class="chapter-item">
            <el-tag size="small" effect="plain">{{ docKindLabel(d.kind) }}</el-tag>
            <span class="ch-title">{{ d.title }}</span>
            <el-tag size="small" :type="d.visibility === 'public' ? 'success' : 'info'" effect="plain">
              {{ d.visibility === 'public' ? '公开' : '仅自己' }}
            </el-tag>
            <div class="ch-actions">
              <el-button size="small" text @click="docRef.openEdit(d)">编辑</el-button>
              <el-button size="small" text type="danger" @click="docRef.remove(d)">删除</el-button>
            </div>
          </div>
        </div>
      </el-card>
    </template>

    <EditorDocDialog ref="docRef" :novel-id="novelId" @changed="loadDocuments" />
    <EditorImportDialog ref="importRef" :novel-id="novelId" :default-category="defaultCategory" :is-editing="isEditing" :novel-title="form.title || ''" @imported="onImported" />
    <EditorBatchDialog ref="batchRef" :novel-id="novelId" :is-editing="isEditing" :novel-title="form.title || ''" @imported="onImported" />
    <EditorCoverDialog ref="coverRef" :title="form.title || ''" :summary="form.summary || ''" :creation-method="form.creation_method || ''" @generated="(u: string) => (form.cover_url = u)" />
  </div>
</template>
<script setup lang="ts">
import { ref, reactive, onMounted, computed } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { novelApi, chapterApi, documentApi, DOC_KIND_OPTIONS, docKindLabel, type Novel, type Chapter, type NovelDocument } from '@/api/novel';
import { publicApi } from '@/api/admin';
import { authApi } from '@/api/auth';
import api from '@/api/index';
import { ElMessage, ElMessageBox } from 'element-plus';
import { Upload, Plus, UploadFilled, Delete } from '@element-plus/icons-vue';
import ReadPermissionPicker from '@/components/readperm/ReadPermissionPicker.vue';

import EditorDocDialog from './parts/EditorDocDialog.vue';
import EditorImportDialog from './parts/EditorImportDialog.vue';
import EditorBatchDialog from './parts/EditorBatchDialog.vue';
import EditorCoverDialog from './parts/EditorCoverDialog.vue';
const route = useRoute();
const router = useRouter();

const categories = ref<string[]>([]);

const novelId = ref<number | null>(route.params.id ? Number(route.params.id) : null);
const isEditing = !!novelId.value;

const saving = ref(false);
const chapters = ref<Chapter[]>([]);

const form = reactive<Partial<Novel>>({
  wall_enabled: true,
  wall_warning: '',
  comments_enabled: true, // 评论区开关：默认开启，作者可关闭本作品评论区
  title: '',
  category: '其他',
  categories: [] as string[],
  summary: '',
  cover_url: '',
  price_per_chapter: 0,
  status: 'draft',
  source_type: 'original',
  creation_method: 'human',
  mode: 'prose', // prose 散文体 / script 话本气泡体
  read_permission: 'public', // #65 作品级阅读权限
  paid_price: 0,             // #65 paid 等级售价（代币）
  // #76 同人衍生
  derivative_type: '' as any,          // ""原创 / site站内同人 / external站外同人
  derivative_origin_id: 0,
  derivative_origin_title: '',
  derivative_external_source: '',
});

// AI 生成小说封面（复用 /api/ai/image 文生图，不需要新建端点）
const originOptions = ref<{ id: number; title: string }[]>([]);
const originTitle = computed(() =>
  originOptions.value.find((o) => o.id === form.derivative_origin_id)?.title || form.derivative_origin_title || '',
);
async function searchOrigin(q: string) {
  if (!q) {
    originOptions.value = [];
    return;
  }
  try {
    const res = await api.get<{ code: number; data: { data: Novel[] } }>('/novels', {
      params: { search: q, page: 1, page_size: 10 },
    });
    originOptions.value = (res.data.data?.data || []).map((n) => ({ id: n.id, title: n.title }));
  } catch {
    originOptions.value = [];
  }
}

// 导入相关
const documents = ref<NovelDocument[]>([]);

async function loadDocuments() {
  if (!novelId.value) return;
  try {
    const res = await documentApi.list(novelId.value);
    documents.value = res.data.data?.list || [];
  } catch { documents.value = []; }
}
const sensitiveZones = ref<string[]>([]);
const showWallToggle = computed(() => {
  const cats = form.categories?.length ? form.categories : (form.category ? [form.category] : []);
  return cats.some((c: string) => {
    if (sensitiveZones.value.includes(c)) return true;
    return sensitiveZones.value.some(z => c.includes(z) || (z.includes(c) && c.length >= 2));
  });
});

async function loadSensitiveZones() {
  try {
    const res = await authApi.get('/site-info');
    const d = res.data?.data;
    if (d?.wall_enabled && Array.isArray(d.wall_zones)) { sensitiveZones.value = d.wall_zones; }
  } catch {}
}

async function loadNovel() {
  if (!novelId.value) return;
  try {
    const [novelRes, chaptersRes] = await Promise.all([
      novelApi.getNovel(novelId.value),
      chapterApi.getChapters(novelId.value),
    ]);
    const novel = novelRes.data.data;
    Object.assign(form, {
      title: novel.title,
      category: novel.category,
      categories: novel.categories || (novel.category ? [novel.category] : []),
      summary: novel.summary,
      cover_url: novel.cover_url,
      price_per_chapter: novel.price_per_chapter,
      status: novel.status,
      source_type: novel.source_type || 'original',
      creation_method: novel.creation_method || 'human',
      // 叙事形态：prose 散文体 / script 话本气泡体
      mode: novel.mode || 'prose',
      wall_enabled: novel.wall_enabled !== false,
      wall_warning: novel.wall_warning || '',
      comments_enabled: novel.comments_enabled !== false,
      read_permission: novel.read_permission || 'public',
      paid_price: novel.paid_price || 0,
      // #76 同人衍生回填
      derivative_type: novel.derivative_type || '',
      derivative_origin_id: novel.derivative_origin_id || 0,
      derivative_origin_title: novel.derivative_origin_title || '',
      derivative_external_source: novel.derivative_external_source || '',
    });
    // 编辑态回填时，把已选原著放进候选，保证标题可显示
    if (novel.derivative_origin_id) {
      originOptions.value = [{ id: novel.derivative_origin_id, title: novel.derivative_origin_title || '' }];
    }
    chapters.value = chaptersRes.data.data || [];
  } catch (e) {
    console.error(e);
  }
}

async function saveNovel() {
  if (!form.title) {
    ElMessage.warning('请输入作品标题');
    return;
  }
  saving.value = true;
  try {
    if (isEditing && novelId.value) {
      await novelApi.updateNovel(novelId.value, form);
      ElMessage.success('作品已更新');
    } else {
      const res = await novelApi.createNovel(form);
      ElMessage.success('作品已创建');
      router.replace(`/author/editor/${res.data.data.id}`);
    }
  } catch (e: any) {
    ElMessage.error(e.response?.data?.message || '保存失败');
  } finally {
    saving.value = false;
  }
}

function goWrite(chapterNum: number) {
  router.push(`/author/editor/${novelId.value}/chapter/${chapterNum}`);
}

function goWriteFirst() {
  const nextNum = chapters.value.length > 0
    ? Math.max(...chapters.value.map(c => c.chapter_number)) + 1
    : 1;
  router.push(`/author/editor/${novelId.value}/chapter/${nextNum}`);
}

async function deleteChapter(ch: Chapter) {
  try {
    await ElMessageBox.confirm(`确认删除「第${ch.chapter_number}章 ${ch.title}」？`, '删除确认', {
      confirmButtonText: '确认删除',
      type: 'warning',
    });
    await chapterApi.deleteChapter(novelId.value!, ch.chapter_number);
    chapters.value = chapters.value.filter(c => c.chapter_number !== ch.chapter_number);
    ElMessage.success('已删除');
  } catch { /* 取消 */ }
}

// 导入文件
function onFileChange(file: any) {
  importFile.value = file.raw;
  importPreviewData.value = null;
  importChapters.value = [];
}

function onFileRemove() {
  importFile.value = null;
  importPreviewData.value = null;
}

function resetImport() {
  importFile.value = null;
  importPreviewData.value = null;
  importChapters.value = [];
  importForm.splitRule = '';
  uploadRef.value?.clearFiles();
}

async function doPreview() {
  if (!importFile.value) {
    ElMessage.warning('请选择文件');
    return;
  }
  importPreviewing.value = true;
  try {
    const res = await novelApi.importPreview(importFile.value, importForm.splitRule || undefined);
    if (res.data.code === 0) {
      importPreviewData.value = res.data.data;
      importChapters.value = (res.data.data.chapters || []).map((ch: any) => ({
        title: ch.title,
        words: ch.words,
      }));
      ElMessage.success(`解析完成，共 ${res.data.data.total} 章`);
    } else {
      ElMessage.error(res.data.message || '解析失败');
    }
  } catch (e: any) {
    ElMessage.error(e.response?.data?.message || '预览失败');
  } finally {
    importPreviewing.value = false;
  }
}

async function doImport() {
  if (!importFile.value) return;
  importing.value = true;
  try {
    // 编辑模式：追加到已有小说；新建模式：创建新小说
    const targetNovelId = novelId.value || undefined;
    const res = await novelApi.importNovel(
      importFile.value,
      importForm.title || importFile.value.name.replace(/\.[^.]+$/, ''),
      (form.categories && form.categories.length > 0) ? form.categories[0] : '其他',
      targetNovelId,
      importForm.splitRule || undefined,
    );
    const data = res.data.data;
    ElMessage.success(`导入成功！共 ${data.chapters_count} 章`);

    if (!novelId.value && data.novel_id) {
      router.replace(`/author/editor/${data.novel_id}`);
      return;
    }

    if (novelId.value) {
      const chaptersRes = await chapterApi.getChapters(novelId.value);
      chapters.value = chaptersRes.data.data || [];
    }
  } catch (e: any) {
    ElMessage.error(e.response?.data?.message || '导入失败');
  } finally {
    importing.value = false;
    showImportDialog.value = false;
    resetImport();
  }
}

async function loadCategories() {
  try {
    const res = await publicApi.getCategories();
    if (res.data.code === 0 && Array.isArray(res.data.data)) {
      categories.value = res.data.data;
    }
  } catch (e) { /* ignore */ }
}

onMounted(() => {
  loadCategories();
  loadSensitiveZones();
  if (isEditing) {
    loadNovel();
    loadDocuments();
  }
});
const docRef = ref<any>(null);
const importRef = ref<any>(null);
const batchRef = ref<any>(null);
const coverRef = ref<any>(null);
const defaultCategory = computed(() => (form.categories && form.categories.length > 0 ? form.categories[0] : '其他'));

async function onImported(importedId?: number) {
  const target = isEditing ? novelId.value : importedId;
  if (isEditing && target) {
    const cr = await chapterApi.getChapters(target);
    chapters.value = cr.data.data || [];
    await loadDocuments();
  } else if (!isEditing && importedId) {
    router.replace(`/author/editor/${importedId}`);
  }
}
</script>

<style scoped src="./parts/editor.css"></style>
