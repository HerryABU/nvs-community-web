<template>
    <!-- 批量导入对话框 -->
    <el-dialog v-model="showBatchDialog" title="批量导入（Word / Markdown）" width="620px" destroy-on-close>
      <el-form label-width="80px">
        <el-form-item label="作品标题">
          <el-input v-model="batchForm.title" :placeholder="isEditing ? '追加到当前作品（标题无需填写）' : '合并为一部作品（可选）'" />
          <div class="import-rule-hint" style="width:100%">
            <template v-if="isEditing">当前处于编辑模式：导入章节将<strong>追加到《{{ novelTitle }}》</strong>末尾，不会新建作品。</template>
            <template v-else>新建作品模式下将创建一部新作品。</template>
          </div>
        </el-form-item>
        <el-form-item label="导入方式">
          <el-radio-group v-model="batchForm.mode">
            <el-radio-button value="file">一个文件一章</el-radio-button>
            <el-radio-button value="rule">自定义规则</el-radio-button>
            <el-radio-button value="auto">自动识别标题</el-radio-button>
          </el-radio-group>
          <div class="import-rule-hint" style="width:100%">
            <template v-if="batchForm.mode === 'file'">每个文件作为一章，章节标题取文件名（去扩展名），按文件名顺序编号</template>
            <template v-else-if="batchForm.mode === 'auto'">自动识别文件内的「第X章 / HTML标题 / Markdown 标题」拆分为多章</template>
          </div>
        </el-form-item>
        <el-form-item v-if="batchForm.mode === 'rule'" label="拆分规则">
          <el-input v-model="batchForm.splitRule" placeholder="正则表达式，如 (?m)^第[一二三四五六七八九十百千\d]+章" />
          <div class="import-rule-hint">
            快捷规则：
            <el-button size="small" text type="primary" @click="batchForm.splitRule='(?m)^第[一二三四五六七八九十百千\\d]+章'">第X章</el-button>
            <el-button size="small" text type="primary" @click="batchForm.splitRule='(?m)^#{1,3}\\s'"># / ## / ###</el-button>
            <el-button size="small" text type="primary" @click="batchForm.splitRule='(?m)^-{3,}$'">--- 分割线</el-button>
          </div>
        </el-form-item>
        <el-form-item label="标题前缀">
          <el-switch v-model="batchForm.titlePrefix" active-text="章节标题加「第N章 」前缀" inactive-text="使用原名" />
        </el-form-item>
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
            <div class="el-upload__text">将多个 Word / Markdown 文件拖到此处</div>
            <template #tip>
              <div class="el-upload__tip">可一次选择多个 .docx / .md / .txt 文件，按所选方式合并为一部作品的章节</div>
            </template>
          </el-upload>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="showBatchDialog = false">取消</el-button>
        <el-button type="primary" :loading="batchImporting" :disabled="batchFiles.length === 0" @click="doBatchImport">
          批量导入
        </el-button>
      </template>
    </el-dialog>
</template>

<script setup lang="ts">
import { ref, reactive } from 'vue';
import { ElMessage } from 'element-plus';
import { UploadFilled } from '@element-plus/icons-vue';
import { novelApi } from '@/api/novel';

const props = defineProps<{ novelId: number | null; isEditing: boolean; novelTitle: string }>();
const emit = defineEmits<{ imported: [novelId?: number] }>();
const showBatchDialog = ref(false);
const batchImporting = ref(false);
const batchUploadRef = ref();
const batchFiles = ref<File[]>([]);
const batchForm = reactive({ title: '', mode: 'file', splitRule: '', titlePrefix: false });

function onBatchFileChange(file: any) {
  if (file.raw) batchFiles.value.push(file.raw);
}

async function doBatchImport() {
  if (batchFiles.value.length === 0) { ElMessage.warning('请选择文件'); return; }
  batchImporting.value = true;
  try {
    const res = await novelApi.importBatch(
      batchFiles.value,
      batchForm.title.trim() || undefined,
      undefined,
      batchForm.mode,
      batchForm.mode === 'rule' ? batchForm.splitRule.trim() : undefined,
      batchForm.titlePrefix,
      props.novelId || undefined, // 编辑模式：追加到当前小说，不再新建书本
    );
    const data = res.data.data;
    ElMessage.success(`批量导入成功！${data.files_count} 个文件，共 ${data.chapters_count} 章${data.is_append ? '（已追加到当前作品）' : ''}`);
    showBatchDialog.value = false;
    batchFiles.value = [];
    batchForm.title = '';
    batchForm.mode = 'file';
    batchForm.splitRule = '';
    batchForm.titlePrefix = false;
    batchUploadRef.value?.clearFiles();
    // 追加到当前小说则刷新章节列表；新建作品则跳转到编辑页
    emit('imported', data.novel_id);
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '批量导入失败');
  } finally {
    batchImporting.value = false;
  }
}
defineExpose({ open: () => { showBatchDialog.value = true; } });
</script>

<style scoped src="./editor.css"></style>
