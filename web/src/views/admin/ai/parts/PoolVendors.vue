<template>
  <div v-show="visible" class="pool-vendors">
    <div class="admin-panel" style="margin-top:16px">
      <SectionHeader title="厂商管理" subtitle="厂商 = 模型 ID 前缀（如 deepseek），按厂商聚合与筛选；导入时按前缀归类" :icon="'🏷️'" gradient="teal" />
      <div class="table-toolbar">
        <span class="muted small">共 {{ vendors.length }} 个厂商（启用 {{ enabledCount }} 个）</span>
        <el-button type="primary" :icon="Plus" @click="openCreate">添加厂商</el-button>
      </div>
      <el-table :data="vendors" v-loading="loading">
        <el-table-column prop="name" label="厂商名" min-width="120" show-overflow-tooltip />
        <el-table-column label="ID 前缀" min-width="130" show-overflow-tooltip>
          <template #default="{ row }"><code v-if="row.prefix">{{ row.prefix }}</code><span v-else class="muted">—</span></template>
        </el-table-column>
        <el-table-column prop="models" label="模型数" width="90" />
        <el-table-column label="启用" width="80">
          <template #default="{ row }"><el-switch v-model="row.enabled" size="small" @change="toggle(row)" /></template>
        </el-table-column>
        <el-table-column label="操作" width="160" fixed="right">
          <template #default="{ row }">
            <el-button size="small" text type="primary" @click="openEdit(row)">编辑</el-button>
            <el-button size="small" text type="danger" @click="remove(row)">删除</el-button>
          </template>
        </el-table-column>
        <template #empty><EmptyState icon="🏷️" text="暂无厂商，点击右上角添加" /></template>
      </el-table>
    </div>

    <div class="admin-panel" style="margin-top:16px">
      <SectionHeader title="厂商版本矩阵" subtitle="按 厂商→版本→亚版本 聚合；同一版本下高亮最新亚版本（仅管理端可见，用户侧只看主名字）" :icon="'🧬'" gradient="indigo" />
      <div class="matrix-wrap" v-loading="matrixLoading">
        <div v-for="v in matrix" :key="v.id" class="matrix-vendor">
          <div class="matrix-vendor-head">
            <strong>{{ v.name }}</strong>
            <code v-if="v.prefix" class="matrix-prefix">{{ v.prefix }}</code>
            <span class="muted small">（{{ v.models }} 个模型）</span>
          </div>
          <div v-if="!v.versions.length" class="muted small" style="padding:6px 0">无版本信息</div>
          <div v-for="ver in v.versions" :key="ver.version" class="matrix-version">
            <div class="matrix-version-head">
              <span class="matrix-version-tag">{{ ver.version }}</span>
              <el-tag v-if="ver.newest_sub_version" size="small" type="success">最新亚版本：{{ ver.newest_sub_version }}</el-tag>
              <span class="muted small">{{ ver.count }} 个</span>
            </div>
            <div class="matrix-subs">
              <span v-for="it in ver.items" :key="it.id" class="matrix-sub" :class="{ 'matrix-sub-newest': it.newest }">
                {{ it.sub_version || '（无亚版本）' }}<em v-if="it.newest">★</em>
              </span>
            </div>
          </div>
        </div>
        <EmptyState v-if="!matrixLoading && !matrix.length" icon="🧬" text="暂无厂商版本数据" />
      </div>
    </div>

    <el-dialog v-model="dialog" :title="editing ? '编辑厂商' : '添加厂商'" width="440px">
      <el-form label-width="92px">
        <el-form-item label="厂商名"><el-input v-model="form.name" placeholder="如 DeepSeek / 阿里通义 / 字节跳动" maxlength="32" /></el-form-item>
        <el-form-item label="ID 前缀"><el-input v-model="form.prefix" placeholder="如 deepseek（模型 ID 约定：前缀-版本-亚版本）" maxlength="64" /></el-form-item>
        <el-form-item label="排序"><el-input-number v-model="form.sort_order" :min="0" :max="999" controls-position="right" /></el-form-item>
        <el-form-item label="启用" v-if="editing"><el-switch v-model="form.enabled" /></el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="dialog = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="save">保存</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, computed, onMounted } from 'vue';
import { ElMessage, ElMessageBox } from 'element-plus';
import { Plus } from '@element-plus/icons-vue';
import { aiApi, type AiVendor, type AiVendorMatrixEntry } from '@/api/ai';
import SectionHeader from '@/components/common/SectionHeader.vue';
import EmptyState from '@/components/common/EmptyState.vue';

// 厂商管理 + 版本矩阵自管；数量通过事件通知父级更新二级导航角标，避免共享状态。
const props = defineProps<{ visible: boolean }>();
const emit = defineEmits<{ 'count-change': [n: number] }>();

const vendors = ref<AiVendor[]>([]);
const loading = ref(false);
const dialog = ref(false);
const saving = ref(false);
const editing = ref<AiVendor | null>(null);
const form = reactive({ name: '', prefix: '', sort_order: 0, enabled: true });
const enabledCount = computed(() => vendors.value.filter((v) => v.enabled).length);
const matrix = ref<AiVendorMatrixEntry[]>([]);
const matrixLoading = ref(false);

async function load() {
  loading.value = true;
  try {
    const res = await aiApi.listAiVendors();
    if (res.data.code === 0) {
      vendors.value = res.data.data.list || [];
      emit('count-change', vendors.value.length);
    }
  } catch { /* ignore */ }
  loading.value = false;
}

async function loadMatrix() {
  matrixLoading.value = true;
  try {
    const res = await aiApi.getVendorMatrix();
    if (res.data.code === 0) matrix.value = res.data.data.vendors || [];
  } catch { /* ignore */ }
  matrixLoading.value = false;
}

async function toggle(row: AiVendor) {
  try {
    const res = await aiApi.updateAiVendor(row.id, { name: row.name, sort_order: row.sort_order, enabled: row.enabled, prefix: row.prefix });
    if (res.data.code !== 0) row.enabled = !row.enabled;
  } catch {
    row.enabled = !row.enabled;
    ElMessage.error('操作失败');
  }
}

function openCreate() {
  editing.value = null;
  Object.assign(form, { name: '', prefix: '', sort_order: vendors.value.length + 1, enabled: true });
  dialog.value = true;
}
function openEdit(row: AiVendor) {
  editing.value = row;
  Object.assign(form, { name: row.name, prefix: row.prefix, sort_order: row.sort_order, enabled: row.enabled });
  dialog.value = true;
}

async function save() {
  if (!form.name.trim() || !form.prefix.trim()) { ElMessage.warning('厂商名与 ID 前缀均为必填'); return; }
  saving.value = true;
  try {
    const payload = { name: form.name.trim(), prefix: form.prefix.trim(), sort_order: form.sort_order, enabled: form.enabled };
    const res = editing.value
      ? await aiApi.updateAiVendor(editing.value.id, payload)
      : await aiApi.createAiVendor(payload);
    if (res.data.code === 0) {
      ElMessage.success('已保存');
      dialog.value = false;
      await load();
      await loadMatrix();
    }
  } catch (e: any) { ElMessage.error(e?.response?.data?.message || '保存失败'); }
  saving.value = false;
}

async function remove(row: AiVendor) {
  if (row.models > 0) { ElMessage.warning(`仍有 ${row.models} 个模型属于「${row.name}」，请先改走其他厂商`); return; }
  try { await ElMessageBox.confirm(`删除厂商「${row.name}」？`, '删除确认', { type: 'warning' }); }
  catch { return; }
  try {
    const res = await aiApi.deleteAiVendor(row.id);
    if (res.data.code === 0) { ElMessage.success('已删除'); await load(); await loadMatrix(); }
  } catch (e: any) { ElMessage.error(e?.response?.data?.message || '删除失败'); }
}

onMounted(() => { load(); loadMatrix(); });
</script>

<style scoped>
.matrix-wrap { display: flex; flex-direction: column; gap: 12px; }
.matrix-vendor { border: 1px solid var(--border-color, #ebeef5); border-radius: 10px; padding: 10px 14px; background: var(--bg-card, #fff); }
.matrix-vendor-head { display: flex; align-items: center; gap: 8px; margin-bottom: 6px; }
.matrix-prefix { background: var(--el-fill-color-light, #f4f4f5); border-radius: 4px; padding: 1px 6px; font-size: 0.78rem; color: var(--text-light, #888); }
.matrix-version { padding: 6px 0; border-top: 1px dashed var(--border-color, #eee); }
.matrix-version:first-of-type { border-top: none; }
.matrix-version-head { display: flex; align-items: center; gap: 8px; margin-bottom: 4px; }
.matrix-version-tag { font-family: Consolas, 'Courier New', monospace; font-weight: 600; color: var(--text-main, #333); }
.matrix-subs { display: flex; flex-wrap: wrap; gap: 6px; }
.matrix-sub { font-size: 0.78rem; padding: 2px 8px; border-radius: 12px; background: var(--el-fill-color-light, #f4f4f5); color: var(--text-light, #888); }
.matrix-sub-newest { background: var(--gradient-success, #67c23a); color: #fff; font-weight: 600; }
.matrix-sub-newest em { font-style: normal; margin-left: 2px; }
</style>
