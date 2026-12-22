<template>
  <div class="admin-page">
    <AdminHeader
      title="VIP 作者申请与财务审核"
      subtitle="作者身份升级申请 · 法币收益与提现审核（与代币两套账目）"
      :icon="Medal"
    />
    <div class="admin-page-body">
      <div class="fin-cards">
        <div class="fin-card"><span>累计作者收益</span><strong>¥ {{ fmt(finance.total_earnings) }}</strong></div>
        <div class="fin-card"><span>待审提现</span><strong>¥ {{ fmt(finance.pending_withdraws) }}</strong></div>
        <div class="fin-card"><span>已打款</span><strong>¥ {{ fmt(finance.paid_withdraws) }}</strong></div>
        <div class="fin-card"><span>平台分成（10%）</span><strong>¥ {{ fmt(finance.platform_fee) }}</strong></div>
      </div>

      <div class="admin-panel">
        <SectionHeader title="VIP 作者申请" subtitle="认证作者提交申请，批准后将角色升级为 vip_author" :icon="'🪪'" gradient="purple" />
        <StateBlock v-if="loading" state="loading" skeleton="table" :rows="4" />
        <StateBlock
          v-else-if="!vipApps.length"
          state="empty"
          skeleton="table"
          empty-title="暂无 VIP 申请"
          description="认证作者提交申请后会显示在这里"
        />
        <el-table v-else :data="vipApps" size="small">
          <el-table-column prop="id" label="ID" width="70" />
          <el-table-column label="申请人" width="150">
            <template #default="{ row }">{{ row.user?.nickname || row.user?.username || `#${row.user_id}` }}</template>
          </el-table-column>
          <el-table-column prop="reason" label="申请理由" min-width="220" show-overflow-tooltip />
          <el-table-column label="状态" width="100">
            <template #default="{ row }">
              <el-tag :type="vipStatusType(row.status)" size="small">{{ vipStatusLabel(row.status) }}</el-tag>
            </template>
          </el-table-column>
          <el-table-column label="提交时间" width="170">
            <template #default="{ row }">{{ fmtTime(row.created_at) }}</template>
          </el-table-column>
          <el-table-column label="操作" width="160" fixed="right">
            <template #default="{ row }">
              <template v-if="row.status === 'pending'">
                <el-button size="small" text type="success" :loading="actingId === `vip-${row.id}`" @click="reviewVip(row.id, 'approve')">批准</el-button>
                <el-button size="small" text type="danger" :loading="actingId === `vip-${row.id}`" @click="reviewVip(row.id, 'reject')">驳回</el-button>
              </template>
              <span v-else class="muted small">已处理</span>
            </template>
          </el-table-column>
          <template #empty><el-empty description="暂无 VIP 申请" :image-size="60" /></template>
        </el-table>
      </div>

      <div class="admin-panel">
        <SectionHeader title="提现申请" subtitle="可提现余额 = 累计收益 − 待审/已打款提现；驳回后额度自动释放" :icon="'💰'" gradient="amber" />
        <StateBlock v-if="loading" state="loading" skeleton="table" :rows="4" />
        <StateBlock
          v-else-if="!withdrawals.length"
          state="empty"
          skeleton="table"
          empty-title="暂无提现申请"
          description="作者发起提现后会显示在这里"
        />
        <el-table v-else :data="withdrawals" size="small">
          <el-table-column prop="id" label="ID" width="70" />
          <el-table-column label="申请人" width="150">
            <template #default="{ row }">{{ row.user?.nickname || row.user?.username || `#${row.user_id}` }}</template>
          </el-table-column>
          <el-table-column label="金额" width="110">
            <template #default="{ row }">¥ {{ fmt(row.amount) }}</template>
          </el-table-column>
          <el-table-column prop="method" label="收款方式" width="120" />
          <el-table-column prop="account" label="收款账号" min-width="160" show-overflow-tooltip />
          <el-table-column label="状态" width="100">
            <template #default="{ row }">
              <el-tag :type="wdStatusType(row.status)" size="small">{{ wdStatusLabel(row.status) }}</el-tag>
            </template>
          </el-table-column>
          <el-table-column label="申请时间" width="170">
            <template #default="{ row }">{{ fmtTime(row.created_at) }}</template>
          </el-table-column>
          <el-table-column label="操作" width="210" fixed="right">
            <template #default="{ row }">
              <template v-if="row.status !== 'paid' && row.status !== 'rejected'">
                <el-button v-if="row.status === 'pending'" size="small" text type="primary" :loading="actingId === `wd-${row.id}`" @click="reviewWithdraw(row.id, 'approve')">通过</el-button>
                <el-button size="small" text type="success" :loading="actingId === `wd-${row.id}`" @click="reviewWithdraw(row.id, 'paid')">标记已打款</el-button>
                <el-button size="small" text type="danger" :loading="actingId === `wd-${row.id}`" @click="reviewWithdraw(row.id, 'reject')">驳回</el-button>
              </template>
              <span v-else class="muted small">已结案</span>
            </template>
          </el-table-column>
          <template #empty><el-empty description="暂无提现申请" :image-size="60" /></template>
        </el-table>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, onMounted } from 'vue';
import { ElMessage } from 'element-plus';
import { Medal } from '@element-plus/icons-vue';
import AdminHeader from '@/components/admin/AdminHeader.vue';
import SectionHeader from '@/components/common/SectionHeader.vue';
import StateBlock from '@/components/common/StateBlock.vue';
import { adminApi } from '@/api/admin';

interface VipApp {
  id: number;
  user_id: number;
  user?: { nickname?: string; username?: string };
  status: string;
  reason: string;
  created_at: string;
}
interface Withdrawal {
  id: number;
  user_id: number;
  user?: { nickname?: string; username?: string };
  amount: number;
  method: string;
  account: string;
  status: string;
  created_at: string;
}

const loading = ref(false);
const actingId = ref('');
const vipApps = ref<VipApp[]>([]);
const withdrawals = ref<Withdrawal[]>([]);
const finance = reactive({ total_earnings: 0, pending_withdraws: 0, paid_withdraws: 0, platform_fee: 0 });

function fmt(n: number) { return Number(n || 0).toFixed(2); }
function fmtTime(s: string) {
  if (!s) return '-';
  return s.replace('T', ' ').slice(0, 19);
}
function vipStatusType(s: string) {
  return s === 'approved' ? 'success' : s === 'rejected' ? 'danger' : 'warning';
}
function vipStatusLabel(s: string) {
  return s === 'approved' ? '已批准' : s === 'rejected' ? '已驳回' : '待审核';
}
function wdStatusType(s: string) {
  return s === 'paid' ? 'success' : s === 'rejected' ? 'danger' : s === 'approved' ? 'primary' : 'warning';
}
function wdStatusLabel(s: string) {
  return s === 'paid' ? '已打款' : s === 'rejected' ? '已驳回' : s === 'approved' ? '待打款' : '待审核';
}

async function loadAll() {
  loading.value = true;
  try {
    const [apps, wds, fin] = await Promise.all([
      adminApi.getVipApplications(),
      adminApi.getWithdrawals(),
      adminApi.getFinance(),
    ]);
    vipApps.value = (apps as any)?.data?.data || [];
    withdrawals.value = (wds as any)?.data?.data || [];
    Object.assign(finance, (fin as any)?.data?.data || {});
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '加载失败');
  } finally {
    loading.value = false;
  }
}

async function reviewVip(id: number, action: 'approve' | 'reject') {
  actingId.value = `vip-${id}`;
  try {
    if (action === 'approve') await adminApi.approveVip(id);
    else await adminApi.rejectVip(id);
    ElMessage.success(action === 'approve' ? '已批准' : '已驳回');
    await loadAll();
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '操作失败');
  } finally {
    actingId.value = '';
  }
}

async function reviewWithdraw(id: number, action: 'approve' | 'paid' | 'reject') {
  actingId.value = `wd-${id}`;
  try {
    await adminApi.reviewWithdrawal(id, action);
    ElMessage.success('审核已保存');
    await loadAll();
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '操作失败');
  } finally {
    actingId.value = '';
  }
}

onMounted(loadAll);
</script>

<style scoped>
.admin-page-body { display: flex; flex-direction: column; gap: 16px; }
.fin-cards { display: grid; grid-template-columns: repeat(auto-fit, minmax(180px, 1fr)); gap: 12px; }
.fin-card {
  background: var(--el-bg-color, #fff);
  border: 1px solid var(--el-border-color-lighter, #ebeef5);
  border-radius: 10px;
  padding: 14px 16px;
  display: flex; flex-direction: column; gap: 6px;
}
.fin-card span { font-size: 0.78rem; color: var(--text-muted); }
.fin-card strong { font-size: 1.25rem; color: var(--text-color); }
.admin-panel {
  background: var(--el-bg-color, #fff);
  border: 1px solid var(--el-border-color-lighter, #ebeef5);
  border-radius: 12px;
  padding: 14px 16px;
}
:deep(.el-table .cell) { white-space: nowrap; word-break: normal; }
</style>
