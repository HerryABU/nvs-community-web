<template>
    <!-- 文档编辑弹窗 -->
    <el-dialog v-model="showDocDialog" :title="editingDoc ? '编辑文档' : '新建文档'" width="640px" destroy-on-close>
      <el-form label-width="90px">
        <el-form-item label="类型">
          <el-select v-model="docForm.kind" style="width:240px">
            <el-option v-for="k in DOC_KIND_OPTIONS" :key="k.value" :label="k.label" :value="k.value" />
          </el-select>
        </el-form-item>
        <el-form-item label="标题" required>
          <el-input v-model="docForm.title" maxlength="200" placeholder="如：世界观设定集" />
        </el-form-item>
        <el-form-item label="内容">
          <el-input v-model="docForm.content" type="textarea" :rows="12" placeholder="设定集 / 资料正文" />
        </el-form-item>
        <el-form-item label="可见性">
          <el-radio-group v-model="docForm.visibility">
            <el-radio-button value="public">公开给读者</el-radio-button>
            <el-radio-button value="private">仅自己可见</el-radio-button>
          </el-radio-group>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="showDocDialog = false">取消</el-button>
        <el-button type="primary" :loading="docSaving" @click="saveDoc">保存</el-button>
      </template>
    </el-dialog>
</template>

<script setup lang="ts">
import { ref, reactive } from 'vue';
import { ElMessage, ElMessageBox } from 'element-plus';
import { documentApi, DOC_KIND_OPTIONS, type NovelDocument } from '@/api/novel';

const props = defineProps<{ novelId: number | null }>();
const emit = defineEmits<{ changed: [] }>();
const showDocDialog = ref(false);
const editingDoc = ref<NovelDocument | null>(null);
const docSaving = ref(false);
const docForm = reactive({ kind: 'setting', title: '', content: '', visibility: 'public' });
function openDocCreate() {
  editingDoc.value = null;
  Object.assign(docForm, { kind: 'setting', title: '', content: '', visibility: 'public' });
  showDocDialog.value = true;
}
function openDocEdit(d: NovelDocument) {
  editingDoc.value = d;
  Object.assign(docForm, { kind: d.kind, title: d.title, content: d.content, visibility: d.visibility });
  showDocDialog.value = true;
}
async function saveDoc() {
  if (!docForm.title.trim()) { ElMessage.warning('请填写标题'); return; }
  if (!novelId.value) return;
  docSaving.value = true;
  try {
    const payload = { ...docForm, title: docForm.title.trim() };
    if (editingDoc.value) {
      await documentApi.update(props.novelId, editingDoc.value.id, payload);
      ElMessage.success('已保存');
    } else {
      await documentApi.create(props.novelId, payload);
      ElMessage.success('已创建');
    }
    showDocDialog.value = false;
    emit('changed');
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '保存失败');
  } finally { docSaving.value = false; }
}
async function removeDoc(d: NovelDocument) {
  if (!novelId.value) return;
  try {
    await ElMessageBox.confirm(`确定删除「${d.title}」？`, '删除文档', { type: 'warning' });
  } catch { return; }
  try {
    await documentApi.remove(props.novelId, d.id);
    ElMessage.success('已删除');
    emit('changed');
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '删除失败');
  }
}
defineExpose({ openCreate, openEdit, remove: removeDoc });
</script>

<style scoped src="./editor.css"></style>
