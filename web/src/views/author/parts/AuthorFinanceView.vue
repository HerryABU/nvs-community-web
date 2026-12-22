<template>
  <div class="af-wrap" v-loading="loading">
    <!-- 紧凑指标条：金额一眼可见，不占主视觉 -->
    <div class="af-strip">
      <div class="af-item"><span>累计收益</span><strong>¥ {{ fmt(summary.total_earnings) }}</strong></div>
      <div class="af-item"><span>待审占用</span><strong>¥ {{ fmt(summary.held_amount) }}</strong></div>
      <div class="af-item af-item--accent"><span>可提现</span><strong>¥ {{ fmt(summary.available) }}</strong></div>
    </div>

    <el-tabs v-model="tab" class="af-tabs">
      <!-- ============ 提现 ============ -->
      <el-tab-pane name="withdraw">
        <template #label><span>💰 提现</span></template>
        <div class="af-pane">
          <div class="af-two-col">
            <div class="af-card">
              <h3>发起提现</h3>
              <p class="af-tip">收益为法币账目，与站内代币不可互转。提交后由站长审核打款，驳回自动释放额度。</p>
              <el-form label-width="88px" size="small">
                <el-form-item label="提现金额">
                  <el-input-number v-model="withdrawForm.amount" :min="0.01" :max="summary.available || 0.01" :precision="2" controls-position="right" style="width:170px" />
                  <span class="muted small" style="margin-left:8px">最多 ¥ {{ fmt(summary.available) }}</span>
                </el-form-item>
                <el-form-item label="收款方式">
                  <el-select v-model="withdrawForm.method" style="width:170px">
                    <el-option label="微信" value="微信" />
                    <el-option label="支付宝" value="支付宝" />
                    <el-option label="银行卡" value="银行卡" />
                  </el-select>
                </el-form-item>
                <el-form-item label="收款账号">
                  <el-input v-model="withdrawForm.account" maxlength="128" placeholder="账号 / 银行卡号" style="width:240px" />
                </el-form-item>
                <el-form-item>
                  <el-button type="primary" :loading="submittingWd" :disabled="summary.available <= 0" @click="submitWithdraw">提交提现申请</el-button>
                </el-form-item>
              </el-form>
            </div>

            <div class="af-card">
              <h3>提现记录</h3>
              <el-table :data="summary.withdrawals" size="small" max-height="300">
                <el-table-column label="金额" width="100"><template #default="{ row }">¥ {{ fmt(row.amount) }}</template></el-table-column>
                <el-table-column prop="method" label="方式" width="80" />
                <el-table-column label="状态" width="90">
                  <template #default="{ row }"><el-tag :type="wdType(row.status)" size="small">{{ wdLabel(row.status) }}</el-tag></template>
                </el-table-column>
                <el-table-column label="申请时间" min-width="150">
                  <template #default="{ row }">{{ fmtTime(row.created_at) }}</template>
                </el-table-column>
                <el-table-column label="操作" width="70" fixed="right">
                  <template #default="{ row }"><el-button size="small" text type="primary" @click="openWd(row)">详情</el-button></template>
                </el-table-column>
                <template #empty><el-empty description="还没有提现记录" :image-size="50" /></template>
              </el-table>
            </div>
          </div>
        </div>
      </el-tab-pane>

      <!-- ============ 收益明细（折叠，默认收起） ============ -->
      <el-tab-pane name="records">
        <template #label><span>📈 收益明细</span></template>
        <div class="af-pane">
          <el-collapse v-model="openGroups">
            <el-collapse-item name="records" title="全部收益流水（最近 50 笔）">
              <el-table :data="summary.records" size="small" max-height="420">
                <el-table-column label="金额" width="110"><template #default="{ row }">¥ {{ fmt(row.amount) }}</template></el-table-column>
                <el-table-column prop="type" label="类型" width="110" />
                <el-table-column prop="novel_id" label="作品 ID" width="100" />
                <el-table-column label="时间" min-width="170">
                  <template #default="{ row }">{{ fmtTime(row.created_at) }}</template>
                </el-table-column>
                <template #empty><el-empty description="还没有收益记录" :image-size="50" /></template>
              </el-table>
            </el-collapse-item>
          </el-collapse>
        </div>
      </el-tab-pane>

      <!-- ============ VIP 申请 ============ -->
      <el-tab-pane name="vip">
        <template #label><span>🪪 VIP 作者</span></template>
        <div class="af-pane">
          <div class="af-card af-vip">
            <div class="af-vip-head">
              <h3>申请 VIP 作者</h3>
              <el-tag :type="vipTagType" size="small">{{ vipLabel }}</el-tag>
            </div>
            <p class="af-tip">认证作者可申请升级为 VIP 作者，由站长审核。与会员等级卡密（解锁 VIP 作品）相互独立。</p>
            <template v-if="canApplyVip">
              <el-input
                v-model="vipReason"
                type="textarea"
                :rows="4"
                maxlength="300"
                show-word-limit
                placeholder="填写申请理由：作品方向、更新计划、社区贡献等"
              />
              <el-button type="primary" size="small" :loading="submittingVip" style="margin-top:10px" @click="submitVip">
                {{ vipApp?.status === 'rejected' ? '重新提交申请' : '提交 VIP 申请' }}
              </el-button>
            </template>
            <div v-else-if="vipApp?.reason" class="af-vip-reason">
              <span class="muted small">上次申请理由：</span>
              <p>{{ vipApp.reason }}</p>
            </div>
          </div>
        </div>
      </el-tab-pane>
    </el-tabs>

    <!-- 提现详情抽屉 -->
    <el-drawer v-model="wdDrawer" title="提现详情" size="min(420px, 92vw)">
      <el-descriptions v-if="wdCurrent" :column="1" border size="small">
        <el-descriptions-item label="金额">¥ {{ fmt(wdCurrent.amount) }}</el-descriptions-item>
        <el-descriptions-item label="收款方式">{{ wdCurrent.method }}</el-descriptions-item>
        <el-descriptions-item label="收款账号">{{ wdCurrent.account }}</el-descriptions-item>
        <el-descriptions-item label="状态">{{ wdLabel(wdCurrent.status) }}</el-descriptions-item>
        <el-descriptions-item label="申请时间">{{ fmtTime(wdCurrent.created_at) }}</el-descriptions-item>
      </el-descriptions>
    </el-drawer>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, computed, onMounted } from 'vue';
import { ElMessage } from 'element-plus';
import { useAuthStore } from '@/stores/auth';
import { authorFinanceApi, type EarningsSummary, type WithdrawalRequest } from '@/api/author/finance';

const authStore = useAuthStore();
const tab = ref('withdraw');
const openGroups = ref<string[]>([]);
const loading = ref(false);
const submittingVip = ref(false);
const submittingWd = ref(false);
const vipReason = ref('');
const vipApp = ref<{ status: string; reason?: string } | null>(null);
const vipEnabled = ref(true);
const wdDrawer = ref(false);
const wdCurrent = ref<WithdrawalRequest | null>(null);
const summary = reactive<EarningsSummary>({
  total_earnings: 0, held_amount: 0, available: 0, records: [], withdrawals: [],
});
const withdrawForm = reactive({ amount: 1, method: '微信', account: '' });

const role = computed(() => (authStore.user as any)?.role || '');
const canApplyVip = computed(() => {
  if (!vipEnabled.value) return false;
  if (role.value !== 'author' && role.value !== 'vip_author') return false;
  return !vipApp.value || vipApp.value.status === 'rejected' || vipApp.value.status === '';
});
const vipLabel = computed(() => {
  if (role.value === 'vip_author') return 'VIP 作者';
  switch (vipApp.value?.status) {
    case 'pending': return '申请待审核';
    case 'approved': return '已批准';
    case 'rejected': return '已驳回（可重新申请）';
    default: return role.value === 'author' ? '认证作者（可申请）' : '需先成为认证作者';
  }
});
const vipTagType = computed(() =>
  role.value === 'vip_author' || vipApp.value?.status === 'approved' ? 'success'
    : vipApp.value?.status === 'rejected' ? 'danger'
      : vipApp.value?.status === 'pending' ? 'warning' : 'info',
);

function fmt(n: number) { return Number(n || 0).toFixed(2); }
function fmtTime(s: string) { return s ? s.replace('T', ' ').slice(0, 19) : '—'; }
function wdType(s: string) {
  return s === 'paid' ? 'success' : s === 'rejected' ? 'danger' : s === 'approved' ? 'primary' : 'warning';
}
function wdLabel(s: string) {
  return s === 'paid' ? '已打款' : s === 'rejected' ? '已驳回' : s === 'approved' ? '待打款' : '待审核';
}
function openWd(row: WithdrawalRequest) { wdCurrent.value = row; wdDrawer.value = true; }

async function loadAll() {
  loading.value = true;
  try {
    const [earn, vip] = await Promise.all([
      authorFinanceApi.getEarnings(),
      authorFinanceApi.myVipApplication().catch(() => null),
    ]);
    Object.assign(summary, (earn as any)?.data?.data || {});
    vipApp.value = (vip as any)?.data?.data?.application || null;
    vipEnabled.value = (vip as any)?.data?.data?.vip_enabled !== false;
    if (wdCurrent.value) wdCurrent.value = summary.withdrawals.find((w) => w.id === wdCurrent.value?.id) || wdCurrent.value;
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '加载收益信息失败');
  } finally {
    loading.value = false;
  }
}

async function submitVip() {
  if (!vipReason.value.trim()) { ElMessage.warning('请填写申请理由'); return; }
  submittingVip.value = true;
  try {
    await authorFinanceApi.applyVip(vipReason.value.trim());
    ElMessage.success('已提交，等待站长审核');
    vipReason.value = '';
    await loadAll();
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '申请失败');
  } finally {
    submittingVip.value = false;
  }
}

async function submitWithdraw() {
  if (!withdrawForm.account.trim()) { ElMessage.warning('请填写收款账号'); return; }
  if (withdrawForm.amount > summary.available) { ElMessage.warning('提现金额超过可提现余额'); return; }
  submittingWd.value = true;
  try {
    await authorFinanceApi.requestWithdraw({
      amount: withdrawForm.amount,
      method: withdrawForm.method,
      account: withdrawForm.account.trim(),
    });
    ElMessage.success('提现申请已提交');
    withdrawForm.account = '';
    await loadAll();
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '提交失败');
  } finally {
    submittingWd.value = false;
  }
}

onMounted(loadAll);
</script>

<style scoped>
.af-wrap { display: flex; flex-direction: column; gap: 12px; }
.af-strip {
  display: grid; grid-template-columns: repeat(auto-fit, minmax(140px, 1fr)); gap: 1px;
  background: var(--el-border-color-lighter, #ebeef5); border: 1px solid var(--el-border-color-lighter, #ebeef5);
  border-radius: 10px; overflow: hidden;
}
.af-item { background: var(--el-bg-color, #fff); padding: 12px 16px; display: flex; flex-direction: column; gap: 4px; }
.af-item span { font-size: 0.74rem; color: var(--text-muted); }
.af-item strong { font-size: 1.1rem; color: var(--text-color); }
.af-item--accent strong { color: var(--el-color-primary); }
.af-tabs {
  background: var(--el-bg-color, #fff); border: 1px solid var(--el-border-color-lighter, #ebeef5);
  border-radius: 12px; padding: 4px 16px 16px;
}
.af-pane { padding-top: 12px; }
.af-two-col { display: grid; grid-template-columns: repeat(auto-fit, minmax(340px, 1fr)); gap: 14px; }
.af-card {
  background: var(--el-fill-color-lighter, transparent); border: 1px solid var(--el-border-color-lighter, #ebeef5);
  border-radius: 10px; padding: 14px 16px;
}
.af-card h3 { margin: 0 0 8px; font-size: 1rem; }
.af-tip { margin: 0 0 12px; font-size: 0.8rem; color: var(--text-muted); line-height: 1.7; }
.af-vip-head { display: flex; align-items: center; gap: 10px; margin-bottom: 8px; }
.af-vip-head h3 { margin: 0; }
.af-vip-reason { margin-top: 12px; padding: 10px 12px; background: var(--el-fill-color-lighter); border-radius: 8px; }
.af-vip-reason p { margin: 4px 0 0; font-size: 0.86rem; line-height: 1.7; }
:deep(.el-table .cell) { white-space: nowrap; word-break: normal; }
@media (max-width: 768px) {
  .af-tabs { padding: 4px 8px 12px; }
  .af-item { padding: 10px 12px; }
}
</style>
