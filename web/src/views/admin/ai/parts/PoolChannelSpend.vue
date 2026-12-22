<template>
  <div class="admin-panel spend-panel">
    <SectionHeader
      title="渠道花费自动监控"
      subtitle="后端每 10 分钟自动采样上游余额；窗口消耗为估算值（余额差 ÷ 期间请求数），不是精确账单"
      :icon="'💹'"
      gradient="green"
    >
      <template #actions>
        <span class="muted small">最近采样：{{ meta.last_run || '尚未采样' }}</span>
        <el-button size="small" :loading="loading" @click="load">刷新</el-button>
      </template>
    </SectionHeader>
    <div class="spend-sum">
      <span>监控渠道 <b>{{ meta.channels }}</b></span>
      <span>低余额 <b :class="{ 'stat-bad': lowCount > 0 }">{{ lowCount }}</b></span>
      <span>自动采样间隔 <b>{{ meta.interval_minutes || 10 }} 分钟</b></span>
    </div>
    <StateBlock
      v-if="!channels.length && !loading"
      state="empty"
      skeleton="card"
      title="还没有渠道采样"
      description="配置渠道凭据后，后端每 10 分钟自动采样一次；也可点「刷新」立即读取最新样本"
    />
    <el-collapse v-else v-model="openGroups" class="spend-collapse">
      <el-collapse-item v-for="ch in channels" :key="ch.base_url" :name="ch.base_url">
        <template #title>
          <div class="spend-title">
            <el-tag v-if="ch.low_balance" type="danger" size="small">低余额</el-tag>
            <el-tag v-else-if="!ch.supported" type="info" size="small">无余额接口</el-tag>
            <b>{{ ch.label }}</b>
            <span class="muted small">{{ ch.base_url }}</span>
          </div>
          <div class="spend-inline">
            <template v-if="ch.supported">
              剩余 <b>{{ fmtAmt(ch.remaining) }}</b> {{ ch.currency }} ·
              窗口消耗 <b>{{ fmtAmt(ch.window.cost_used) }}</b>
            </template>
            <template v-else>暂不支持余额查询</template>
          </div>
        </template>
        <el-descriptions :column="2" border size="small">
          <el-descriptions-item label="已用 / 总额">{{ fmtAmt(ch.used) }} / {{ fmtAmt(ch.granted) }} {{ ch.currency }}</el-descriptions-item>
          <el-descriptions-item label="最近采样">{{ fmtTime(ch.sampled_at) }}</el-descriptions-item>
          <el-descriptions-item label="窗口请求数">{{ ch.window.requests }}</el-descriptions-item>
          <el-descriptions-item label="窗口时长">{{ ch.window.minutes }} 分钟</el-descriptions-item>
          <el-descriptions-item label="估算单次消耗">{{ ch.window.has_data ? fmtAmt(ch.window.per_request) + ' ' + ch.currency : '—' }}</el-descriptions-item>
          <el-descriptions-item label="每千 token 成本">{{ ch.window.cost_per_1k_tok ? fmtAmt(ch.window.cost_per_1k_tok) + ' ' + ch.currency : '—' }}</el-descriptions-item>
        </el-descriptions>
        <h4 class="spend-sub">近 24h 采样趋势（{{ ch.trend.length }} 点）</h4>
        <el-table :data="ch.trend" size="small" max-height="200">
          <el-table-column prop="at" label="采样时间" width="190" />
          <el-table-column label="累计已用" width="140">
            <template #default="{ row }">{{ fmtAmt(row.used) }}</template>
          </el-table-column>
          <el-table-column label="剩余" min-width="140">
            <template #default="{ row }">{{ fmtAmt(row.remaining) }}</template>
          </el-table-column>
          <template #empty><el-empty description="暂无趋势数据" :image-size="50" /></template>
        </el-table>
      </el-collapse-item>
    </el-collapse>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, computed, onMounted, onBeforeUnmount } from 'vue';
import { aiApi } from '@/api/ai';
import SectionHeader from '@/components/common/SectionHeader.vue';
import StateBlock from '@/components/common/StateBlock.vue';

// 渠道花费自动监控：组件自身负责加载与定时刷新，父级只管装配，不交叉持有状态。
const loading = ref(false);
const channels = ref<any[]>([]);
const meta = reactive({ last_run: '', channels: 0, interval_minutes: 10 });
const openGroups = ref<string[]>([]);
const lowCount = computed(() => channels.value.filter((c) => c.low_balance).length);
let timer: number | undefined;

function fmtAmt(n: number) { return Number(n || 0).toFixed(4).replace(/0+$/, '').replace(/\.$/, ''); }
function fmtTime(s: string) { return s ? s.replace('T', ' ').slice(0, 19) : '—'; }

async function load() {
  loading.value = true;
  try {
    const res = await aiApi.channelsSpend();
    channels.value = res.data?.data?.channels || [];
    Object.assign(meta, res.data?.data?.auto_sample || {});
  } catch { /* 监控是辅助信息，失败不打扰主流程 */ }
  finally { loading.value = false; }
}

onMounted(() => {
  load();
  timer = window.setInterval(load, 60_000);
});
onBeforeUnmount(() => { if (timer !== undefined) window.clearInterval(timer); });
</script>

<style scoped>
.spend-panel :deep(.el-collapse-item__header) { height: auto; min-height: 42px; display: flex; align-items: center; justify-content: space-between; gap: 10px; }
.spend-sum { display: flex; gap: 18px; flex-wrap: wrap; margin: 10px 0 12px; font-size: 0.8rem; color: var(--text-light, #888); }
.spend-sum b { color: var(--text-main, #1e293b); font-variant-numeric: tabular-nums; }
.stat-bad { color: var(--el-color-danger, #f56c6c); font-weight: 600; }
.spend-title { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; min-width: 0; }
.spend-inline { font-size: 0.78rem; color: var(--text-light, #888); white-space: nowrap; }
.spend-inline b { color: var(--text-main, #1e293b); font-variant-numeric: tabular-nums; }
.spend-sub { margin: 14px 0 8px; font-size: 0.86rem; }
@media (max-width: 768px) {
  .spend-inline { white-space: normal; }
  .spend-sum { gap: 10px; }
}
</style>
