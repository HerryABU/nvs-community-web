<template>
  <div class="admin-page">
    <AdminHeader title="自动更新" subtitle="GitHub Release 检查 · SHA256 校验下载 · 替换并重启" :icon="Refresh" />
    <div class="admin-page-body admin-panel">
      <!-- 版本状态 -->
      <div class="dep-card">
        <div class="dep-head">
          <h3>版本状态 <span class="dep-sub">当前运行版本与最新 Release</span></h3>
          <el-tag :type="statusTag.type" size="small">{{ statusTag.text }}</el-tag>
        </div>
        <div class="ver-grid">
          <div class="ver-cell">
            <span class="ver-label">当前版本</span>
            <strong class="ver-value">v{{ status.current_version || '-' }}</strong>
          </div>
          <div class="ver-cell">
            <span class="ver-label">最新版本</span>
            <strong class="ver-value">v{{ status.latest_version || '未知' }}</strong>
          </div>
          <div class="ver-cell">
            <span class="ver-label">目标平台</span>
            <strong class="ver-value">{{ status.platform }} <span class="dep-sub">({{ status.asset_suffix }})</span></strong>
          </div>
          <div class="ver-cell">
            <span class="ver-label">上次检查</span>
            <strong class="ver-value">{{ formatTime(status.state?.last_check) }}</strong>
          </div>
        </div>
        <p v-if="status.state?.asset_name" class="dep-path">
          更新包：{{ status.state.asset_name }}（{{ formatSize(status.state.asset_size) }}）
        </p>
        <p v-if="status.state?.last_error" class="dep-hint err-text">最近错误：{{ status.state.last_error }}</p>
        <div v-if="status.state?.latest_notes" class="release-notes">
          <div class="dep-hardening-title">Release 说明</div>
          <pre>{{ status.state.latest_notes }}</pre>
          <el-link v-if="status.state.latest_url" :href="status.state.latest_url" target="_blank" type="primary" size="small">
            在 GitHub 查看该版本
          </el-link>
        </div>
        <div class="dep-actions">
          <el-button size="small" :loading="checking" @click="onCheckClick">立即检查</el-button>
          <el-button v-if="status.has_update && !status.pending_ready" size="small" type="primary"
            :loading="downloading" :disabled="!!status.state?.busy" @click="onDownloadClick">
            下载更新包
          </el-button>
          <el-button v-if="status.pending_ready" size="small" type="success" :disabled="!!status.state?.busy"
            @click="onApplyClick">
            应用并重启
          </el-button>
          <el-button v-if="status.has_update && !status.ignored" size="small" text type="info"
            @click="onDismissClick">
            忽略此版本
          </el-button>
        </div>
        <p v-if="status.state?.busy" class="dep-hint">当前任务：{{ status.state.busy }}（页面每 2 秒自动刷新）</p>
        <p v-if="status.has_update && status.pending_ready" class="dep-hint">
          更新包已通过 SHA256SUMS 校验并解压就绪。点击「应用并重启」后，服务端会优雅退出，由本地替换脚本备份旧程序、写入新版本并重新启动（约数秒）。
        </p>
        <p v-else-if="!status.can_self_update" class="dep-hint err-text">
          当前程序文件不可写或路径含特殊字符，无法自动替换；可手动下载 Release 压缩包替换后重启。
        </p>
      </div>

      <!-- 自动更新策略 -->
      <div class="dep-card">
        <div class="dep-head">
          <h3>自动更新策略 <span class="dep-sub">持久化在平台配置，无需改文件或重启</span></h3>
          <el-tag :type="form.enabled ? 'success' : 'info'" size="small">
            {{ form.enabled ? '自动检查已开启' : '自动检查已关闭' }}
          </el-tag>
        </div>
        <el-form label-width="130px" size="small" class="update-form">
          <el-form-item label="自动检查 Release">
            <el-switch v-model="form.enabled" />
            <span class="dep-hint" style="margin-left: 12px">启动 30 秒后首查，之后按间隔轮询 GitHub</span>
          </el-form-item>
          <el-form-item label="检查间隔（小时）">
            <el-input-number v-model="form.check_interval_hours" :min="1" :max="168" />
          </el-form-item>
          <el-form-item label="GitHub 仓库">
            <el-input v-model="form.repo" placeholder="HerryABU/nvs-community-web" />
          </el-form-item>
          <el-form-item label="API 镜像（可选）">
            <el-input v-model="form.api_base" placeholder="https://api.github.com" />
            <span class="dep-hint" style="margin-left: 12px">仅限 https 地址</span>
          </el-form-item>
          <el-form-item label="自动下载更新包">
            <el-switch v-model="form.auto_download" />
            <span class="dep-hint" style="margin-left: 12px">发现新版本后后台下载并校验 SHA256SUMS</span>
          </el-form-item>
          <el-form-item label="自动应用并重启">
            <el-switch v-model="form.auto_apply" />
            <span class="dep-hint warn-text" style="margin-left: 12px">
              高危：需先打开「自动下载」。开启后新版本就绪即自动替换二进制并重启服务，请确保有备份与进程守护。
            </span>
          </el-form-item>
          <el-form-item>
            <el-button type="primary" size="small" :loading="saving" @click="onSaveClick">保存策略</el-button>
          </el-form-item>
        </el-form>
        <p class="dep-hint">
          安全边界：只从 GitHub Releases 拉取与当前系统/架构匹配的官方单二进制包，强制核对同版本 SHA256SUMS，
          解压仅提取 nvs-server 可执行文件，不执行任何来自 Release 的脚本。建议在 systemd / Docker 之外自行备份 data 目录。
        </p>
      </div>

      <!-- 更新流水 -->
      <div class="dep-card">
        <div class="dep-head">
          <h3>更新流水 <span class="dep-sub">最近 20 条</span></h3>
        </div>
        <el-table :data="status.state?.history || []" size="small" style="width: 100%">
          <el-table-column label="时间" width="180" prop="time" />
          <el-table-column label="动作" width="130" prop="action" />
          <el-table-column label="版本" width="110" prop="version" />
          <el-table-column label="说明" min-width="280" prop="message" show-overflow-tooltip />
          <template #empty><el-empty description="尚无更新记录" /></template>
        </el-table>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, computed, onMounted, onUnmounted } from 'vue';
import { ElMessage, ElMessageBox } from 'element-plus';
import { Refresh } from '@element-plus/icons-vue';
import AdminHeader from '@/components/admin/AdminHeader.vue';
import { adminApi } from '@/api/admin';

const status = reactive<any>({
  current_version: '',
  latest_version: '',
  has_update: false,
  ignored: false,
  platform: '',
  asset_suffix: '',
  can_self_update: true,
  pending_ready: false,
  config: {},
  state: { history: [] },
});
const form = reactive({
  enabled: true,
  repo: 'HerryABU/nvs-community-web',
  api_base: 'https://api.github.com',
  check_interval_hours: 6,
  auto_download: false,
  auto_apply: false,
  ignore_version: '',
});
const checking = ref(false);
const downloading = ref(false);
const saving = ref(false);
let pollTimer: any = null;

const statusTag = computed(() => {
  if (status.state?.busy) return { type: 'warning', text: status.state.busy };
  if (status.state?.last_error) return { type: 'danger', text: '最近一次失败' };
  if (status.pending_ready) return { type: 'success', text: '待安装' };
  if (status.ignored) return { type: 'info', text: '已忽略' };
  if (status.has_update) return { type: 'warning', text: '发现新版本' };
  return { type: 'success', text: '已是最新' };
});

function applyData(data: any) {
  if (!data) return;
  Object.assign(status, data);
  const c = data.config || {};
  form.enabled = c.enabled !== false;
  form.repo = c.repo || 'HerryABU/nvs-community-web';
  form.api_base = c.api_base || 'https://api.github.com';
  form.check_interval_hours = c.check_interval_hours || 6;
  form.auto_download = !!c.auto_download;
  form.auto_apply = !!c.auto_apply;
  form.ignore_version = c.ignore_version || '';
}

async function loadStatus() {
  try {
    const res = await adminApi.getUpdateStatus();
    applyData(res.data.data);
    if (!status.latest_version && !status.state?.busy) {
      await onCheckClick();
    }
  } catch { /* AdminApiAlert 常驻展示接口异常 */ }
  schedulePoll();
}

function schedulePoll() {
  if (pollTimer) { clearInterval(pollTimer); pollTimer = null; }
  if (status.state?.busy) {
    pollTimer = setInterval(() => { void loadStatus(); }, 2000);
  }
}

async function onCheckClick() {
  checking.value = true;
  try {
    const res = await adminApi.checkUpdate();
    applyData(res.data.data);
    ElMessage[res.data.code === 0 ? 'success' : 'warning'](res.data.message || '检查完成');
  } catch {
    ElMessage.error('检查失败，请稍后重试');
  } finally {
    checking.value = false;
    schedulePoll();
  }
}

async function onDownloadClick() {
  downloading.value = true;
  try {
    const res = await adminApi.downloadUpdate();
    applyData(res.data.data);
    ElMessage.success(res.data.message || '已开始下载');
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '下载失败');
  } finally {
    downloading.value = false;
    schedulePoll();
  }
}

async function doApply() {
  try {
    await adminApi.applyUpdate(status.latest_version);
    ElMessage.success('替换脚本已启动，服务即将重启');
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '应用失败');
  }
}

async function onApplyClick() {
  try {
    await ElMessageBox.confirm(
      `即将用 v${status.latest_version} 替换当前 v${status.current_version} 并重启服务，期间站点会短暂不可用。确认继续？`,
      '确认应用更新',
      { type: 'warning', confirmButtonText: '立即更新', cancelButtonText: '取消' },
    );
    await doApply();
  } catch { /* 用户取消 */ }
}

async function onDismissClick() {
  try {
    const res = await adminApi.dismissUpdate(status.latest_version);
    applyData({ ...status, config: res.data.data?.config });
    ElMessage.success('已忽略该版本');
  } catch { /* ignore */ }
}

async function onSaveClick() {
  saving.value = true;
  try {
    const res = await adminApi.saveUpdateConfig({ ...form });
    applyData({ ...status, config: res.data.data?.config });
    ElMessage.success('自动更新策略已保存');
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '保存失败');
  } finally {
    saving.value = false;
  }
}

function formatTime(raw?: string) {
  if (!raw) return '从未';
  const d = new Date(raw);
  return isNaN(d.getTime()) ? raw : d.toLocaleString('zh-CN');
}

function formatSize(bytes?: number) {
  if (!bytes || bytes <= 0) return '-';
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${(bytes / 1024 / 1024).toFixed(1)} MB`;
}

onMounted(loadStatus);
onUnmounted(() => { if (pollTimer) clearInterval(pollTimer); });
</script>

<style scoped>
.dep-card {
  padding: 20px;
  border: 1px solid var(--border-color, #e5e7eb);
  border-radius: 12px;
  margin-bottom: 16px;
  background: var(--card-bg, #fff);
}
.dep-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 12px;
}
.dep-head h3 {
  margin: 0;
  font-size: 1rem;
  font-weight: 600;
}
.dep-sub {
  font-size: 0.8rem;
  font-weight: 400;
  color: var(--text-light, #888);
}
.dep-path {
  margin: 8px 0;
  font-family: monospace;
  font-size: 0.82rem;
  color: var(--text-light, #666);
  word-break: break-all;
}
.dep-hint {
  margin: 8px 0 0;
  font-size: 0.8rem;
  color: var(--text-light, #888);
  line-height: 1.6;
}
.err-text { color: var(--el-color-danger); }
.warn-text { color: var(--el-color-warning); }
.dep-hardening-title {
  font-size: 0.82rem;
  font-weight: 600;
  margin-bottom: 6px;
}
.dep-actions {
  display: flex;
  gap: 10px;
  flex-wrap: wrap;
  margin-top: 14px;
}
.ver-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(180px, 1fr));
  gap: 12px;
}
.ver-cell {
  padding: 12px 14px;
  border-radius: 8px;
  background: var(--bg-subtle, rgba(127, 127, 127, 0.06));
  display: flex;
  flex-direction: column;
  gap: 4px;
}
.ver-label {
  font-size: 0.78rem;
  color: var(--text-light, #888);
}
.ver-value {
  font-size: 1rem;
  word-break: break-all;
}
.release-notes {
  margin-top: 14px;
  padding: 12px;
  border-radius: 8px;
  background: var(--bg-subtle, rgba(127, 127, 127, 0.06));
}
.release-notes pre {
  margin: 0 0 8px;
  white-space: pre-wrap;
  word-break: break-word;
  font-size: 0.8rem;
  max-height: 180px;
  overflow: auto;
}
.dep-card :deep(.el-table .cell) {
  white-space: nowrap;
  word-break: normal;
}
</style>
