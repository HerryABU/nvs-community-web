<template>
  <div class="admin-page">
    <AdminHeader title="外部依赖检测" subtitle="FFmpeg · 硬件隔离运行时 · 可执行程序自托管策略" :icon="Tools" />
    <div class="admin-page-body admin-panel">
      <!-- FFmpeg -->
      <div class="dep-card">
        <div class="dep-head">
          <h3>FFmpeg <span class="dep-sub">视频封面抽帧 / 时长解析</span></h3>
          <el-tag :type="ffmpeg.available ? 'success' : 'warning'" size="small">
            {{ ffmpeg.available ? '已就绪' : '未检测到' }}
          </el-tag>
        </div>
        <p v-if="ffmpeg.path" class="dep-path">{{ ffmpeg.path }}</p>
        <p v-if="ffmpeg.hint" class="dep-hint">{{ ffmpeg.hint }}</p>
        <div v-if="ffmpeg.hardening?.length" class="dep-hardening">
          <div class="dep-hardening-title">输入安全加固</div>
          <div v-for="(h, i) in ffmpeg.hardening" :key="i" class="dep-hardening-row">
            <span :class="ffmpeg.sandbox || i < 2 ? 'ok' : 'warn'">{{ ffmpeg.sandbox || i < 2 ? '✓' : '!' }}</span>
            <span>{{ h }}</span>
          </div>
        </div>
        <div class="dep-actions">
          <el-input v-model="ffmpegPath" size="small" clearable
            placeholder="FFmpeg 可执行文件路径（如 C:\ffmpeg\bin\ffmpeg.exe），留空则自动探测 PATH" />
          <el-button size="small" type="primary" plain :loading="savingFfmpeg" @click="saveFfmpegPath">保存并检测</el-button>
        </div>
        <p class="dep-hint">仅记录路径，不随发行包分发 FFmpeg 二进制（AGPL / LGPL 许可证边界）。</p>
      </div>

      <!-- 硬件隔离运行时 -->
      <div class="dep-card">
        <div class="dep-head">
          <h3>硬件隔离运行时 <span class="dep-sub">可执行程序自托管的安全边界</span></h3>
          <el-button size="small" :loading="probing" @click="refreshProbe">重新检测</el-button>
        </div>
        <p class="dep-hint" style="margin: 0 0 12px">
          平台不嵌入任何运行时二进制，只调用系统已安装的命令。下表为当前服务器的真实可用性（命令存在 + 关键前提满足）。
        </p>
        <el-table :data="isolation" v-loading="probing" style="width: 100%">
          <el-table-column label="运行时" min-width="160">
            <template #default="{ row }">
              {{ row.label }}
              <el-tag v-if="row.hard_boundary" size="small" type="success" effect="plain">安全边界</el-tag>
              <el-tag v-else size="small" type="info" effect="plain">仅供参考</el-tag>
            </template>
          </el-table-column>
          <el-table-column label="状态" width="100">
            <template #default="{ row }">
              <el-tag :type="row.available ? 'success' : 'info'" size="small">
                {{ row.available ? '已安装' : '未检测到' }}
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column label="版本" min-width="180" show-overflow-tooltip prop="version" />
          <el-table-column label="路径" min-width="180" show-overflow-tooltip prop="path" />
          <el-table-column label="可用性详情" min-width="280" show-overflow-tooltip prop="requirement" />
          <el-table-column label="说明" min-width="220" show-overflow-tooltip prop="note" />
          <template #empty><el-empty description="未探测到隔离运行时" /></template>
        </el-table>
        <p class="dep-hint">
          用户上传的不可信可执行程序若要由平台代跑，必须有 gVisor / Firecracker / Microsandbox 这类硬件或内核级隔离边界。
          WSL 与进程容器与宿主共享内核，不构成安全边界；Docker 仅作参考信息。
        </p>
      </div>

      <!-- 可执行程序策略 -->
      <div class="dep-card">
        <div class="dep-head">
          <h3>可执行程序自托管 <span class="dep-sub">html-wasm 不受影响</span></h3>
          <el-tag :type="policy.enabled ? 'success' : 'warning'" size="small">
            {{ policy.enabled ? '已开启' : '已关闭' }}
          </el-tag>
        </div>
        <el-alert :type="policy.enabled ? (policy.has_boundary ? 'success' : 'warning') : 'warning'"
          :closable="false" show-icon :title="policy.enabled ? '当前状态' : '已默认关闭'" :description="policy.reason" />
        <div class="dep-actions">
          <span class="dep-label">手动开启（风险自担）</span>
          <el-switch v-model="manualEnabled" :loading="savingPolicy" @change="savePolicy" />
        </div>
        <p class="dep-hint">
          未检测到隔离运行时时默认关闭，站长可手动开启。wasm 产物在浏览器沙箱执行，始终允许上传，不受此开关影响。
        </p>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, onMounted } from 'vue';
import { ElMessage } from 'element-plus';
import { Tools } from '@element-plus/icons-vue';
import AdminHeader from '@/components/admin/AdminHeader.vue';
import { adminApi } from '@/api/admin';

const ffmpeg = reactive<any>({ available: false, path: '', hint: '', configured: false });
const ffmpegPath = ref('');
const savingFfmpeg = ref(false);
const isolation = ref<any[]>([]);
const probing = ref(false);
const policy = reactive<any>({ enabled: false, has_boundary: false, manual_enabled: false, reason: '' });
const manualEnabled = ref(false);
const savingPolicy = ref(false);

async function load() {
  try {
    const res = await adminApi.getDependencies();
    const d = res.data.data || {};
    Object.assign(ffmpeg, d.ffmpeg || {});
    ffmpegPath.value = ffmpeg.configured ? (ffmpeg.path || '') : '';
    isolation.value = d.isolation || [];
    Object.assign(policy, d.exec_policy || {});
    manualEnabled.value = !!policy.manual_enabled;
  } catch { /* ignore */ }
}

async function saveFfmpegPath() {
  savingFfmpeg.value = true;
  try {
    const res = await adminApi.setFfmpegPath(ffmpegPath.value.trim());
    ElMessage[res.data.data?.available ? 'success' : 'warning'](res.data.data?.message || '已保存');
    await load();
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '保存失败');
  } finally { savingFfmpeg.value = false; }
}

async function refreshProbe() {
  probing.value = true;
  try {
    const res = await adminApi.refreshIsolationProbe();
    isolation.value = res.data.data?.isolation || [];
    Object.assign(policy, res.data.data?.exec_policy || {});
    manualEnabled.value = !!policy.manual_enabled;
    ElMessage.success('已重新检测');
  } catch { /* ignore */ }
  finally { probing.value = false; }
}

async function savePolicy(v: boolean) {
  savingPolicy.value = true;
  try {
    const res = await adminApi.setExecPolicy(v);
    Object.assign(policy, res.data.data?.exec_policy || {});
    ElMessage[policy.enabled ? 'success' : 'warning'](res.data.data?.message || '已更新');
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '保存失败');
    manualEnabled.value = !v;
  } finally { savingPolicy.value = false; }
}

onMounted(load);
</script>

<style scoped>
.dep-card { padding: 16px 18px; margin-bottom: 18px; border: 1px solid var(--border-color); border-radius: 10px; background: var(--bg-card); }
.dep-head { display: flex; justify-content: space-between; align-items: center; gap: 12px; margin-bottom: 12px; }
.dep-head h3 { margin: 0; font-size: 1rem; }
.dep-sub { font-size: 0.78rem; font-weight: normal; color: var(--text-muted); margin-left: 6px; }
.dep-path { font-family: monospace; font-size: 0.8rem; word-break: break-all; color: var(--text-color); }
.dep-hint { font-size: 0.78rem; color: var(--text-muted); line-height: 1.6; margin: 8px 0 0; }
.dep-actions { display: flex; align-items: center; gap: 10px; margin-top: 12px; }
.dep-label { font-size: 0.82rem; white-space: nowrap; }
.dep-hardening { margin-top: 12px; padding: 10px 12px; border-radius: var(--border-radius-md); background: var(--color-background-secondary); }
.dep-hardening-title { font-size: 0.82rem; font-weight: 500; margin-bottom: 6px; }
.dep-hardening-row { display: flex; gap: 8px; font-size: 0.78rem; line-height: 1.6; color: var(--color-text-secondary); }
.dep-hardening-row .ok { color: var(--color-text-success); flex-shrink: 0; }
.dep-hardening-row .warn { color: var(--color-text-warning); flex-shrink: 0; }
</style>
