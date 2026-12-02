<template>
  <div class="admin-page">
    <AdminHeader title="自托管安全扫描" subtitle="上传恶意指令检测 · 自动关停 · 警台告警 · 用户封禁" :icon="Lock" />
    <div class="admin-page-body admin-panel">
      <div class="admin-toolbar">
        <el-select v-model="verdict" size="small" clearable placeholder="全部结论" style="width: 150px">
          <el-option label="通过" value="clean" />
          <el-option label="告警" value="warn" />
          <el-option label="已阻断" value="blocked" />
          <el-option label="跳过" value="skipped" />
        </el-select>
        <el-button size="small" @click="load" :loading="loading">刷新</el-button>
      </div>

      <el-table :data="filtered" v-loading="loading" style="width: 100%">
        <el-table-column label="结论" width="100">
          <template #default="{ row }">
            <el-tag :type="verdictType(row.verdict)" size="small">{{ verdictLabel(row.verdict) }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="项目" width="100" prop="project_id" />
        <el-table-column label="用户" width="100" prop="user_id" />
        <el-table-column label="文件" min-width="180" show-overflow-tooltip prop="file_name" />
        <el-table-column label="类型" width="80" prop="kind" />
        <el-table-column label="命中详情" min-width="260" show-overflow-tooltip>
          <template #default="{ row }">{{ row.threats || row.warnings || row.detail || '—' }}</template>
        </el-table-column>
        <el-table-column label="时间" width="150">
          <template #default="{ row }">{{ fmt(row.created_at) }}</template>
        </el-table-column>
        <el-table-column label="操作" width="110" fixed="right">
          <template #default="{ row }">
            <el-button v-if="row.verdict === 'blocked'" size="small" type="danger" text
              @click="banUser(row.user_id)">封禁用户</el-button>
          </template>
        </el-table-column>
        <template #empty><el-empty description="暂无扫描记录" /></template>
      </el-table>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted } from 'vue';
import { ElMessage, ElMessageBox } from 'element-plus';
import { Lock } from '@element-plus/icons-vue';
import AdminHeader from '@/components/admin/AdminHeader.vue';
import { selfhostApi } from '@/api/selfhost';

interface ScanRow {
  id: number; project_id: number; user_id: number; file_name: string;
  kind: string; verdict: string; threats: string; warnings: string;
  detail: string; created_at: string;
}
const list = ref<ScanRow[]>([]);
const loading = ref(false);
const verdict = ref('');
const filtered = computed(() => verdict.value ? list.value.filter(r => r.verdict === verdict.value) : list.value);

const VERDICT_LABEL: Record<string, string> = {
  clean: '通过', warn: '告警', blocked: '已阻断', skipped: '跳过',
};
function verdictLabel(v: string) { return VERDICT_LABEL[v] || v; }
function verdictType(v: string) {
  return v === 'blocked' ? 'danger' : v === 'warn' ? 'warning' : v === 'clean' ? 'success' : 'info';
}
function fmt(s?: string) { return s ? new Date(s).toLocaleString('zh-CN') : '—'; }

async function load() {
  loading.value = true;
  try {
    const res = await selfhostApi.adminScans();
    list.value = (res.data.data?.items || []) as ScanRow[];
  } catch { /* ignore */ }
  loading.value = false;
}

async function banUser(uid: number) {
  try {
    await ElMessageBox.confirm(
      `封禁用户 #${uid} 的自托管功能？该用户将无法创建项目或上传文件。`,
      '封禁用户', { type: 'warning', confirmButtonText: '确认封禁', cancelButtonText: '取消' },
    );
  } catch { return; }
  try {
    await selfhostApi.adminBanUser(uid, { banned: true, reason: '自托管上传命中恶意指令' });
    ElMessage.success('已封禁');
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '封禁失败');
  }
}

onMounted(load);
</script>

<style scoped>
.admin-toolbar { display: flex; gap: 8px; align-items: center; margin-bottom: 12px; }
</style>
