<template>
  <div class="admin-panel" style="margin-top:16px">
    <SectionHeader
      :title="`用量统计 · 按${dim === 'channel' ? '渠道' : dim === 'vendor' ? '厂商' : '模型'}`"
      subtitle="近 30 天调用日志聚合：调用量 / tokens / 实扣代币 / 成功率 / 平均延迟"
      :icon="'📊'"
      gradient="blue"
    />
    <div class="stats-sum">
      <span>调用 <b>{{ totals.req }}</b> 次</span>
      <span>tokens <b>{{ totals.tok }}</b></span>
      <span>实扣代币 <b>{{ totals.cost }}</b></span>
    </div>
    <el-table v-if="rows.length" :data="rows" v-loading="loading" style="width:100%" size="small">
      <el-table-column prop="name" :label="dim === 'channel' ? '上游地址' : dim === 'vendor' ? '厂商' : '模型'" min-width="200" show-overflow-tooltip />
      <el-table-column v-if="dim !== 'model'" prop="model_count" label="模型数" width="80" />
      <el-table-column prop="requests" label="调用" width="80" sortable />
      <el-table-column label="成功率" width="90">
        <template #default="{ row }">
          <span :class="{ 'stat-bad': row.success_pct < 90 }">{{ row.success_pct }}%</span>
        </template>
      </el-table-column>
      <el-table-column label="tokens 入/出" width="150">
        <template #default="{ row }">{{ row.tokens_in }} / {{ row.tokens_out }}</template>
      </el-table-column>
      <el-table-column prop="cost" label="实扣代币" width="100" sortable />
      <el-table-column label="平均延迟" width="100">
        <template #default="{ row }">{{ row.avg_latency ? row.avg_latency + ' ms' : '—' }}</template>
      </el-table-column>
    </el-table>
    <StateBlock
      v-else-if="!loading"
      state="empty"
      title="近 30 天没有调用记录"
      description="模型被实际调用后这里才会有数据；试算与失败重试不计入。"
    />
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, watch } from 'vue';
import { ElMessage } from 'element-plus';
import { aiApi } from '@/api/ai';
import SectionHeader from '@/components/common/SectionHeader.vue';
import StateBlock from '@/components/common/StateBlock.vue';

// 用量统计自管：父级只传当前二级维度，切 Tab 时本组件自行重载。
const props = defineProps<{ dim: 'channel' | 'model' | 'vendor' }>();

const loading = ref(false);
const rows = ref<any[]>([]);
const totals = reactive({ req: 0, tok: 0, cost: 0 });

async function load() {
  loading.value = true;
  try {
    const res = await aiApi.usageStats(props.dim, 30);
    if (res.data.code === 0) {
      const d = res.data.data;
      rows.value = d.rows || [];
      totals.req = d.total_req || 0;
      totals.tok = d.total_tok || 0;
      totals.cost = d.total_cost || 0;
    }
  } catch {
    ElMessage.error('统计加载失败');
  } finally {
    loading.value = false;
  }
}

watch(() => props.dim, load, { immediate: true });
</script>

<style scoped>
.stats-sum { display: flex; gap: 18px; margin: 10px 0 12px; font-size: 0.82rem; color: var(--text-light, #888); }
.stats-sum b { color: var(--text-main, #1e293b); font-variant-numeric: tabular-nums; font-size: 0.95rem; }
.stat-bad { color: var(--el-color-danger, #f56c6c); font-weight: 600; }
</style>
