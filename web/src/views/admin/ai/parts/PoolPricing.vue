<template>
    <!-- ============ 聚合分类定价 ============ -->
    <div v-show="at('policy', 'pricing')" class="admin-panel" style="margin-top:16px">
      <SectionHeader title="聚合分类定价" subtitle="按 chat / image / video 三类设默认单价；导入模型未显式给价时自动套用" :icon="'💰'" gradient="amber" />
      <div class="price-grid">
        <div v-for="p in categoryPrices" :key="p.kind" class="price-card">
          <div class="price-card-head">
            <el-tag size="small" :type="kindTag(p.kind)">{{ kindLabel(p.kind) }}</el-tag>
            <span class="muted small">{{ p.kind }}</span>
          </div>
          <template v-if="p.kind === 'chat'">
            <div class="price-row">
              <span class="price-label">输入价</span>
              <el-input-number v-model="p.price_in" :min="0" :max="1000000" :step="1" controls-position="right" size="small" />
              <span class="muted small">每 1K tokens</span>
            </div>
            <div class="price-row">
              <span class="price-label">输出价</span>
              <el-input-number v-model="p.price_out" :min="0" :max="1000000" :step="1" controls-position="right" size="small" />
              <span class="muted small">每 1K tokens</span>
            </div>
          </template>
          <div v-else class="price-row">
            <span class="price-label">单次价</span>
            <el-input-number v-model="p.price_call" :min="0" :max="1000000" :step="1" controls-position="right" size="small" />
            <span class="muted small">每次调用</span>
          </div>
          <el-button size="small" type="primary" :loading="p._saving" @click="saveCategoryPrice(p)">保存</el-button>
        </div>
      </div>
    </div>
</template>

<script setup lang="ts">
import { ref } from 'vue';
import { ElMessage } from 'element-plus';
import { aiApi, type AiCategoryPrice } from '@/api/ai';
import { kindLabel, kindTag, kindHint, apiKindHint, fmtTok, fmtMoney } from './poolHelpers';
const emit = defineEmits<{ count: [n: number] }>();
const categoryPrices = ref<(AiCategoryPrice & { _saving?: boolean })[]>([]);

async function loadCategoryPrices() {
  try {
    const res = await aiApi.getCategoryPrices();
    if (res.data.code === 0) {
      categoryPrices.value = (res.data.data.list || []).map((p: AiCategoryPrice) => ({ ...p, _saving: false }));
      emit('count', categoryPrices.value.length);
    }
  } catch { /* ignore */ }
}

async function saveCategoryPrice(p: AiCategoryPrice & { _saving?: boolean }) {
  p._saving = true;
  try {
    const res = await aiApi.setCategoryPrice({
      kind: p.kind,
      price_in: p.price_in || 0,
      price_out: p.price_out || 0,
      price_call: p.price_call || 0,
    });
    if (res.data.code === 0) ElMessage.success('已保存');
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '保存失败');
  }
  p._saving = false;
}
defineExpose({ load: loadCategoryPrices });
</script>

<style scoped src="./pool.css"></style>
