<template>
  <div class="admin-page">
    <AdminHeader title="申诉复核" subtitle="内容处置有异议 · 用户申诉 · 复核结论" :icon="Warning" />
    <div class="admin-page-body admin-panel">
      <div class="admin-toolbar">
        <el-select v-model="status" size="small" clearable placeholder="全部状态" style="width: 150px" @change="load">
          <el-option label="待处理" value="pending" />
          <el-option label="申诉成立" value="accepted" />
          <el-option label="维持原处理" value="rejected" />
        </el-select>
        <el-button size="small" @click="load" :loading="loading">刷新</el-button>
      </div>

      <el-table :data="list" v-loading="loading" style="width: 100%">
        <el-table-column label="申诉人" width="130">
          <template #default="{ row }">{{ row.appellant?.nickname || row.appellant?.username || `#${row.appellant_id}` }}</template>
        </el-table-column>
        <el-table-column label="内容" width="140">
          <template #default="{ row }">{{ targetLabel(row.target_type) }} #{{ row.target_id }}</template>
        </el-table-column>
        <el-table-column label="处置来源" width="120">
          <template #default="{ row }">{{ sourceLabel(row.source) }}</template>
        </el-table-column>
        <el-table-column label="处置原因" min-width="180" show-overflow-tooltip prop="decision_reason" />
        <el-table-column label="申诉理由" min-width="240" show-overflow-tooltip prop="reason" />
        <el-table-column label="状态" width="110">
          <template #default="{ row }">
            <el-tag :type="statusType(row.status)" size="small">{{ statusLabel(row.status) }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="提交时间" width="150">
          <template #default="{ row }">{{ formatDate(row.created_at) }}</template>
        </el-table-column>
        <el-table-column label="操作" width="110" fixed="right">
          <template #default="{ row }">
            <el-button v-if="row.status === 'pending'" size="small" type="primary" text @click="openHandle(row)">复核</el-button>
            <span v-else class="muted small">{{ row.verdict || '已处理' }}</span>
          </template>
        </el-table-column>
        <template #empty><el-empty description="暂无申诉" /></template>
      </el-table>
    </div>

    <el-dialog v-model="showHandle" title="复核申诉" width="540px" destroy-on-close>
      <template v-if="current">
        <el-alert type="info" :closable="false" show-icon style="margin-bottom: 14px"
          title="复核说明"
          description="申诉成立仅记录结论，请按处置来源手动恢复内容（软删恢复 / 解除隐藏 / 撤销违禁词标记），避免自动改状态造成越权。" />
        <p class="review-reason"><b>申诉理由：</b>{{ current.reason }}</p>
        <p v-if="current.decision_reason" class="review-reason"><b>原处置原因：</b>{{ current.decision_reason }}</p>
        <el-form label-width="90px">
          <el-form-item label="复核结论" required>
            <el-radio-group v-model="handleForm.status">
              <el-radio value="accepted">申诉成立</el-radio>
              <el-radio value="rejected">维持原处理</el-radio>
            </el-radio-group>
          </el-form-item>
          <el-form-item label="处理说明">
            <el-input v-model="handleForm.verdict" type="textarea" :rows="3" maxlength="500" placeholder="给用户看的说明，例如：已核实为作品名，内容已恢复" />
          </el-form-item>
        </el-form>
      </template>
      <template #footer>
        <el-button @click="showHandle = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="submitHandle">提交复核</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, onMounted } from 'vue';
import { ElMessage } from 'element-plus';
import { Warning } from '@element-plus/icons-vue';
import AdminHeader from '@/components/admin/AdminHeader.vue';
import { adminApi } from '@/api/admin';

interface AppealRow {
  id: number;
  appellant_id: number;
  appellant?: { nickname?: string; username?: string };
  target_type: string;
  target_id: number;
  source: string;
  decision_reason: string;
  reason: string;
  status: string;
  verdict: string;
  created_at: string;
}

const list = ref<AppealRow[]>([]);
const loading = ref(false);
const status = ref('');
const showHandle = ref(false);
const saving = ref(false);
const current = ref<AppealRow | null>(null);
const handleForm = reactive({ status: 'accepted', verdict: '' });

const TARGET_LABEL: Record<string, string> = {
  novel: '作品', chapter: '章节', blog: '博客', thread: '帖子',
  post: '回复', comment: '评论', feed: '动态', forum: '论坛',
};
const SOURCE_LABEL: Record<string, string> = {
  badword: '违禁词', moderation: 'AI 审核', admin: '管理员', recycle: '内容封禁', ai_safety: 'AI 安全',
};
const STATUS_LABEL: Record<string, string> = { pending: '待处理', accepted: '申诉成立', rejected: '维持原处理' };

function targetLabel(t: string) { return TARGET_LABEL[t] || t; }
function sourceLabel(s: string) { return SOURCE_LABEL[s] || s || '—'; }
function statusLabel(s: string) { return STATUS_LABEL[s] || s; }
function statusType(s: string) { return s === 'accepted' ? 'success' : s === 'rejected' ? 'info' : 'warning'; }
function formatDate(s?: string) { return s ? new Date(s).toLocaleDateString('zh-CN') : '—'; }

async function load() {
  loading.value = true;
  try {
    const res = await adminApi.getAppeals(status.value || undefined);
    list.value = (res.data.data?.list || []) as AppealRow[];
  } catch { /* ignore */ }
  loading.value = false;
}

function openHandle(row: AppealRow) {
  current.value = row;
  handleForm.status = 'accepted';
  handleForm.verdict = '';
  showHandle.value = true;
}

async function submitHandle() {
  if (!current.value) return;
  saving.value = true;
  try {
    await adminApi.handleAppeal(current.value.id, {
      status: handleForm.status,
      verdict: handleForm.verdict.trim(),
    });
    ElMessage.success('复核已提交');
    showHandle.value = false;
    await load();
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '提交失败');
  } finally {
    saving.value = false;
  }
}

onMounted(load);
</script>

<style scoped>
.admin-page { --admin-content-max: 1200px; }
.admin-toolbar { display: flex; gap: 8px; align-items: center; margin-bottom: 12px; }
.review-reason { font-size: 0.88rem; line-height: 1.6; margin: 6px 0; word-break: break-all; }
.muted { color: var(--text-light); }
</style>
