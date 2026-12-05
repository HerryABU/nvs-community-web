<template>
  <div class="admin-page">
    <AdminHeader title="功能开关" subtitle="站长可暂时关闭整块功能 · 用户访问对应页面与接口将被拒绝" :icon="SwitchButton" />
    <div class="admin-page-body admin-panel">
      <el-alert type="warning" :closable="false" show-icon
        title="关闭后用户访问对应路径会被后端直接打回（403）"
        description="前端入口会同步隐藏，但真正的拦截在服务端：绕过前端直接改 URL 或裸调接口同样无效。管理后台、登录与建站流程不受影响。" />

      <div class="feature-card">
        <div class="feature-head">
          <h3>功能列表 <span class="feature-sub">共 {{ features.length }} 项，默认全部开启</span></h3>
          <div class="feature-actions">
            <el-button size="small" :loading="loading" @click="onReloadClick">重新加载</el-button>
            <el-button size="small" type="primary" :loading="saving" :disabled="!dirty" @click="onSaveClick">保存设置</el-button>
          </div>
        </div>

        <el-table :data="features" v-loading="loading" style="width: 100%" row-key="key">
          <el-table-column label="功能" min-width="160">
            <template #default="{ row }">
              <strong>{{ row.label }}</strong>
              <div class="feature-key">{{ row.key }}</div>
            </template>
          </el-table-column>
          <el-table-column label="说明" min-width="240" prop="description" show-overflow-tooltip />
          <el-table-column label="页面路径" min-width="220" show-overflow-tooltip>
            <template #default="{ row }">/{{ (row.paths || []).slice(0, 4).join(' · /') }}</template>
          </el-table-column>
          <el-table-column label="状态" width="120" align="center">
            <template #default="{ row }">
              <el-tag :type="draft[row.key] ? 'success' : 'danger'" size="small" effect="plain">
                {{ draft[row.key] ? '开启' : '已关闭' }}
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column label="开关" width="100" align="center">
            <template #default="{ row }">
              <el-switch v-model="draft[row.key]" @change="onToggleChange" />
            </template>
          </el-table-column>
          <template #empty><el-empty description="暂无可配置功能" /></template>
        </el-table>

        <div class="feature-foot">
          <el-button size="small" plain @click="onEnableAllClick">全部开启</el-button>
          <span v-if="dirty" class="feature-dirty">有未保存的改动</span>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, computed, onMounted } from 'vue';
import { ElMessage } from 'element-plus';
import { SwitchButton } from '@element-plus/icons-vue';
import AdminHeader from '@/components/admin/AdminHeader.vue';
import { adminApi } from '@/api/admin';

interface FeatureItem {
  key: string;
  label: string;
  description: string;
  paths: string[];
  apiPrefixes: string[];
  enabled: boolean;
}

const features = ref<FeatureItem[]>([]);
const draft = reactive<Record<string, boolean>>({});
const saved = reactive<Record<string, boolean>>({});
const loading = ref(false);
const saving = ref(false);
const dirty = computed(() => features.value.some((f) => !!draft[f.key] !== !!saved[f.key]));

async function load() {
  loading.value = true;
  try {
    const res = await adminApi.getFeatureToggles();
    const list = res.data.data?.features || [];
    features.value = list;
    for (const f of list) {
      draft[f.key] = !!f.enabled;
      saved[f.key] = !!f.enabled;
    }
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '加载功能开关失败');
  } finally {
    loading.value = false;
  }
}

function onToggleChange() { /* draft 已由 v-model 更新，dirty 计算属性自动生效 */ }

function onEnableAllClick() {
  for (const f of features.value) draft[f.key] = true;
}

async function onSaveClick() {
  saving.value = true;
  try {
    await adminApi.saveFeatureToggles({ ...draft });
    for (const f of features.value) saved[f.key] = !!draft[f.key];
    ElMessage.success('功能开关已保存，立即生效');
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '保存失败');
  } finally {
    saving.value = false;
  }
}

function onReloadClick() { void load(); }

onMounted(load);
</script>

<style scoped>
.feature-card { padding: 16px 18px; margin-top: 18px; border: 1px solid var(--border-color); border-radius: 10px; background: var(--bg-card); }
.feature-head { display: flex; justify-content: space-between; align-items: center; gap: 12px; margin-bottom: 14px; }
.feature-head h3 { margin: 0; font-size: 1rem; }
.feature-sub { font-size: 0.78rem; font-weight: normal; color: var(--text-muted); margin-left: 6px; }
.feature-actions { display: flex; gap: 8px; }
.feature-key { font-family: monospace; font-size: 0.72rem; color: var(--text-muted); }
.feature-foot { display: flex; align-items: center; gap: 12px; margin-top: 14px; }
.feature-dirty { font-size: 0.78rem; color: var(--color-text-warning); }
/* 中文表格：Element Plus 默认会在字中间折断并让标签竖排 */
:deep(.el-table .cell) { white-space: nowrap; word-break: normal; }
</style>
