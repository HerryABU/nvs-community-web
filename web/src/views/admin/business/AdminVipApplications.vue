<template>
  <div class="admin-page">
    <AdminHeader
      title="VIP 作者申请与财务审核"
      subtitle="作者身份升级申请 · 法币收益与提现审核（与代币两套账目）"
      :icon="Medal"
    />
    <div class="admin-page-body">
      <!-- 概览：紧凑指标条，一眼看清资金盘子，不占主视觉 -->
      <div class="fin-strip">
        <div class="fin-item"><span>累计收益</span><strong>¥ {{ fmt(finance.total_earnings) }}</strong></div>
        <div class="fin-item"><span>待审提现</span><strong class="warn">¥ {{ fmt(finance.pending_withdraws) }}</strong></div>
        <div class="fin-item"><span>已打款</span><strong>¥ {{ fmt(finance.paid_withdraws) }}</strong></div>
        <div class="fin-item"><span>平台分成 10%</span><strong>¥ {{ fmt(finance.platform_fee) }}</strong></div>
      </div>

      <!-- 分区切换：审核队列与财务概览互不干扰，避免一页堆三张表 -->
      <el-tabs v-model="tab" class="review-tabs" @tab-change="onTabChange">
        <el-tab-pane name="vip">
          <template #label>
            <span>VIP 申请 <el-badge v-if="pendingVipCount" :value="pendingVipCount" class="tab-badge" /></span>
          </template>
          <div class="pane-intro">
            <h3>作者身份申请</h3>
            <p>认证作者提交申请，批准后将角色升级为 VIP 作者；驳回后可重新提交。</p>
          </div>
          <StateBlock v-if="loading" state="loading" skeleton="table" :rows="4" />
          <StateBlock
            v-else-if="!vipApps.length"
            state="empty"
            skeleton="table"
            title="暂无 VIP 申请"
            description="认证作者提交申请后会显示在这里"
          />
          <el-table v-else :data="vipApps" size="small" stripe>
            <el-table-column label="申请人" min-width="150">
              <template #default="{ row }">{{ userName(row.user, row.user_id) }}</template>
            </el-table-column>
            <el-table-column prop="reason" label="申请理由" min-width="240" show-overflow-tooltip />
            <el-table-column label="状态" width="100">
              <template #default="{ row }"><el-tag :type="vipStatusType(row.status)" size="small">{{ vipStatusLabel(row.status) }}</el-tag></template>
            </el-table-column>
            <el-table-column label="提交时间" width="170">
              <template #default="{ row }">{{ fmtTime(row.created_at) }}</template>
            </el-table-column>
            <el-table-column label="操作" width="150" fixed="right">
              <template #default="{ row }">
                <el-button size="small" text type="primary" @click="openVipDetail(row)">详情</el-button>
                <template v-if="row.status === 'pending'">
                  <el-button size="small" text type="success" :loading="actingId === `vip-${row.id}`" @click="reviewVip(row.id, 'approve')">批准</el-button>
                  <el-button size="small" text type="danger" :loading="actingId === `vip-${row.id}`" @click="reviewVip(row.id, 'reject')">驳回</el-button>
                </template>
              </template>
            </el-table-column>
            <template #empty><el-empty description="暂无 VIP 申请" :image-size="60" /></template>
          </el-table>
        </el-tab-pane>

        <el-tab-pane name="withdraw">
          <template #label>
            <span>提现审核 <el-badge v-if="pendingWdCount" :value="pendingWdCount" class="tab-badge" /></span>
          </template>
          <div class="pane-intro">
            <h3>提现申请</h3>
            <p>可提现余额 = 累计收益 − 待审/已打款提现；驳回后额度自动释放。</p>
          </div>
          <StateBlock v-if="loading" state="loading" skeleton="table" :rows="4" />
          <StateBlock
            v-else-if="!withdrawals.length"
            state="empty"
            skeleton="table"
            title="暂无提现申请"
            description="作者发起提现后会显示在这里"
          />
          <el-table v-else :data="withdrawals" size="small" stripe>
            <el-table-column label="申请人" min-width="140">
              <template #default="{ row }">{{ userName(row.user, row.user_id) }}</template>
            </el-table-column>
            <el-table-column label="金额" width="110">
              <template #default="{ row }">¥ {{ fmt(row.amount) }}</template>
            </el-table-column>
            <el-table-column prop="method" label="方式" width="100" />
            <el-table-column label="状态" width="100">
              <template #default="{ row }"><el-tag :type="wdStatusType(row.status)" size="small">{{ wdStatusLabel(row.status) }}</el-tag></template>
            </el-table-column>
            <el-table-column label="申请时间" width="170">
              <template #default="{ row }">{{ fmtTime(row.created_at) }}</template>
            </el-table-column>
            <el-table-column label="操作" width="170" fixed="right">
              <template #default="{ row }">
                <el-button size="small" text type="primary" @click="openWdDetail(row)">详情</el-button>
                <template v-if="row.status !== 'paid' && row.status !== 'rejected'">
                  <el-button v-if="row.status === 'pending'" size="small" text type="success" :loading="actingId === `wd-${row.id}`" @click="reviewWithdraw(row.id, 'approve')">通过</el-button>
                  <el-button size="small" text :loading="actingId === `wd-${row.id}`" @click="reviewWithdraw(row.id, 'paid')">已打款</el-button>
                </template>
              </template>
            </el-table-column>
            <template #empty><el-empty description="暂无提现申请" :image-size="60" /></template>
          </el-table>
        </el-tab-pane>

        <el-tab-pane name="finance">
          <div class="pane-intro">
            <h3>财务说明</h3>
            <p>作者收益（法币）与站内代币是两套独立账目；平台分成按累计收益的 10% 计算，仅作对账参考。</p>
          </div>
          <el-descriptions :column="2" border size="small" class="fin-desc">
            <el-descriptions-item label="累计作者收益">¥ {{ fmt(finance.total_earnings) }}</el-descriptions-item>
            <el-descriptions-item label="平台分成（10%）">¥ {{ fmt(finance.platform_fee) }}</el-descriptions-item>
            <el-descriptions-item label="待审核提现">¥ {{ fmt(finance.pending_withdraws) }}</el-descriptions-item>
            <el-descriptions-item label="已打款提现">¥ {{ fmt(finance.paid_withdraws) }}</el-descriptions-item>
            <el-descriptions-item label="注册用户数">{{ finance.user_count || 0 }}</el-descriptions-item>
            <el-descriptions-item label="账目口径">收益表 + 提现申请表，append-only 流水</el-descriptions-item>
          </el-descriptions>
        </el-tab-pane>
      </el-tabs>
    </div>

    <!-- 详情抽屉：长理由与收款账号不在列表里铺开，点击才展开 -->
    <el-drawer v-model="vipDrawer" title="VIP 申请详情" size="min(480px, 92vw)">
      <template v-if="vipCurrent">
        <el-descriptions :column="1" border size="small">
          <el-descriptions-item label="申请人">{{ userName(vipCurrent.user, vipCurrent.user_id) }}</el-descriptions-item>
          <el-descriptions-item label="状态">{{ vipStatusLabel(vipCurrent.status) }}</el-descriptions-item>
          <el-descriptions-item label="提交时间">{{ fmtTime(vipCurrent.created_at) }}</el-descriptions-item>
          <el-descriptions-item label="审核时间">{{ fmtTime(vipCurrent.reviewed_at) }}</el-descriptions-item>
        </el-descriptions>
        <h4 class="drawer-sub">申请理由</h4>
        <p class="drawer-text">{{ vipCurrent.reason || '（未填写）' }}</p>
        <template v-if="vipCurrent.status === 'pending'">
          <el-button type="success" :loading="actingId === `vip-${vipCurrent.id}`" @click="reviewVip(vipCurrent.id, 'approve')">批准</el-button>
          <el-button type="danger" :loading="actingId === `vip-${vipCurrent.id}`" @click="reviewVip(vipCurrent.id, 'reject')">驳回</el-button>
        </template>
      </template>
    </el-drawer>

    <el-drawer v-model="wdDrawer" title="提现申请详情" size="min(480px, 92vw)">
      <template v-if="wdCurrent">
        <el-descriptions :column="1" border size="small">
          <el-descriptions-item label="申请人">{{ userName(wdCurrent.user, wdCurrent.user_id) }}</el-descriptions-item>
          <el-descriptions-item label="金额">¥ {{ fmt(wdCurrent.amount) }}</el-descriptions-item>
          <el-descriptions-item label="收款方式">{{ wdCurrent.method || '—' }}</el-descriptions-item>
          <el-descriptions-item label="收款账号">{{ wdCurrent.account || '—' }}</el-descriptions-item>
          <el-descriptions-item label="状态">{{ wdStatusLabel(wdCurrent.status) }}</el-descriptions-item>
          <el-descriptions-item label="申请时间">{{ fmtTime(wdCurrent.created_at) }}</el-descriptions-item>
        </el-descriptions>
        <template v-if="wdCurrent.status !== 'paid' && wdCurrent.status !== 'rejected'">
          <div class="drawer-actions">
            <el-button v-if="wdCurrent.status === 'pending'" type="primary" :loading="actingId === `wd-${wdCurrent.id}`" @click="reviewWithdraw(wdCurrent.id, 'approve')">通过</el-button>
            <el-button type="success" :loading="actingId === `wd-${wdCurrent.id}`" @click="reviewWithdraw(wdCurrent.id, 'paid')">标记已打款</el-button>
            <el-button type="danger" plain :loading="actingId === `wd-${wdCurrent.id}`" @click="reviewWithdraw(wdCurrent.id, 'reject')">驳回</el-button>
          </div>
          <p class="drawer-hint">驳回后该笔金额自动释放回作者可提现余额。</p>
        </template>
      </template>
    </el-drawer>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, computed, onMounted } from 'vue';
import { ElMessage } from 'element-plus';
import { Medal } from '@element-plus/icons-vue';
import AdminHeader from '@/components/admin/AdminHeader.vue';
import StateBlock from '@/components/common/StateBlock.vue';
import { adminApi } from '@/api/admin';

interface VipApp {
  id: number; user_id: number; user?: { nickname?: string; username?: string };
  status: string; reason: string; created_at: string; reviewed_at?: string;
}
interface Withdrawal {
  id: number; user_id: number; user?: { nickname?: string; username?: string };
  amount: number; method: string; account: string; status: string; created_at: string;
}

const tab = ref('vip');
const loading = ref(false);
const actingId = ref('');
const vipApps = ref<VipApp[]>([]);
const withdrawals = ref<Withdrawal[]>([]);
const finance = reactive({ total_earnings: 0, pending_withdraws: 0, paid_withdraws: 0, platform_fee: 0, user_count: 0 });
const vipDrawer = ref(false);
const wdDrawer = ref(false);
const vipCurrent = ref<VipApp | null>(null);
const wdCurrent = ref<Withdrawal | null>(null);

const pendingVipCount = computed(() => vipApps.value.filter((v) => v.status === 'pending').length);
const pendingWdCount = computed(() => withdrawals.value.filter((w) => w.status === 'pending' || w.status === 'approved').length);

function fmt(n: number) { return Number(n || 0).toFixed(2); }
function fmtTime(s?: string) { return s ? s.replace('T', ' ').slice(0, 19) : '—'; }
function userName(u: VipApp['user'], id: number) { return u?.nickname || u?.username || `#${id}`; }
function vipStatusType(s: string) { return s === 'approved' ? 'success' : s === 'rejected' ? 'danger' : 'warning'; }
function vipStatusLabel(s: string) { return s === 'approved' ? '已批准' : s === 'rejected' ? '已驳回' : '待审核'; }
function wdStatusType(s: string) { return s === 'paid' ? 'success' : s === 'rejected' ? 'danger' : s === 'approved' ? 'primary' : 'warning'; }
function wdStatusLabel(s: string) { return s === 'paid' ? '已打款' : s === 'rejected' ? '已驳回' : s === 'approved' ? '待打款' : '待审核'; }

function openVipDetail(row: VipApp) { vipCurrent.value = row; vipDrawer.value = true; }
function openWdDetail(row: Withdrawal) { wdCurrent.value = row; wdDrawer.value = true; }
function onTabChange() { /* 分区切换不重新拉数据，避免审核中丢失上下文 */ }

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
    if (vipCurrent.value) vipCurrent.value = vipApps.value.find((v) => v.id === vipCurrent.value?.id) || vipCurrent.value;
    if (wdCurrent.value) wdCurrent.value = withdrawals.value.find((w) => w.id === wdCurrent.value?.id) || wdCurrent.value;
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
    vipDrawer.value = false;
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
    wdDrawer.value = false;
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
.admin-page-body { display: flex; flex-direction: column; gap: 14px; }
.fin-strip {
  display: grid; grid-template-columns: repeat(auto-fit, minmax(150px, 1fr)); gap: 1px;
  background: var(--el-border-color-lighter, #ebeef5); border: 1px solid var(--el-border-color-lighter, #ebeef5);
  border-radius: 10px; overflow: hidden;
}
.fin-item { background: var(--el-bg-color, #fff); padding: 12px 16px; display: flex; flex-direction: column; gap: 4px; }
.fin-item span { font-size: 0.74rem; color: var(--text-muted); }
.fin-item strong { font-size: 1.1rem; color: var(--text-color); }
.fin-item strong.warn { color: var(--el-color-warning); }
.review-tabs {
  background: var(--el-bg-color, #fff); border: 1px solid var(--el-border-color-lighter, #ebeef5);
  border-radius: 12px; padding: 4px 16px 16px;
}
.tab-badge { margin-left: 5px; vertical-align: middle; }
.pane-intro { margin: 10px 0 14px; }
.pane-intro h3 { margin: 0 0 4px; font-size: 1rem; }
.pane-intro p { margin: 0; font-size: 0.8rem; color: var(--text-muted); line-height: 1.6; }
.fin-desc { max-width: 760px; }
.drawer-sub { margin: 18px 0 6px; font-size: 0.9rem; }
.drawer-text { margin: 0; line-height: 1.8; font-size: 0.88rem; white-space: pre-wrap; color: var(--text-color); }
.drawer-actions { display: flex; gap: 8px; flex-wrap: wrap; margin-top: 20px; }
.drawer-hint { margin-top: 10px; font-size: 0.78rem; color: var(--text-muted); }
:deep(.el-table .cell) { white-space: nowrap; word-break: normal; }
@media (max-width: 768px) {
  .review-tabs { padding: 4px 8px 12px; }
  .fin-item { padding: 10px 12px; }
}
</style>
