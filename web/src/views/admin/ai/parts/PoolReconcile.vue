<template>
    <!-- ============ L5 渠道对账：余额 / 已消费 / 剩余 + 连通性 ============ -->
    <el-dialog v-model="channelDialog" title="渠道对账（余额 · 消费 · 连通性）" width="640px">
      <div v-if="channelLoading" class="ch-loading">正在向该渠道发起真实请求…</div>
      <template v-else-if="channelReport">
        <div class="ch-head">
          <div>
            <div class="ch-name">{{ channelReport.model_name }}</div>
            <div class="ch-meta">{{ channelReport.base_url }}</div>
          </div>
          <el-tag :type="channelReport.balance.supported ? 'success' : 'info'" size="small">
            {{ channelReport.balance.supported ? '支持余额查询' : '该渠道无余额端点' }}
          </el-tag>
        </div>

        <div class="ch-cards">
          <div class="ch-card">
            <div class="ch-card-k">剩余</div>
            <div class="ch-card-v">{{ fmtMoney(channelReport.balance.total_remaining) }}</div>
            <div class="ch-card-u">{{ channelReport.balance.currency || '—' }}</div>
          </div>
          <div class="ch-card">
            <div class="ch-card-k">已消费</div>
            <div class="ch-card-v used">{{ fmtMoney(channelReport.balance.total_used) }}</div>
            <div class="ch-card-u">{{ channelReport.balance.currency || '—' }}</div>
          </div>
          <div class="ch-card">
            <div class="ch-card-k">累计充值 / 授予</div>
            <div class="ch-card-v">{{ fmtMoney(channelReport.balance.total_granted) }}</div>
            <div class="ch-card-u">{{ channelReport.balance.currency || '—' }}</div>
          </div>
        </div>

        <el-descriptions :column="2" size="small" border style="margin-top:12px">
          <el-descriptions-item label="渠道类型">{{ channelReport.provider || '—' }}</el-descriptions-item>
          <el-descriptions-item label="查询时间">{{ channelReport.balance.fetched_at || '—' }}</el-descriptions-item>
          <el-descriptions-item label="连通性">
            <el-tag :type="channelReport.probe.reachable ? 'success' : 'danger'" size="small">
              {{ channelReport.probe.reachable ? '可达' : '不可达' }}
            </el-tag>
          </el-descriptions-item>
          <el-descriptions-item label="延迟">{{ channelReport.probe.latency_ms }} ms</el-descriptions-item>
          <el-descriptions-item label="HTTP 状态">{{ channelReport.probe.status_code || '—' }}</el-descriptions-item>
          <el-descriptions-item label="可用模型数">{{ channelReport.probe.models ?? '—' }}</el-descriptions-item>
        </el-descriptions>

        <el-alert
          v-if="channelReport.balance.error || channelReport.probe.error"
          type="warning" :closable="false" show-icon style="margin-top:10px"
          :title="channelReport.balance.error || channelReport.probe.error"
        />
        <div class="ch-tip">余额查询仅对 OpenAI 兼容渠道有效；部分中转渠道不提供该端点属正常现象，连通性仍可验证。</div>
      </template>
      <template #footer>
        <el-button :loading="channelLoading" @click="refreshChannel">重新查询</el-button>
        <el-button type="primary" @click="channelDialog = false">关闭</el-button>
      </template>
    </el-dialog>
</template>

<script setup lang="ts">
import { ref } from 'vue';
import { ElMessage } from 'element-plus';
import { aiApi, type AdminAiModel, type AdminChannelReport } from '@/api/ai';
import { kindLabel, kindTag, kindHint, apiKindHint, fmtTok, fmtMoney } from './poolHelpers';

const channelDialog = ref(false);
const channelLoading = ref(false);
const channelReport = ref<AdminChannelReport | null>(null);
const channelTarget = ref<AdminAiModel | null>(null);

async function openChannel(row: AdminAiModel) {
  channelTarget.value = row;
  channelDialog.value = true;
  channelLoading.value = true;
  channelReport.value = null;
  try {
    const res = await aiApi.modelChannel(row.id);
    if (res.data.code === 0) channelReport.value = res.data.data;
    else ElMessage.error(res.data.message || '对账查询失败');
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '对账查询失败');
  }
  channelLoading.value = false;
}

// 重新查询（弹窗内按钮，复用已选中的模型，不必再传参）
function refreshChannel() {
  if (channelTarget.value) openChannel(channelTarget.value);
}

// token 展示：千进位，避免一长串数字
function fmtTok(n?: number) {
  if (!n) return '0';
  if (n >= 1000000) return (n / 1000000).toFixed(2) + 'M';
  if (n >= 1000) return (n / 1000).toFixed(1) + 'k';
  return String(n);
}

// 金额展示：整数不带小数位，避免 10.0000 这种噪声
function fmtMoney(n?: number) {  if (n === undefined || n === null) return '—';
  return Number.isInteger(n) ? String(n) : n.toFixed(4).replace(/0+$/, '').replace(/\.$/, '');
}

// ---------- API 卡池 ----------
defineExpose({ open: openChannel });
</script>

<style scoped src="./pool.css"></style>
