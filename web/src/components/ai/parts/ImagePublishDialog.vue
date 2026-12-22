<template>
    <el-dialog v-model="publishVisible" title="发布到灵感广场" width="460px">
      <el-form label-width="64px">
        <el-form-item label="标题">
          <el-input v-model="publishForm.title" maxlength="128" show-word-limit placeholder="留空则取提示词前 40 字" />
        </el-form-item>
        <el-form-item label="风格">
          <el-input v-model="publishForm.style" maxlength="32" placeholder="如 写实摄影 / 国风 / 二次元（用于筛选）" />
        </el-form-item>
      </el-form>
      <p class="muted small">发布后作品与提示词对所有访客可见，可随时取消发布。</p>
      <template #footer>
        <el-button @click="publishVisible = false">取消</el-button>
        <el-button type="primary" :loading="publishing" @click="doPublish(true)">发布</el-button>
        <el-button v-if="publishForm.isPublic" type="danger" plain @click="doPublish(false)">取消发布</el-button>
      </template>
    </el-dialog>
</template>

<script setup lang="ts">
import { ref } from 'vue';
import { ElMessage } from 'element-plus';
import { aiHubApi } from '@/api/ai/aiHub';

const emit = defineEmits<{ published: [] }>();

// ---------- 发布到灵感广场 ----------
const publishVisible = ref(false);
const publishing = ref(false);
const publishForm = ref({ id: 0, title: '', style: '', isPublic: false });

function openPublish(t: any) {
  publishForm.value = { id: t.id, title: t.title || '', style: t.style || '', isPublic: !!t.is_public };
  publishVisible.value = true;
}

async function doPublish(publicFlag: boolean) {
  publishing.value = true;
  try {
    const res = await aiHubApi.publishMedia(publishForm.value.id, {
      public: publicFlag,
      title: publishForm.value.title,
      style: publishForm.value.style,
    });
    if (res.data.code === 0) {
      ElMessage.success((res.data as any).data?.message || '已更新');
      publishVisible.value = false;
      emit('published');
    }
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '操作失败');
  } finally {
    publishing.value = false;
  }
}

defineExpose({ open: openPublish });
</script>

<style scoped src="./image-panel.css"></style>
