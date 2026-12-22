<template>
  <div class="us-wrap">
    <el-card shadow="never">
      <template #header>
        <div class="us-head">
          <div class="us-title">自托管用量与空间隔离</div>
          <div class="us-head-actions">
            <el-button size="small" :loading="loading" @click="load()">刷新</el-button>
            <el-button size="small" @click="metricsDrawer = true">引擎指标</el-button>
          </div>
        </div>
      </template>
      <el-alert type="info" :closable="false" show-icon class="us-notice">
        流量按项目分别统计，每天累计上传与下载量；体积是源码包和可执行文件实际占用的磁盘大小。
      </el-alert>
      <el-row :gutter="12" class="us-stats">
        <el-col :span="6"><el-statistic title="项目数" :value="summary.projects" /></el-col>
        <el-col :span="6"><el-statistic title="总请求数" :value="summary.requests" /></el-col>
        <el-col :span="6"><el-statistic title="总流量 (MB)" :value="summary.trafficMB" :precision="2" /></el-col>
        <el-col :span="6"><el-statistic title="总占用 (MB)" :value="summary.storageMB" :precision="2" /></el-col>
      </el-row>
      <el-table :data="usage" v-loading="loading" stripe>
        <el-table-column label="项目" min-width="160">
          <template #default="{ row }">{{ row.name }}<div class="us-slug">{{ row.slug }}</div></template>
        </el-table-column>
        <el-table-column label="作者编号" width="100" prop="owner_id" />
        <el-table-column label="占用体积" width="130">
          <template #default="{ row }">{{ mb(row.storage_bytes) }} MB</template>
        </el-table-column>
        <el-table-column label="上行" width="120">
          <template #default="{ row }">{{ mb(row.bytes_up) }} MB</template>
        </el-table-column>
        <el-table-column label="下行" width="120">
          <template #default="{ row }">{{ mb(row.bytes_down) }} MB</template>
        </el-table-column>
        <el-table-column label="请求数" width="110" prop="requests" />
        <el-table-column v-if="!isMobile" label="统计天数" width="100" prop="days" />
      </el-table>
      <el-empty v-if="!loading && !usage.length" description="还没有项目" />
    </el-card>

    <el-card shadow="never" class="us-iso">
      <template #header><div class="us-title">空间隔离自检</div></template>
      <el-alert v-if="!issues.length" type="success" :closable="false" show-icon title="没有发现项目之间越权访问的问题" />
      <el-table v-else :data="issues" stripe size="small">
        <el-table-column label="项目" min-width="140" prop="name" />
        <el-table-column label="上游" min-width="220" prop="upstream" />
        <el-table-column label="问题" min-width="260" prop="reason" />
        <el-table-column label="级别" width="90">
          <template #default="{ row }"><el-tag size="small" :type="row.level === 'block' ? 'danger' : 'warning'">{{ row.level }}</el-tag></template>
        </el-table-column>
      </el-table>
    </el-card>

    <el-drawer v-model="metricsDrawer" title="隔离引擎指标" size="min(460px, 94vw)">
      <el-table :data="isoMetrics" stripe size="small">
        <el-table-column prop="name" label="指标" min-width="180" />
        <el-table-column prop="value" label="值" min-width="160" />
        <template #empty><el-empty description="暂无隔离指标（隔离引擎未启用或无采样）" :image-size="50" /></template>
      </el-table>
    </el-drawer>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted } from 'vue';
import { ElMessage } from 'element-plus';
import { useIsMobile } from '@/utils/mobile';
import { selfhostApi, type UsageRow, type IsolationIssue } from '@/api/selfhost';

const isMobile = useIsMobile();
const loading = ref(false);
const usage = ref<UsageRow[]>([]);
const issues = ref<IsolationIssue[]>([]);
const isoMetrics = ref<Record<string, any>[]>([]);
const metricsDrawer = ref(false);
const mb = (n: number) => ((Number(n) || 0) / 1048576).toFixed(2);

// 汇总统计：一眼看清整体规模，不必逐行心算。
const summary = computed(() => {
  let requests = 0;
  let traffic = 0;
  let storage = 0;
  for (const r of usage.value) {
    requests += Number(r.requests) || 0;
    traffic += (Number(r.bytes_up) || 0) + (Number(r.bytes_down) || 0);
    storage += Number(r.storage_bytes) || 0;
  }
  return {
    projects: usage.value.length,
    requests,
    trafficMB: traffic / 1048576,
    storageMB: storage / 1048576,
  };
});

async function load() {
  loading.value = true;
  try {
    const [u, i, m] = await Promise.all([
      selfhostApi.adminUsage(),
      selfhostApi.adminIsolation(),
      selfhostApi.adminIsoMetrics().catch(() => null),
    ]);
    usage.value = u.data.data.usage || [];
    issues.value = i.data.data.issues || [];
    isoMetrics.value = (m as any)?.data?.data?.metrics || [];
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '加载失败');
  } finally {
    loading.value = false;
  }
}
onMounted(load);
</script>

<style scoped>
.us-wrap { padding: 16px; }
.us-head { display: flex; justify-content: space-between; align-items: center; gap: 12px; }
.us-head-actions { display: flex; gap: 6px; flex-wrap: wrap; }
.us-title { font-size: 18px; font-weight: 700; }
.us-notice { margin-bottom: 12px; }
.us-stats { margin-bottom: 14px; }
.us-slug { font-size: 12px; color: var(--el-text-color-secondary); }
.us-iso { margin-top: 16px; }
@media (max-width: 767px) {
  .us-wrap { padding: 8px; }
  .us-stats :deep(.el-col) { margin-bottom: 10px; }
}
</style>
