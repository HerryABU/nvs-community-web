<template>
  <div class="appeals-wrap">
    <div class="appeals-head">
      <div>
        <h2>我的申诉</h2>
        <p class="appeals-sub">内容被拦截、隐藏或封禁后，如果认为是误判，可以在这里提交申诉。</p>
      </div>
      <el-button type="primary" @click="dialogVisible = true">发起申诉</el-button>
    </div>

    <el-table :data="list" v-loading="loading" style="width: 100%">
      <el-table-column label="内容" min-width="160">
        <template #default="{ row }">
          {{ APPEAL_TARGET_LABEL[row.target_type] || row.target_type }} #{{ row.target_id }}
        </template>
      </el-table-column>
      <el-table-column label="处置原因" min-width="180" show-overflow-tooltip>
        <template #default="{ row }">{{ row.decision_reason || '—' }}</template>
      </el-table-column>
      <el-table-column label="申诉理由" min-width="220" show-overflow-tooltip prop="reason" />
      <el-table-column label="状态" width="120">
        <template #default="{ row }">
          <el-tag :type="statusType(row.status)" size="small">{{ APPEAL_STATUS_LABEL[row.status] || row.status }}</el-tag>
        </template>
      </el-table-column>
      <el-table-column label="处理说明" min-width="180" show-overflow-tooltip>
        <template #default="{ row }">{{ row.verdict || '—' }}</template>
      </el-table-column>
      <el-table-column label="提交时间" width="150">
        <template #default="{ row }">{{ formatDate(row.created_at) }}</template>
      </el-table-column>
      <template #empty><el-empty description="还没有申诉记录" /></template>
    </el-table>

    <!-- 发起申诉 -->
    <el-dialog v-model="dialogVisible" title="发起申诉" width="560px" destroy-on-close>
      <el-form label-width="100px">
        <el-form-item label="内容类型" required>
          <el-select v-model="form.target_type" placeholder="选择被处置的内容类型" style="width: 100%">
            <el-option v-for="(label, key) in APPEAL_TARGET_LABEL" :key="key" :label="label" :value="key" />
          </el-select>
        </el-form-item>
        <el-form-item label="内容编号" required>
          <el-input-number v-model="form.target_id" :min="1" style="width: 100%" placeholder="被处置内容的编号" />
        </el-form-item>
        <el-form-item label="处置来源">
          <el-select v-model="form.source" clearable placeholder="可选" style="width: 100%">
            <el-option label="违禁词标记" value="badword" />
            <el-option label="AI 审核" value="moderation" />
            <el-option label="管理员处理" value="admin" />
            <el-option label="内容封禁" value="recycle" />
          </el-select>
        </el-form-item>
        <el-form-item label="处置原因">
          <el-input v-model="form.decision_reason" type="textarea" :rows="2" placeholder="可选：把页面提示的处置原因贴过来" />
        </el-form-item>
        <el-form-item label="申诉理由" required>
          <el-input v-model="form.reason" type="textarea" :rows="5" maxlength="2000" show-word-limit
            placeholder="请说明为什么认为是误判，至少 5 个字。例如：文中「XX」是作品名/日常用语，并非黑话。" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="submitting" @click="submit">提交申诉</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, onMounted } from 'vue';
import { ElMessage } from 'element-plus';
import { appealApi, APPEAL_STATUS_LABEL, APPEAL_TARGET_LABEL, type Appeal } from '@/api/social/appeal';

const list = ref<Appeal[]>([]);
const loading = ref(false);
const dialogVisible = ref(false);
const submitting = ref(false);
const form = reactive({
  target_type: 'post',
  target_id: 0,
  source: '',
  decision_reason: '',
  reason: '',
});

function formatDate(s?: string) {
  return s ? new Date(s).toLocaleDateString('zh-CN') : '—';
}
function statusType(s: string) {
  return s === 'accepted' ? 'success' : s === 'rejected' ? 'info' : 'warning';
}

async function load() {
  loading.value = true;
  try {
    const res = await appealApi.mine();
    list.value = res.data.data?.list || [];
  } catch { /* ignore */ }
  loading.value = false;
}

async function submit() {
  if (!form.target_id) {
    ElMessage.warning('请填写被处置内容的编号');
    return;
  }
  if (form.reason.trim().length < 5) {
    ElMessage.warning('申诉理由请至少写 5 个字');
    return;
  }
  submitting.value = true;
  try {
    await appealApi.create({
      target_type: form.target_type,
      target_id: form.target_id,
      source: form.source,
      decision_reason: form.decision_reason,
      reason: form.reason.trim(),
    });
    ElMessage.success('申诉已提交，请等待管理员复核');
    dialogVisible.value = false;
    form.reason = '';
    await load();
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '提交失败');
  } finally {
    submitting.value = false;
  }
}

onMounted(load);
</script>

<style scoped>
.appeals-wrap { padding: 4px 0; }
.appeals-head { display: flex; justify-content: space-between; align-items: flex-start; margin-bottom: 16px; }
.appeals-head h2 { margin: 0 0 4px; font-size: 1.1rem; }
.appeals-sub { margin: 0; font-size: 0.82rem; color: var(--text-light); }
</style>
