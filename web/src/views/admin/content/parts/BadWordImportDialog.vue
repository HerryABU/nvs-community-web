<template>
    <!-- 导入 JSON 弹窗 -->
    <el-dialog v-model="showImport" title="导入违禁词 JSON" width="640px">
      <el-alert type="info" :closable="false" show-icon style="margin-bottom: 14px"
        title="导入格式"
        description="粘贴一个 JSON 数组，每项含 name / pattern / match_type 等字段（category、tags、action、scope、replacement 可选）。已存在（同名+同方式+同词）的规则自动跳过，不会重复创建。" />
      <el-upload
        action="#"
        :auto-upload="false"
        :show-file-list="false"
        :on-change="onImportFile"
        accept=".json,application/json"
        style="margin-bottom: 12px"
      >
        <el-button size="small"><el-icon><Upload /></el-icon> 选择 .json 文件</el-button>
      </el-upload>
      <el-input v-model="importText" type="textarea" :rows="10" placeholder='[{"name":"示例","pattern":"示例词","category":"广告","tags":"引流","match_type":"literal","action":"mark","scope":"all"}]' />
      <template #footer>
        <el-button @click="showImport = false">取消</el-button>
        <el-button type="primary" :loading="importing" @click="doImport">开始导入</el-button>
      </template>
    </el-dialog>
</template>

<script setup lang="ts">
import { ref } from 'vue';
import { ElMessage } from 'element-plus';
import { Upload } from '@element-plus/icons-vue';
import { adminApi } from '@/api/admin';
const emit = defineEmits<{ changed: [] }>();
const showImport = ref(false);
const importing = ref(false);
const importText = ref('');
function onImportFile(_file: any, _list: any) {
  const raw = _file?.raw as File;
  if (!raw) return;
  const reader = new FileReader();
  reader.onload = () => {
    importText.value = String(reader.result || '');
  };
  reader.readAsText(raw);
}

async function doImport() {
  let arr: any[];
  try {
    arr = JSON.parse(importText.value);
    if (!Array.isArray(arr)) throw new Error('必须为数组');
  } catch (e: any) {
    ElMessage.error('JSON 解析失败：' + (e?.message || '格式错误'));
    return;
  }
  if (!arr.length) { ElMessage.warning('没有可导入的数据'); return; }
  importing.value = true;
  try {
    const res = await adminApi.importBadWords(arr);
    const d = res.data?.data || {};
    ElMessage.success(d.message || `导入完成：新建 ${d.created || 0}，跳过 ${d.skipped || 0}`);
    showImport.value = false;
    importText.value = '';
    emit('changed');
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '导入失败');
  }
  importing.value = false;
}
defineExpose({ open: () => { showImport.value = true; } });
</script>

<style scoped src="./badwords.css"></style>
