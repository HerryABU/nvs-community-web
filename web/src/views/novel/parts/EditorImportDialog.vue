<template>
    <!-- 导入文件对话框 -->
    <el-dialog v-model="showImportDialog" title="导入文件" width="700px" destroy-on-close @closed="resetImport">
      <el-form label-width="80px" v-if="!importPreviewData">
        <el-form-item label="作品标题">
          <el-input v-model="importForm.title" :placeholder="isEditing ? '追加到当前作品（标题无需填写）' : '导入后作品标题（可选）'" />
          <div class="import-rule-hint" style="width:100%">
            <template v-if="isEditing">当前处于编辑模式：导入章节将<strong>追加到《{{ novelTitle }}》</strong>末尾，不会新建作品。</template>
            <template v-else>新建作品模式下将创建一部新作品。</template>
          </div>
        </el-form-item>
        <el-form-item label="选择文件">
          <el-upload
            ref="uploadRef"
            :auto-upload="false"
            :limit="1"
            :on-change="onFileChange"
            :on-remove="onFileRemove"
            accept=".md,.txt,.html,.docx,.doc"
            drag
          >
            <el-icon class="el-icon--upload"><UploadFilled /></el-icon>
            <div class="el-upload__text">
              将 MD / TXT / Word 文件拖到此处，或<em>点击上传</em>
            </div>
            <template #tip>
              <div class="el-upload__tip">
                支持 Word (.docx)、Markdown (.md)、纯文本 (.txt)。上传后可预览章节划分并调整分割规则。
              </div>
            </template>
          </el-upload>
        </el-form-item>
      </el-form>

      <!-- 预览阶段 -->
      <div v-if="importPreviewData" class="import-preview">
        <div class="import-preview-header">
          <span>共解析出 <strong>{{ importPreviewData.chapters?.length || 0 }}</strong> 章</span>
          <el-button size="small" text @click="resetImport">重新选择文件</el-button>
        </div>
        <el-form label-width="100px" size="small" style="margin-bottom:12px">
          <el-form-item label="自定义分割规则">
            <el-input v-model="importForm.splitRule" placeholder="默认自动识别。也可输入正则，如：(?m)^第[一二三四五六七八九十百千0-9]+章">
              <template #append>
                <el-button @click="doPreview" :loading="importPreviewing">重新解析</el-button>
              </template>
            </el-input>
            <div class="import-rule-hint">
              快捷规则：
              <el-button size="small" text type="primary" @click="importForm.splitRule='(?m)^第[一二三四五六七八九十百千\\d]+章'">第X章</el-button>
              <el-button size="small" text type="primary" @click="importForm.splitRule='(?m)^#{1,3}\\s'"># / ## / ###</el-button>
              <el-button size="small" text type="primary" @click="importForm.splitRule='(?m)^###\\s'">### 仅三级</el-button>
              <el-button size="small" text type="primary" @click="importForm.splitRule='(?m)^##\\s'">## 仅二级</el-button>
              <el-button size="small" text type="primary" @click="importForm.splitRule='(?m)^-{3,}$'">--- 分割线</el-button>
            </div>
          </el-form-item>
        </el-form>
        <div class="import-chapter-list">
          <div v-for="(ch, idx) in importChapters" :key="idx" class="import-chapter-item">
            <span class="import-ch-num">{{ idx + 1 }}</span>
            <el-input v-model="ch.title" size="small" style="flex:1" placeholder="章节标题" />
            <span class="import-ch-words">{{ ch.words }}字</span>
            <el-button size="small" text type="danger" @click="importChapters.splice(idx, 1)">
              <el-icon><Delete /></el-icon>
            </el-button>
          </div>
          <el-empty v-if="importChapters.length === 0" description="已删除所有章节" :image-size="40" />
        </div>
      </div>

      <template #footer>
        <el-button @click="showImportDialog = false">取消</el-button>
        <el-button v-if="!importPreviewData" type="primary" :loading="importPreviewing" @click="doPreview" :disabled="!importFile">
          预览章节
        </el-button>
        <el-button v-else type="primary" :loading="importing" @click="doImport">确认导入</el-button>
      </template>
    </el-dialog>
</template>

<script setup lang="ts">
import { ref, reactive } from 'vue';
import { ElMessage } from 'element-plus';
import { UploadFilled, Delete } from '@element-plus/icons-vue';
import { novelApi } from '@/api/novel';

const props = defineProps<{ novelId: number | null; defaultCategory: string; isEditing: boolean; novelTitle: string }>();
const emit = defineEmits<{ imported: [novelId?: number] }>();
const showImportDialog = ref(false);
const importing = ref(false);

// ====== 设定集 / 文档（与小说绑定） ======
const importPreviewing = ref(false);
const uploadRef = ref();
const importFile = ref<File | null>(null);
const importPreviewData = ref<any>(null);
const importChapters = ref<{ title: string; words: number }[]>([]);
const importForm = reactive({ title: '', splitRule: '' });

// 批量导入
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
    const targetNovelId = props.novelId || undefined;
    const res = await novelApi.importNovel(
      importFile.value,
      importForm.title || importFile.value.name.replace(/\.[^.]+$/, ''),
      props.defaultCategory,
      targetNovelId,
      importForm.splitRule || undefined,
    );
    const data = res.data.data;
    ElMessage.success(`导入成功！共 ${data.chapters_count} 章`);

    emit('imported', data.novel_id);
  } catch (e: any) {
    ElMessage.error(e.response?.data?.message || '导入失败');
  } finally {
    importing.value = false;
    showImportDialog.value = false;
    resetImport();
  }
}
defineExpose({ open: () => { showImportDialog.value = true; } });
</script>

<style scoped src="./editor.css"></style>
