<template>
  <div class="mon-wrap">
    <!-- 概览 -->
    <el-card shadow="never" class="mon-card">
      <template #header>
        <div class="mon-head">
          <div>
            <div class="mon-title">资源体检</div>
            <div class="mon-sub">流量上下行 · 应用数据占用 · 应用权限配置，逐项目检测</div>
          </div>
          <div class="mon-actions">
            <el-button size="small" :loading="loading" @click="load()">刷新</el-button>
            <el-button size="small" type="primary" :loading="refreshing" @click="onRecheck">重新检测</el-button>
          </div>
        </div>
      </template>

      <el-alert type="info" :closable="false" show-icon class="mon-notice">
        流量按项目分别统计，每天累计上传与下载量；体积和文件数是项目实际占用的磁盘大小。限额填 0 表示不限，
        「仅提醒」只在清单里标一下，「拦截」会让该项目超出后的访问被暂时拒绝。
      </el-alert>

      <el-row :gutter="12" class="mon-stats">
        <el-col :xs="12" :sm="8" :md="4"><el-statistic title="项目数" :value="summary.projects" /></el-col>
        <el-col :xs="12" :sm="8" :md="4"><el-statistic title="正常" :value="summary.ok" /></el-col>
        <el-col :xs="12" :sm="8" :md="4">
          <el-statistic title="需关注" :value="summary.warn" :value-style="{ color: 'var(--el-color-warning)' }" />
        </el-col>
        <el-col :xs="12" :sm="8" :md="4">
          <el-statistic title="已拦截" :value="summary.block" :value-style="{ color: 'var(--el-color-danger)' }" />
        </el-col>
        <el-col :xs="12" :sm="8" :md="4">
          <el-statistic title="今日流量" :value="trafficMB" :precision="2" suffix="MB" />
        </el-col>
        <el-col :xs="12" :sm="8" :md="4">
          <el-statistic title="总占用" :value="storageMB" :precision="2" suffix="MB" />
        </el-col>
      </el-row>
    </el-card>

    <!-- 列表 -->
    <el-card shadow="never" class="mon-card">
      <template #header>
        <div class="mon-head">
          <div class="mon-title">项目清单</div>
          <el-input v-model="keyword" placeholder="搜索项目名、代号或作者" clearable size="small" class="mon-search" />
        </div>
      </template>
      <el-table :data="filtered" v-loading="loading" stripe row-key="project_id" size="small">
        <el-table-column label="项目" min-width="170">
          <template #default="{ row }">
            <div class="mon-name">{{ row.name }}</div>
            <div class="mon-slug" :title="`${row.slug} · ${row.language}`">{{ row.slug }} · {{ row.language }}</div>
          </template>
        </el-table-column>
        <el-table-column label="作者" width="100" prop="owner_name" show-overflow-tooltip />
        <el-table-column label="状态" width="110">
          <template #default="{ row }">
            <el-tag size="small" :type="statusType(row.status)">{{ statusText(row.status) }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="今日上/下行" width="145">
          <template #default="{ row }">{{ mb(row.today_up) }} / {{ mb(row.today_down) }} MB</template>
        </el-table-column>
        <el-table-column label="占用" width="150">
          <template #default="{ row }">{{ mb(row.storage_bytes) }} MB · {{ row.storage_files }} 个文件</template>
        </el-table-column>
        <el-table-column label="限额" width="122">
          <template #default="{ row }">
            <el-tag v-if="hasLimit(row.limit)" size="small" :type="row.limit.enforce_mode === 'block' ? 'danger' : 'warning'">
              {{ row.limit.enforce_mode === 'block' ? '拦截' : row.limit.enforce_mode === 'off' ? '已关闭' : '仅提醒' }}
            </el-tag>
            <span v-else class="mon-muted">未设置</span>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="150" fixed="right">
          <template #default="{ row }">
            <el-button link type="primary" size="small" @click="openDetail(row)">体检详情</el-button>
            <el-button link type="primary" size="small" @click="openLimit(row)">限额</el-button>
          </template>
        </el-table-column>
      </el-table>
      <el-empty v-if="!loading && !filtered.length" description="还没有项目" />
    </el-card>

    <!-- 体检详情 -->
    <el-drawer v-model="detailOpen" title="项目体检" size="520px" append-to-body>
      <template v-if="detail">
        <div class="mon-detail-head">
          <div class="mon-name">{{ detail.name }}</div>
          <el-tag size="small" :type="statusType(detail.status)">{{ statusText(detail.status) }}</el-tag>
        </div>
        <div class="mon-slug">
          {{ detail.slug }} · {{ detail.owner_name || '未知作者' }} · {{ detail.visibility === 'public' ? '对外可见' : '仅内部' }}
        </div>

        <div class="mon-items">
          <div v-for="it in detail.items" :key="it.key" class="mon-item" :class="'is-' + it.status">
            <div class="mon-item-top">
              <span class="mon-item-label">{{ it.label }}</span>
              <el-tag size="small" :type="statusType(it.status)">{{ statusText(it.status) }}</el-tag>
            </div>
            <div class="mon-item-msg">{{ it.message }}</div>
          </div>
        </div>

        <div class="mon-section-title">用量与限额</div>
        <div v-for="m in detail.meters" :key="m.key" class="mon-meter">
          <div class="mon-meter-top">
            <span>{{ m.label }}</span>
            <span :class="{ 'is-over': m.exceeded }">
              {{ m.unit === 'bytes' ? mb(m.used) + ' MB' : m.used }}
              <span class="mon-muted">
                / {{ m.limit ? (m.unit === 'bytes' ? mb(m.limit) + ' MB' : m.limit) : '不限' }}
              </span>
            </span>
          </div>
          <el-progress
            :percentage="m.limit ? Math.min(m.percent, 100) : 0"
            :status="m.exceeded ? 'exception' : m.percent >= 80 ? 'warning' : undefined"
            :show-text="false"
            :stroke-width="6"
          />
        </div>

        <div class="mon-section-title">应用数据</div>
        <el-descriptions :column="1" border size="small">
          <el-descriptions-item label="占用体积">{{ mb(detail.storage_bytes) }} MB</el-descriptions-item>
          <el-descriptions-item label="文件数">{{ detail.storage_files }}</el-descriptions-item>
          <el-descriptions-item label="审核状态">{{ reviewText(detail.review_status) }}</el-descriptions-item>
          <el-descriptions-item label="代理路由">
            {{ detail.route_prefix || '未配置' }}
            <span class="mon-muted">（{{ detail.route_enabled ? '已启用' : '未启用' }}{{ detail.last_error ? ' · ' + detail.last_error : '' }}）</span>
          </el-descriptions-item>
        </el-descriptions>
      </template>
    </el-drawer>

    <!-- 限额配置 -->
    <el-dialog v-model="limitOpen" title="资源限额" width="520px" append-to-body>
      <el-form v-if="limitForm" label-width="130px" label-position="left">
        <el-form-item label="今日上行 (MB)">
          <el-input-number v-model="limitInput.dailyUpMB" :min="0" :step="10" controls-position="right" />
        </el-form-item>
        <el-form-item label="今日下行 (MB)">
          <el-input-number v-model="limitInput.dailyDownMB" :min="0" :step="10" controls-position="right" />
        </el-form-item>
        <el-form-item label="今日请求数">
          <el-input-number v-model="limitInput.dailyRequests" :min="0" :step="100" controls-position="right" />
        </el-form-item>
        <el-form-item label="本月上行 (MB)">
          <el-input-number v-model="limitInput.monthlyUpMB" :min="0" :step="100" controls-position="right" />
        </el-form-item>
        <el-form-item label="本月下行 (MB)">
          <el-input-number v-model="limitInput.monthlyDownMB" :min="0" :step="100" controls-position="right" />
        </el-form-item>
        <el-form-item label="占用体积上限 (MB)">
          <el-input-number v-model="limitInput.maxStorageMB" :min="0" :step="10" controls-position="right" />
        </el-form-item>
        <el-form-item label="文件数上限">
          <el-input-number v-model="limitInput.maxFileCount" :min="0" :step="10" controls-position="right" />
        </el-form-item>
        <el-form-item label="带宽上限 (KB/s)">
          <el-input-number v-model="limitInput.rateLimitKBPS" :min="0" :step="100" controls-position="right" />
          <span class="hint" style="margin-left: 8px; font-size: 0.78rem; color: var(--text-light)">0 = 不限；对响应体逐字节限速</span>
        </el-form-item>
        <el-form-item label="超额处理">
          <el-radio-group v-model="limitInput.enforceMode">
            <el-radio-button value="off">不检测</el-radio-button>
            <el-radio-button value="warn">仅提醒</el-radio-button>
            <el-radio-button value="block">拦截</el-radio-button>
          </el-radio-group>
        </el-form-item>
        <el-form-item label="备注">
          <el-input v-model="limitInput.note" maxlength="200" show-word-limit placeholder="例如：免费使用，超出请联系站长" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="limitOpen = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="saveLimit">保存</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted } from 'vue';
import { ElMessage } from 'element-plus';
import { selfhostApi, type ProjectHealth, type ProjectLimit, type HealthSummary } from '@/api/selfhost';

const loading = ref(false);
const refreshing = ref(false);
const saving = ref(false);
const items = ref<ProjectHealth[]>([]);
const summary = ref<HealthSummary>({
  projects: 0, ok: 0, warn: 0, block: 0,
  today_up: 0, today_down: 0, today_requests: 0, storage_used: 0, storage_cap: 0,
});
const keyword = ref('');

const detailOpen = ref(false);
const detail = ref<ProjectHealth | null>(null);

const limitOpen = ref(false);
const limitForm = ref<ProjectHealth | null>(null);

const limitInput = ref({
  projectId: 0,
  dailyUpMB: 0,
  dailyDownMB: 0,
  dailyRequests: 0,
  monthlyUpMB: 0,
  monthlyDownMB: 0,
  maxStorageMB: 0,
  maxFileCount: 0,
  rateLimitKBPS: 0,
  enforceMode: 'warn' as 'off' | 'warn' | 'block',
  note: '',
});

const mb = (n: number) => ((Number(n) || 0) / 1048576).toFixed(2);
const toMB = (bytes: number) => Math.round((Number(bytes) || 0) / 1048576);
const fromMB = (v: number) => Math.max(0, Math.round((Number(v) || 0) * 1048576));

const trafficMB = computed(() => (summary.value.today_up + summary.value.today_down) / 1048576);
const storageMB = computed(() => summary.value.storage_used / 1048576);

const filtered = computed(() => {
  const k = keyword.value.trim().toLowerCase();
  if (!k) return items.value;
  return items.value.filter((r) =>
    `${r.name} ${r.slug} ${r.owner_name}`.toLowerCase().includes(k),
  );
});

const statusType = (s: string) => (s === 'block' ? 'danger' : s === 'warn' ? 'warning' : 'success');
const statusText = (s: string) => (s === 'block' ? '已拦截' : s === 'warn' ? '需关注' : '正常');
const reviewText = (s: string) =>
  ({ draft: '草稿', pending: '审核中', approved: '已通过', rejected: '已驳回', suspended: '已停止' }[s] || s);

function hasLimit(l: ProjectLimit | undefined) {
  if (!l) return false;
  return (
    l.daily_up_bytes > 0 || l.daily_down_bytes > 0 ||
    l.monthly_up_bytes > 0 || l.monthly_down_bytes > 0 ||
    l.daily_requests > 0 || l.max_storage_bytes > 0 || l.max_file_count > 0
  );
}

async function load() {
  loading.value = true;
  try {
    const r = await selfhostApi.adminMonitor();
    items.value = r.data.data.items || [];
    summary.value = r.data.data.summary || summary.value;
    if (detail.value) {
      detail.value = items.value.find((x) => x.project_id === detail.value?.project_id) || detail.value;
    }
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '加载失败');
  } finally {
    loading.value = false;
  }
}

async function onRecheck() {
  refreshing.value = true;
  try {
    await selfhostApi.adminRefreshMonitor();
    await load();
    ElMessage.success('已重新检测');
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '检测失败');
  } finally {
    refreshing.value = false;
  }
}

function openDetail(row: ProjectHealth) {
  detail.value = row;
  detailOpen.value = true;
}

function openLimit(row: ProjectHealth) {
  limitForm.value = row;
  const l = row.limit || ({} as ProjectLimit);
  limitInput.value = {
    projectId: row.project_id,
    dailyUpMB: toMB(l.daily_up_bytes),
    dailyDownMB: toMB(l.daily_down_bytes),
    dailyRequests: l.daily_requests || 0,
    monthlyUpMB: toMB(l.monthly_up_bytes),
    monthlyDownMB: toMB(l.monthly_down_bytes),
    maxStorageMB: toMB(l.max_storage_bytes),
    maxFileCount: l.max_file_count || 0,
    rateLimitKBPS: l.rate_limit_kbps || 0,
    enforceMode: (l.enforce_mode as 'off' | 'warn' | 'block') || 'warn',
    note: l.note || '',
  };
  limitOpen.value = true;
}

async function saveLimit() {
  if (!limitForm.value) return;
  saving.value = true;
  try {
    const v = limitInput.value;
    await selfhostApi.adminSaveLimit({
      project_id: v.projectId,
      daily_up_bytes: fromMB(v.dailyUpMB),
      daily_down_bytes: fromMB(v.dailyDownMB),
      daily_requests: v.dailyRequests,
      monthly_up_bytes: fromMB(v.monthlyUpMB),
      monthly_down_bytes: fromMB(v.monthlyDownMB),
      max_storage_bytes: fromMB(v.maxStorageMB),
      max_file_count: v.maxFileCount,
      rate_limit_kbps: v.rateLimitKBPS,
      enforce_mode: v.enforceMode,
      note: v.note,
    });
    ElMessage.success('限额已保存');
    limitOpen.value = false;
    await load();
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '保存失败');
  } finally {
    saving.value = false;
  }
}

onMounted(load);
</script>

<style scoped>
.mon-wrap { padding: 16px; }
/* Element Plus 表格单元格默认 word-break:break-all + 换行，中文会被从字中间折断，
   导致状态标签和操作按钮竖排。这里统一按不换行处理，列宽已固定故不会溢出。 */
.mon-wrap :deep(.el-table .cell) { white-space: nowrap; word-break: normal; }
.mon-card { margin-bottom: 16px; }
.mon-head { display: flex; justify-content: space-between; align-items: center; gap: 12px; flex-wrap: wrap; }
.mon-title { font-size: 18px; font-weight: 700; }
.mon-sub { font-size: 12px; color: var(--el-text-color-secondary); margin-top: 2px; }
.mon-actions { display: flex; gap: 8px; }
.mon-notice { margin-bottom: 12px; }
.mon-stats { margin-bottom: 4px; }
.mon-search { max-width: 240px; }
.mon-name { font-weight: 600; }
.mon-slug { font-size: 12px; color: var(--el-text-color-secondary); margin-top: 2px; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.mon-muted { color: var(--el-text-color-placeholder); font-size: 12px; }
.mon-detail-head { display: flex; align-items: center; gap: 10px; }
.mon-items { margin: 16px 0; display: flex; flex-direction: column; gap: 8px; }
.mon-item { border-radius: 8px; padding: 10px 12px; border: 1px solid var(--el-border-color-light); background: var(--el-fill-color-lighter); }
.mon-item.is-warn { border-color: var(--el-color-warning-light-5); background: var(--el-color-warning-light-9); }
.mon-item.is-block { border-color: var(--el-color-danger-light-5); background: var(--el-color-danger-light-9); }
.mon-item-top { display: flex; justify-content: space-between; align-items: center; }
.mon-item-label { font-weight: 600; font-size: 13px; }
.mon-item-msg { font-size: 12px; color: var(--el-text-color-regular); margin-top: 4px; line-height: 1.6; }
.mon-section-title { font-size: 13px; font-weight: 700; margin: 16px 0 8px; }
.mon-meter { margin-bottom: 10px; }
.mon-meter-top { display: flex; justify-content: space-between; font-size: 12px; margin-bottom: 4px; }
.mon-meter-top .is-over { color: var(--el-color-danger); font-weight: 600; }
@media (max-width: 767px) {
  .mon-wrap { padding: 8px; }
  .mon-stats :deep(.el-col) { margin-bottom: 10px; }
  .mon-search { max-width: 100%; width: 100%; }
}
</style>
