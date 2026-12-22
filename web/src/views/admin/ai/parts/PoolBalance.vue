<template>
    <!-- ============ 渠道余额一览（按渠道聚合） ============ -->
    <el-dialog v-model="chDialog" title="渠道余额一览" width="980px">
      <!-- 换算比例条：中转站的「美元」只是站内代币，不说清比例就没有成本含义 -->
      <div class="ch-rate-bar" :class="{ unset: !rateValid }">
        <span class="ch-rate-icon">{{ rateValid ? '💱' : '⚠️' }}</span>
        <div class="ch-rate-text">
          <template v-if="rateValid">
            <b>换算比例</b> {{ rateDescribe }}
            <span class="muted small">（虚拟金额 × {{ rateRatio }} = 真实金额）</span>
          </template>
          <template v-else>
            <b>未设置换算比例</b>
            <span class="muted small">
              中转站的「美元」只是站内代币：充 100 元可能到账 1000 虚拟美元。
              不填比例，下面的金额只能算「游戏厅代币数」，代表不了你真花了多少钱。
            </span>
          </template>
        </div>
        <el-button size="small" type="primary" plain @click="openRateEdit">设置比例</el-button>
      </div>

      <div class="ch-overview-tip">
        按上游渠道（base_url）聚合，每条渠道查一次账户余额 —— 回答「这条渠道还剩多少钱」。
        同一渠道下的多个模型共用一份余额，所以不逐模型重复查询。
        带「实」的小字是按上述比例折算出的**真实成本**。
        <br />
        <b>最近一次</b> = 中转站使用日志里最新一条的实际扣费（精确，需系统访问令牌含「查看日志」权限）；
        <b>估算单次</b> = 最近两次采样的余额消耗 ÷ 窗口内该渠道的请求数；<b>单次 token</b> 与
        <b>每千 token 单价</b> 用来区分「单价贵」和「用得多」。上游不按请求返回金额，
        所以金额是估算值（并发与重试会摊进去）；多点几次「渠道余额」或等后台每 10 分钟自动采样即可攒出窗口。
        token 数取自本站调用日志，是真实值。
      </div>
      <el-table v-if="chRows.length" :data="chRows" size="small" stripe max-height="420">
        <el-table-column prop="base_url" label="渠道" min-width="220" show-overflow-tooltip />
        <el-table-column prop="models" label="模型数" width="80" />
        <el-table-column label="剩余" width="132">
          <template #default="{ row }">
            <div class="ch-dual">
              <span v-if="row.supported" :class="['ch-bal', { zero: !row.total_remaining }]">{{ fmtMoney(row.total_remaining) }}</span>
              <span v-else class="muted small">查不到</span>
              <span v-if="row.real_remaining !== undefined" class="ch-real">
                实 {{ fmtMoney(row.real_remaining) }} <em class="unit">{{ row.rate?.real_currency }}</em>
              </span>
              <span v-else-if="!row.rate" class="ch-noreal">未设比例</span>
            </div>
          </template>
        </el-table-column>
        <el-table-column label="已消费" width="132">
          <template #default="{ row }">
            <div class="ch-dual">
              <span v-if="row.supported">{{ fmtMoney(row.total_used) }}</span>
              <span v-else class="muted small">—</span>
              <span v-if="row.real_used !== undefined" class="ch-real">
                实 {{ fmtMoney(row.real_used) }} <em class="unit">{{ row.rate?.real_currency }}</em>
              </span>
            </div>
          </template>
        </el-table-column>
        <el-table-column label="币种" width="66">
          <template #default="{ row }">{{ row.currency || '—' }}</template>
        </el-table-column>
        <el-table-column label="期间消耗" width="126">
          <template #default="{ row }">
            <div v-if="row.window?.has_data" class="ch-dual">
              <span>{{ fmtMoney(row.window.cost_used) }} <em class="unit">{{ row.window.currency || '' }}</em></span>
              <span v-if="row.real_window_cost !== undefined" class="ch-real">
                实 {{ fmtMoney(row.real_window_cost) }} <em class="unit">{{ row.rate?.real_currency }}</em>
              </span>
            </div>
            <span v-else class="muted small">需≥2次采样</span>
          </template>
        </el-table-column>
        <el-table-column label="期间请求" width="84">
          <template #default="{ row }">
            <span v-if="row.window?.has_data">{{ row.window.requests }}</span>
            <span v-else class="muted small">—</span>
          </template>
        </el-table-column>
        <el-table-column label="估算单次" width="126">
          <template #default="{ row }">
            <div v-if="row.window?.per_request" class="ch-dual">
              <span class="ch-est">≈{{ fmtMoney(row.window.per_request) }} <em class="unit">{{ row.window.currency || '' }}</em></span>
              <span v-if="row.real_per_request !== undefined" class="ch-real">
                实≈{{ fmtMoney(row.real_per_request) }} <em class="unit">{{ row.rate?.real_currency }}</em>
              </span>
            </div>
            <span v-else class="muted small">—</span>
          </template>
        </el-table-column>
        <el-table-column label="最近一次" width="136">
          <template #default="{ row }">
            <div v-if="row.last_cost !== undefined && row.last_cost !== null" class="ch-dual">
              <span class="ch-est">{{ fmtMoney(row.last_cost) }} <em class="unit">{{ row.currency || 'USD' }}</em></span>
              <span v-if="row.real_last_cost !== undefined" class="ch-real">
                实 {{ fmtMoney(row.real_last_cost) }} <em class="unit">{{ row.rate?.real_currency }}</em>
              </span>
            </div>
            <span v-else-if="row.logs_error" class="muted small" :title="row.logs_error">无日志权限</span>
            <span v-else class="muted small">—</span>
          </template>
        </el-table-column>
        <el-table-column label="期间 token" width="150">
          <template #default="{ row }">
            <span v-if="row.window?.has_data" class="ch-tok">
              {{ fmtTok(row.window.tokens_in) }} / {{ fmtTok(row.window.tokens_out) }}
            </span>
            <span v-else class="muted small">—</span>
          </template>
        </el-table-column>
        <el-table-column label="单次 token" width="100">
          <template #default="{ row }">
            <span v-if="row.window?.per_request_tok">{{ fmtTok(row.window.per_request_tok) }}</span>
            <span v-else class="muted small">—</span>
          </template>
        </el-table-column>
        <el-table-column label="每千 token 单价" width="140">
          <template #default="{ row }">
            <span v-if="row.window?.cost_per_1k_tok" class="ch-est">
              ≈{{ fmtMoney(row.window.cost_per_1k_tok) }} <em class="unit">{{ row.window.currency || '' }}</em>
            </span>
            <span v-else class="muted small">—</span>
          </template>
        </el-table-column>
        <el-table-column label="状态" min-width="150">
          <template #default="{ row }">
            <el-tag v-if="row.supported" size="small" type="success">可查</el-tag>
            <span v-else class="muted small">{{ row.error || '该渠道无余额端点' }}</span>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="86" fixed="right">
          <template #default="{ row }">
            <el-button link type="primary" size="small" @click="onMonitor(row.base_url)">监控</el-button>
          </template>
        </el-table-column>
      </el-table>
      <StateBlock v-else-if="!chLoading" state="empty" title="没有可查询的渠道" description="先在模型里配置上游地址与密钥" />
      <template #footer>
        <el-button :loading="chLoading" @click="openChannels">重新查询</el-button>
        <el-button type="primary" @click="chDialog = false">关闭</el-button>
      </template>
    </el-dialog>

    <!-- ============ 真实成本换算比例 ============ -->
    <el-dialog v-model="rateDialog" title="真实成本换算比例" width="560px" append-to-body>
      <div class="ch-rate-help">
        中转站后台显示的「美元」只是<b>站内代币</b>，和你实际充的钱不是一回事。
        请按你的真实充值单填写，例如：<b>充 100 元人民币 → 到账 1000 虚拟美元</b>，
        就填 <code>100 CNY = 1000 虚拟美元</code>。官方渠道（按真实美元计费）填 1 = 1 即可。
      </div>
      <el-form label-width="118px" class="ch-rate-form">
        <el-form-item label="换算比例">
          <el-input-number v-model="rateForm.real_amount" :min="0" :step="1" :precision="4" :controls="false" style="width:130px" />
          <el-select v-model="rateForm.real_currency" style="width:96px;margin:0 6px">
            <el-option v-for="c in realCurrencies" :key="c" :label="c" :value="c" />
          </el-select>
          <span class="ch-rate-eq">=</span>
          <el-input-number v-model="rateForm.virtual_amount" :min="0" :step="1" :precision="4" :controls="false" style="width:130px" />
          <el-input v-model="rateForm.virtual_currency" placeholder="虚拟美元" style="width:120px;margin-left:6px" />
        </el-form-item>
        <el-form-item label="试算">
          <el-input-number v-model="ratePreviewIn" :min="0" :step="100" :controls="false" style="width:130px" />
          <span class="muted small" style="margin:0 8px">虚拟单位 →</span>
          <span v-if="ratePreviewOut !== null" class="ch-real" style="font-size:0.9rem">
            {{ fmtMoney(ratePreviewOut) }} <em class="unit">{{ rateForm.real_currency }}</em>
          </span>
          <span v-else class="ch-noreal">比例不完整，无法换算</span>
        </el-form-item>
        <el-form-item label=" ">
          <span class="muted small">
            留空 / 两个都填 0 = 不换算，界面上就不会出现「实」字金额（宁可不显示，也不给你一个假成本）。
          </span>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="rateDialog = false">取消</el-button>
        <el-button type="primary" :loading="rateSaving" @click="saveRate">保存</el-button>
      </template>
    </el-dialog>
</template>

<script setup lang="ts">
import { ref, reactive, computed } from 'vue';
import { ElMessage } from 'element-plus';
import { aiApi, type CostRateSetting } from '@/api/ai';
import { kindLabel, kindTag, kindHint, apiKindHint, fmtTok, fmtMoney } from './poolHelpers';
const emit = defineEmits<{ 'open-monitor': [url: string] }>();
function onMonitor(url: string) { emit('open-monitor', url); }

const chDialog = ref(false);
const chLoading = ref(false);
const chRows = ref<any[]>([]);

async function openChannels() {
  chDialog.value = true;
  chLoading.value = true;
  try {
    const res = await aiApi.channelsBalance();
    if (res.data.code === 0) chRows.value = res.data.data.channels || [];
    else ElMessage.error(res.data.message || '查询失败');
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '查询失败');
  } finally {
    chLoading.value = false;
  }
}

// ---------- 真实成本换算比例 ----------
// 中转站的「美元」只是站内代币，必须由站长声明「多少真实货币 = 多少虚拟单位」，
// 平台才能把「还剩 5274」折算成真金白银。
const rateDialog = ref(false);
const rateSaving = ref(false);
const rateValid = ref(false);
const rateRatio = ref(0);
const rateDescribe = ref('');
const realCurrencies = ref<string[]>(['CNY', 'USD', 'EUR', 'JPY', 'HKD']);
const rateForm = reactive<CostRateSetting>({
  real_amount: 0, virtual_amount: 0, real_currency: 'CNY', virtual_currency: '虚拟美元',
});
const ratePreviewIn = ref(1000);

// 试算完全按本地同一套算法（虚拟 × 真实数额 ÷ 虚拟数额），不额外打接口
const ratePreviewOut = computed(() => {
  const { real_amount: a, virtual_amount: b } = rateForm;
  if (!(a > 0) || !(b > 0)) return null;
  return Math.round((ratePreviewIn.value * a / b) * 10000) / 10000;
});

async function loadRate() {
  try {
    const res = await aiApi.getCostRate();
    if (res.data.code !== 0) return;
    const d = res.data.data;
    rateValid.value = d.valid;
    rateRatio.value = d.ratio;
    rateDescribe.value = d.describe;
    if (d.rate) Object.assign(rateForm, d.rate);
    if (Array.isArray(d.real_currencies) && d.real_currencies.length) realCurrencies.value = d.real_currencies;
  } catch {
    /* 读不到就不显示比例，不打断运营操作 */
  }
}

function openRateEdit() {
  rateDialog.value = true;
}

async function saveRate() {
  rateSaving.value = true;
  try {
    const res = await aiApi.saveCostRate({ ...rateForm });
    if (res.data.code !== 0) {
      ElMessage.error(res.data.message || '保存失败');
      return;
    }
    rateValid.value = res.data.data.valid;
    rateRatio.value = res.data.data.ratio;
    rateDescribe.value = res.data.data.describe;
    ElMessage.success('已保存，重新查询余额即可看到真实成本');
    rateDialog.value = false;
    // 换算在前端展示，重新拉一次让「实」字金额立刻出现
    if (chDialog.value) await openChannels();
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '保存失败');
  } finally {
    rateSaving.value = false;
  }
}

// ---------- L5 渠道对账 ----------
defineExpose({ open: openChannels, loading: chLoading });
</script>

<style scoped src="./pool.css"></style>
