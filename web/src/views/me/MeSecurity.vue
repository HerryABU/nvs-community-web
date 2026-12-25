<template>
  <div class="sec-page">
    <!-- 安全概览：不堆在表格里，独立摘要卡 -->
    <div class="sec-overview">
      <div class="sec-card">
        <div class="sec-card-label">登录记录</div>
        <div class="sec-card-value">{{ total }}</div>
        <div class="sec-card-sub">最近登录环境留痕</div>
      </div>
      <div class="sec-card" :class="{ 'is-warn': anomalyCount > 0 }">
        <div class="sec-card-label">异常登录</div>
        <div class="sec-card-value">{{ anomalyCount }}</div>
        <div class="sec-card-sub">新浏览器 / 系统 / 无历史日志</div>
      </div>
      <div class="sec-card sec-card-safe">
        <div class="sec-card-label">会话凭据</div>
        <div class="sec-card-value sec-card-tag">HttpOnly</div>
        <div class="sec-card-sub">SameSite=Lax · JS 不可读取令牌</div>
      </div>
    </div>

    <el-alert
      v-if="anomalyCount > 0"
      type="warning"
      show-icon
      :closable="false"
      class="sec-alert"
      title="检测到过异常登录环境"
      description="若下列记录中有您不认识的设备或地区，请立即修改密码并退出所有设备。"
    />

    <div class="sec-toolbar">
      <div class="sec-toolbar-title">登录记录</div>
      <div class="sec-toolbar-actions">
        <el-button size="small" :icon="Refresh" :loading="loading" @click="load()">刷新</el-button>
        <el-button size="small" type="danger" plain :icon="SwitchButton" :loading="loggingOut" @click="confirmLogoutAll()">
          退出所有设备
        </el-button>
      </div>
    </div>

    <el-table
      :data="items"
      v-loading="loading"
      stripe
      border
      class="sec-table"
      empty-text="暂无登录记录"
    >
      <el-table-column label="登录时间" width="168">
        <template #default="{ row }">{{ formatTime(row.created_at) }}</template>
      </el-table-column>
      <el-table-column label="方式" width="92">
        <template #default="{ row }">{{ methodLabel(row.method) }}</template>
      </el-table-column>
      <el-table-column label="浏览器 / 系统" min-width="215">
        <template #default="{ row }">{{ row.browser }} · {{ row.os }}</template>
      </el-table-column>
      <el-table-column label="设备" width="90">
        <template #default="{ row }">{{ deviceLabel(row.device_type) }}</template>
      </el-table-column>
      <el-table-column label="IP / 地区" min-width="180">
        <template #default="{ row }">
          <span>{{ row.ip || '—' }}</span>
          <span v-if="row.region" class="sec-region"> · {{ regionLabel(row.region) }}</span>
        </template>
      </el-table-column>
      <el-table-column label="风险" width="100" align="center">
        <template #default="{ row }">
          <el-tag v-if="row.risk_level === 'anomaly'" type="danger" size="small" effect="dark">异常</el-tag>
          <el-tag v-else-if="row.risk_level === 'suspicious'" type="warning" size="small">留意</el-tag>
          <el-tag v-else type="success" size="small" effect="plain">正常</el-tag>
        </template>
      </el-table-column>
      <el-table-column label="操作" width="86" align="center" fixed="right">
        <template #default="{ row }">
          <el-button link type="primary" size="small" @click="openDetail(row)">详情</el-button>
        </template>
      </el-table-column>
    </el-table>

    <div v-if="total > pageSize" class="sec-pager">
      <el-pagination
        background
        layout="prev, pager, next"
        :total="total"
        :current-page="page"
        :page-size="pageSize"
        @current-change="onPageChange"
      />
    </div>

    <!-- 单条登录详情抽屉：完整 UA、风险原因与自助处置 -->
    <el-drawer v-model="detailVisible" title="登录详情" size="440px" destroy-on-close>
      <div v-if="active" class="sec-detail">
        <div class="sec-detail-status">
          <el-tag v-if="active.risk_level === 'anomaly'" type="danger" effect="dark">异常登录</el-tag>
          <el-tag v-else-if="active.risk_level === 'suspicious'" type="warning">需留意</el-tag>
          <el-tag v-else type="success" effect="plain">正常环境</el-tag>
          <span class="sec-detail-time">{{ formatTime(active.created_at) }}</span>
        </div>

        <div v-if="reasons.length" class="sec-reasons">
          <div class="sec-reasons-title">判定原因</div>
          <div v-for="(r, i) in reasons" :key="i" class="sec-reason-item">• {{ r }}</div>
        </div>

        <el-descriptions :column="1" border size="small" class="sec-desc">
          <el-descriptions-item label="登录方式">{{ methodLabel(active.method) }}</el-descriptions-item>
          <el-descriptions-item label="浏览器">{{ active.browser || '未知' }}</el-descriptions-item>
          <el-descriptions-item label="操作系统">{{ active.os || '未知' }}</el-descriptions-item>
          <el-descriptions-item label="设备类型">{{ deviceLabel(active.device_type) }}</el-descriptions-item>
          <el-descriptions-item label="IP 地址">{{ active.ip || '未知' }}</el-descriptions-item>
          <el-descriptions-item label="归属地">{{ regionLabel(active.region) }}</el-descriptions-item>
          <el-descriptions-item label="设备指纹">已记录（不展示原文，防伪造）</el-descriptions-item>
          <el-descriptions-item label="User-Agent">
            <div class="sec-ua">{{ active.user_agent || '未提供' }}</div>
          </el-descriptions-item>
        </el-descriptions>

        <div v-if="active.risk_level !== 'normal'" class="sec-detail-actions">
          <el-button type="primary" plain @click="goSettings()">立即修改密码</el-button>
          <el-button type="danger" plain :loading="loggingOut" @click="confirmLogoutAll()">退出所有设备</el-button>
        </div>
      </div>
    </el-drawer>
  </div>
</template>

<script setup lang="ts">
import { ref, onMounted } from 'vue';
import { useRouter } from 'vue-router';
import { ElMessage, ElMessageBox } from 'element-plus';
import { Refresh, SwitchButton } from '@element-plus/icons-vue';
import { loginSecurityApi, parseReasons, type LoginRecordItem } from '@/api/auth/security';
import { useAuthStore } from '@/stores/auth';

const router = useRouter();
const authStore = useAuthStore();

const items = ref<LoginRecordItem[]>([]);
const total = ref(0);
const anomalyCount = ref(0);
const page = ref(1);
const pageSize = 20;
const loading = ref(false);
const loggingOut = ref(false);

const detailVisible = ref(false);
const active = ref<LoginRecordItem | null>(null);
const reasons = ref<string[]>([]);

const methodLabels: Record<string, string> = {
  password: '邮箱密码', phone: '手机验证码', wechat: '微信扫码', register: '注册登录',
};
const deviceLabels: Record<string, string> = {
  desktop: '桌面端', mobile: '手机', tablet: '平板', bot: '客户端', unknown: '未知',
};

function methodLabel(m: string) { return methodLabels[m] || m || '—'; }
function deviceLabel(d: string) { return deviceLabels[d] || d || '未知'; }
function regionLabel(r: string) {
  if (!r) return '未知';
  const parts = r.split('|').filter(Boolean);
  return parts.length > 1 ? `${parts[0]} · ${parts.slice(1).join(' ')}` : parts[0];
}

function formatTime(iso: string) {
  if (!iso) return '';
  const d = new Date(iso);
  const pad = (x: number) => String(x).padStart(2, '0');
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

async function load() {
  loading.value = true;
  try {
    const res = await loginSecurityApi.records(page.value, pageSize);
    if (res.data.code === 0) {
      const d = res.data.data;
      items.value = d.items || [];
      total.value = Number(d.total) || 0;
      anomalyCount.value = Number(d.anomaly_count) || 0;
    }
  } catch {
    ElMessage.error('加载登录记录失败');
  } finally {
    loading.value = false;
  }
}

function onPageChange(p: number) {
  page.value = p;
  load();
}

function openDetail(row: LoginRecordItem) {
  active.value = row;
  reasons.value = parseReasons(row.reasons);
  detailVisible.value = true;
}

function goSettings() {
  detailVisible.value = false;
  router.push('/settings');
}

async function confirmLogoutAll() {
  try {
    await ElMessageBox.confirm(
      '将撤销所有设备的登录会话，包括当前浏览器，之后需要重新登录。确定继续吗？',
      '退出所有设备',
      { type: 'warning', confirmButtonText: '确定退出', cancelButtonText: '取消' }
    );
  } catch {
    return;
  }
  loggingOut.value = true;
  try {
    const res = await loginSecurityApi.logoutAll();
    if (res.data.code === 0) {
      detailVisible.value = false;
      ElMessage.success('已退出所有设备');
      await authStore.logout();
    } else {
      ElMessage.error(res.data.message || '退出失败');
    }
  } catch {
    ElMessage.error('退出失败，请重试');
  } finally {
    loggingOut.value = false;
  }
}

onMounted(() => load());
</script>

<style scoped>
.sec-page { max-width: 1080px; margin: 0 auto; }
.sec-overview { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 14px; margin-bottom: 16px; }
.sec-card {
  padding: 18px 20px; border-radius: 12px;
  background: var(--bg-card); border: 1px solid var(--border-color);
}
.sec-card.is-warn { border-color: #f59e0b; background: rgba(245, 158, 11, 0.06); }
.sec-card-label { font-size: 0.82rem; color: var(--text-light); }
.sec-card-value { font-size: 1.8rem; font-weight: 700; color: var(--text-color); margin: 4px 0; }
.sec-card.is-warn .sec-card-value { color: #d97706; }
.sec-card-tag { font-size: 1.25rem; color: #059669; letter-spacing: 0.02em; }
.sec-card-sub { font-size: 0.75rem; color: var(--text-light); }
.sec-alert { margin-bottom: 16px; }
.sec-toolbar {
  display: flex; align-items: center; justify-content: space-between;
  margin-bottom: 12px; gap: 12px; flex-wrap: wrap;
}
.sec-toolbar-title { font-size: 1.05rem; font-weight: 600; color: var(--text-color); }
.sec-toolbar-actions { display: flex; gap: 8px; }
.sec-region { color: var(--text-light); font-size: 0.85rem; }
.sec-pager { display: flex; justify-content: center; margin-top: 16px; }
.sec-detail-status { display: flex; align-items: center; justify-content: space-between; margin-bottom: 16px; gap: 8px; }
.sec-detail-time { font-size: 0.82rem; color: var(--text-light); }
.sec-reasons {
  padding: 12px 14px; border-radius: 8px; margin-bottom: 16px;
  background: rgba(245, 158, 11, 0.08); border: 1px solid rgba(245, 158, 11, 0.3);
}
.sec-reasons-title { font-size: 0.85rem; font-weight: 600; color: #b45309; margin-bottom: 6px; }
.sec-reason-item { font-size: 0.85rem; color: var(--text-color); line-height: 1.7; }
.sec-ua { word-break: break-all; white-space: normal; font-size: 0.8rem; line-height: 1.5; }
.sec-detail-actions { display: flex; gap: 10px; margin-top: 18px; flex-wrap: wrap; }
:deep(.el-table .cell) { white-space: nowrap; word-break: normal; }

@media (max-width: 720px) {
  .sec-overview { grid-template-columns: 1fr; }
  .sec-card { padding: 14px 16px; }
}
</style>
