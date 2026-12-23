<template>
  <div class="admin-page">
    <AdminHeader title="违禁词库" subtitle="标记 / 删除 / 替换 · 关键词 + 正则双模式 · 可配置适用范围" :icon="Warning" />
    <div class="admin-page-body admin-panel">
      <el-tabs v-model="activeTab">
        <!-- ═══════════ Tab 1: 规则管理 ═══════════ -->
        <el-tab-pane label="规则管理" name="rules">
          <el-alert
            type="info"
            :closable="false"
            show-icon
            style="margin-bottom: 16px"
            title="违禁词规则库"
            description="规则在章节、评论、论坛、博客等用户内容保存前动态应用（Go RE2 正则语法），修改后立即生效。动作「标记」= 命中内容正常保存但进入下方待审列表，由管理员处理；「删除」= 删除匹配内容；「替换」= 替换为指定文本。匹配方式「关键词」= 字面匹配自动转义，填词即用；「正则」= 支持 (?i) 忽略大小写、(?m) 多行、\p{Han} Unicode 属性等全方位正则。"
          />

          <div class="admin-toolbar">
            <el-button type="primary" size="small" @click="editRef.openAdd()"><el-icon><Plus /></el-icon> 新增违禁词</el-button>
            <el-button size="small" @click="testRef.open()"><el-icon><Search /></el-icon> 测试规则</el-button>
            <el-button size="small" @click="loadWords" :loading="loading"><el-icon><Refresh /></el-icon> 刷新</el-button>
            <el-button size="small" type="success" plain @click="doExport"><el-icon><Download /></el-icon> 导出 JSON</el-button>
            <el-button size="small" type="success" plain @click="importRef.open()"><el-icon><Upload /></el-icon> 导入 JSON</el-button>
            <el-button size="small" type="primary" plain @click="augmentRef.open()"><el-icon><MagicStick /></el-icon> 补充违禁词</el-button>
            <el-button size="small" type="warning" plain @click="switchToFlags"><el-icon><Warning /></el-icon> 待审列表（{{ pendingCount }}）</el-button>
            <el-button size="small" type="danger" plain @click="dedupeWords"><el-icon><Delete /></el-icon> 清理重复词</el-button>
          </div>

          <!-- 分组筛选 + 批量操作：同一分类的词就是一个组（如「赌博」），
               选中整组后一次改动作，不必逐条点开 -->
          <div class="admin-toolbar" style="flex-wrap: wrap; gap: 8px">
            <el-input v-model="wordSearch" size="small" clearable placeholder="搜索规则名 / 违禁词 / 分类 / 标签" style="width: 260px"
              @keyup.enter="wordPage = 1; loadWords()" @clear="wordPage = 1; loadWords()">
              <template #prefix><el-icon><Search /></el-icon></template>
              <template #append>
                <el-button @click="wordPage = 1; loadWords()">搜索</el-button>
              </template>
            </el-input>
            <el-select v-model="groupFilter" size="small" clearable filterable allow-create placeholder="按分组（分类）筛选" style="width: 180px">
              <el-option v-for="g in groups" :key="g.name" :label="`${g.name}（${g.count}）`" :value="g.name" />
            </el-select>
            <template v-if="selectedWords.length">
              <span class="muted small">已选 {{ selectedWords.length }} 条</span>
              <el-select v-model="batchAction" size="small" placeholder="批量改动作" style="width: 130px">
                <el-option label="标记" value="mark" />
                <el-option label="删除" value="delete" />
                <el-option label="替换" value="replace" />
              </el-select>
              <el-select v-model="batchCategory" size="small" filterable allow-create default-first-option placeholder="批量归类" style="width: 150px">
                <el-option v-for="c in presetCategories" :key="c" :label="c" :value="c" />
              </el-select>
              <el-button size="small" type="primary" plain :loading="batchLoading" @click="applyBatchUpdate">应用批量修改</el-button>
              <el-button size="small" type="danger" plain @click="applyBatchDelete">批量删除</el-button>
            </template>
          </div>

          <el-table :data="pagedWords" v-loading="loading" style="width: 100%"
            row-key="id" @selection-change="onWordSelection">
            <el-table-column type="selection" width="44" />
            <el-table-column prop="id" label="ID" width="60" />
            <el-table-column prop="name" label="规则名称" min-width="130" />
            <el-table-column label="匹配方式" width="90">
              <template #default="{ row }">
                <el-tag size="small" :type="row.match_type === 'regex' ? 'info' : 'success'">{{ row.match_type === 'regex' ? '正则' : '关键词' }}</el-tag>
              </template>
            </el-table-column>
            <el-table-column label="违禁词 / 正则" min-width="200" show-overflow-tooltip>
              <template #default="{ row }">
                <code class="rule-pattern">{{ row.pattern }}</code>
              </template>
            </el-table-column>
            <el-table-column label="动作" width="90">
              <template #default="{ row }">
                <el-tag size="small" :type="actionTag(row.action)">{{ actionLabel(row.action) }}</el-tag>
              </template>
            </el-table-column>
            <el-table-column label="分类" width="120">
              <template #default="{ row }">
                <el-tag v-if="row.category" size="small" :type="categoryTag(row.category)" effect="plain">{{ row.category }}</el-tag>
                <span v-else class="muted">—</span>
                <div v-if="row.tags" class="row-tags">{{ row.tags }}</div>
              </template>
            </el-table-column>
            <el-table-column label="替换文本" width="110">
              <template #default="{ row }">
                <span v-if="row.action === 'replace' && row.replacement" class="rule-replace">{{ row.replacement }}</span>
                <span v-else class="muted">—</span>
              </template>
            </el-table-column>
            <el-table-column label="适用范围" width="170">
              <template #default="{ row }">
                <div v-if="row.scope === 'all' || !row.scope"><el-tag size="small" type="primary" effect="plain">全部内容</el-tag></div>
                <div v-else style="display: flex; flex-wrap: wrap; gap: 4px">
                  <el-tag v-for="s in (row.scope || '').split(',')" :key="s" size="small" effect="plain">{{ scopeLabel(s) }}</el-tag>
                </div>
              </template>
            </el-table-column>
            <el-table-column label="状态" width="80">
              <template #default="{ row }">
                <el-switch :model-value="row.enabled" @change="(v: any) => toggleEnabled(row, v)" />
              </template>
            </el-table-column>
            <el-table-column prop="description" label="说明" min-width="140" show-overflow-tooltip />
            <el-table-column label="操作" width="220" fixed="right">
              <template #default="{ row }">
                <el-button size="small" @click="editRef.openEdit(row)">编辑</el-button>
                <el-button size="small" @click="testRef.open(row)">测试</el-button>
                <el-button size="small" type="danger" @click="removeWord(row)">删除</el-button>
              </template>
            </el-table-column>
            <template #empty><EmptyState icon="📭" text="暂无违禁词" description="点击「新增违禁词」添加" /></template>
          </el-table>
          <!-- 规则太多时全铺一页很难找，前端本地分页（数据本来就是全量拉取） -->
          <div style="margin-top: 12px; display: flex; justify-content: flex-end">
            <el-pagination
              layout="prev, pager, next, total, sizes"
              :total="filteredWords.length"
              :page-sizes="[20, 50, 100, 200]"
              :page-size="wordPageSize"
              :current-page="wordPage"
              @current-change="wordPage = $event"
              @size-change="(s: number) => { wordPageSize = s; wordPage = 1 }"
            />
          </div>
        </el-tab-pane>

        <!-- ═══════════ Tab 2: 标记待审 ═══════════ -->
        <el-tab-pane :label="`标记待审${pendingCount > 0 ? '（' + pendingCount + '）' : ''}`" name="flags">
          <el-alert
            type="warning"
            :closable="false"
            show-icon
            style="margin-bottom: 16px"
            title="标记待审"
            description="以下内容命中了「标记」动作的违禁词规则，内容已正常发布但被标记。请逐条审核：确认违规可「确认并删除」（软删除 + 留证），误报可「放行」。"
          />

          <div class="admin-toolbar">
            <el-radio-group v-model="flagStatus" size="small" @change="loadFlags">
              <el-radio-button value="">全部</el-radio-button>
              <el-radio-button value="pending">待审</el-radio-button>
              <el-radio-button value="confirmed">已确认违规</el-radio-button>
              <el-radio-button value="dismissed">已放行</el-radio-button>
            </el-radio-group>
            <el-button size="small" @click="loadFlags" :loading="flagLoading"><el-icon><Refresh /></el-icon> 刷新</el-button>
          </div>

          <el-table :data="flags" v-loading="flagLoading" style="width: 100%">
            <el-table-column prop="id" label="ID" width="60" />
            <el-table-column label="内容类型" width="90">
              <template #default="{ row }">
                <el-tag size="small" effect="plain">{{ contentTypeLabel(row.content_type) }}</el-tag>
              </template>
            </el-table-column>
            <el-table-column label="内容ID" width="70">
              <template #default="{ row }">
                <span class="mono">{{ row.content_id }}</span>
              </template>
            </el-table-column>
            <el-table-column label="作者ID" width="70">
              <template #default="{ row }">
                <span class="mono">{{ row.user_id }}</span>
              </template>
            </el-table-column>
            <el-table-column label="标题 / 片段" min-width="240" show-overflow-tooltip>
              <template #default="{ row }">
                <div v-if="row.content_title" class="flag-title">{{ row.content_title }}</div>
                <div class="flag-snippet">{{ row.snippet || '—' }}</div>
              </template>
            </el-table-column>
            <el-table-column label="命中违禁词" min-width="150">
              <template #default="{ row }">
                <div style="display: flex; flex-wrap: wrap; gap: 4px">
                  <el-tag v-for="(m, i) in (row.matched_list || [])" :key="i" size="small" type="danger">{{ m }}</el-tag>
                  <span v-if="!(row.matched_list || []).length" class="muted">—</span>
                </div>
              </template>
            </el-table-column>
            <el-table-column label="状态" width="100">
              <template #default="{ row }">
                <el-tag size="small" :type="flagStatusTag(row.status)">{{ flagStatusLabel(row.status) }}</el-tag>
              </template>
            </el-table-column>
            <el-table-column label="时间" width="165">
              <template #default="{ row }">{{ formatTime(row.created_at) }}</template>
            </el-table-column>
            <el-table-column label="操作" width="220" fixed="right">
              <template #default="{ row }">
                <template v-if="row.status === 'pending'">
                  <el-button size="small" type="danger" @click="handleFlag(row, 'confirmed', true)">确认并删除</el-button>
                  <el-button size="small" type="primary" plain @click="handleFlag(row, 'confirmed', false)">确认违规</el-button>
                  <el-button size="small" @click="handleFlag(row, 'dismissed')">放行</el-button>
                </template>
                <span v-else class="muted">{{ row.note || '已处理' }}</span>
              </template>
            </el-table-column>
            <template #empty><EmptyState icon="🔍" text="暂无标记记录" /></template>
          </el-table>

          <div style="margin-top: 12px; display: flex; justify-content: flex-end">
            <el-pagination
              layout="prev, pager, next, total"
              :total="flagTotal"
              :page-size="flagPageSize"
              :current-page="flagPage"
              @current-change="flagPage = $event; loadFlags()"
            />
          </div>
        </el-tab-pane>
      </el-tabs>
    </div>

      <BadWordEditDialog ref="editRef" @changed="refreshRules" />
      <BadWordTestDialog ref="testRef" />
      <BadWordImportDialog ref="importRef" @changed="refreshRules" />
      <BadWordAugmentDialog ref="augmentRef" @changed="refreshRules" />
  </div>
</template>
<script setup lang="ts">
import { ref, reactive, computed, onMounted } from 'vue';
import { Plus, Search, Refresh, Warning, Download, Upload, MagicStick, Delete } from '@element-plus/icons-vue';
import AdminHeader from '@/components/admin/AdminHeader.vue';
import { adminApi } from '@/api/admin';
import { ElMessage, ElMessageBox } from 'element-plus';
import StateBlock from '@/components/common/StateBlock.vue';
import BadWordEditDialog from './parts/BadWordEditDialog.vue';
import BadWordTestDialog from './parts/BadWordTestDialog.vue';
import BadWordImportDialog from './parts/BadWordImportDialog.vue';
import BadWordAugmentDialog from './parts/BadWordAugmentDialog.vue';
import { searchModeLabel, actionTag, actionLabel, scopeLabel, contentTypeLabel, flagStatusTag, flagStatusLabel, formatTime, categoryTag } from './parts/badwordHelpers';

const activeTab = ref('rules');

// 预设分类（可自定义扩展：前端 allow-create 允许输入新分类）
const presetCategories = ['政治', '色情', '暴力', '赌博', '诈骗', '广告', '违禁品', '辱骂', '其他'];

// ═══════════ 规则管理 ═══════════
const words = ref<any[]>([]);
const loading = ref(false);
const flags = ref<any[]>([]);
const flagLoading = ref(false);
const flagStatus = ref('pending');
const flagPage = ref(1);
const flagPageSize = 20;
const flagTotal = ref(0);
const pendingCount = ref(0);

const groups = ref<{ name: string; count: number }[]>([]);
const wordSearch = ref('');
const groupFilter = ref('');
const wordPage = ref(1);
const wordPageSize = ref(20);
const selectedWords = ref<any[]>([]);
const batchAction = ref('');
const batchCategory = ref('');
const batchLoading = ref(false);

const filteredWords = computed(() => {
  const g = groupFilter.value.trim();
  return g ? words.value.filter((w: any) => (w.category || '未分类') === g) : words.value;
});
const pagedWords = computed(() => {
  const start = (wordPage.value - 1) * wordPageSize.value;
  return filteredWords.value.slice(start, start + wordPageSize.value);
});

function onWordSelection(rows: any[]) {
  selectedWords.value = rows || [];
}

async function loadGroups() {
  try {
    const res = await adminApi.getBadWordGroups();
    groups.value = res.data.data?.groups || [];
  } catch { /* ignore */ }
}

async function applyBatchUpdate() {
  const ids = selectedWords.value.map((w: any) => w.id).filter(Boolean);
  if (!ids.length) { ElMessage.warning('请先勾选要修改的违禁词'); return; }
  if (!batchAction.value && !batchCategory.value) { ElMessage.warning('请选择动作或分类'); return; }
  batchLoading.value = true;
  try {
    const payload: any = { ids };
    if (batchAction.value) payload.action = batchAction.value;
    if (batchCategory.value) payload.category = batchCategory.value;
    const res = await adminApi.batchUpdateBadWords(payload);
    ElMessage.success(`已修改 ${res.data.data?.updated ?? ids.length} 条`);
    batchAction.value = '';
    batchCategory.value = '';
    selectedWords.value = [];
    await Promise.all([loadWords(), loadGroups()]);
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '批量修改失败');
  } finally {
    batchLoading.value = false;
  }
}

async function applyBatchDelete() {
  const ids = selectedWords.value.map((w: any) => w.id).filter(Boolean);
  if (!ids.length) { ElMessage.warning('请先勾选要删除的违禁词'); return; }
  try {
    await ElMessageBox.confirm(`将删除选中的 ${ids.length} 条违禁词规则，此操作不可恢复。`, '确认批量删除', {
      type: 'warning', confirmButtonText: '确认删除', cancelButtonText: '取消',
    });
  } catch { return; }
  try {
    const res = await adminApi.batchDeleteBadWords(ids);
    ElMessage.success(`已删除 ${res.data.data?.deleted ?? ids.length} 条`);
    selectedWords.value = [];
    await Promise.all([loadWords(), loadGroups()]);
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '批量删除失败');
  }
}

async function dedupeWords() {
  try {
    await ElMessageBox.confirm(
      '将按「匹配方式 + 违禁词」清理重复规则，同一组只保留最早创建的一条。规则名不同但词相同的会被合并。',
      '清理重复词',
      { type: 'warning', confirmButtonText: '确认清理', cancelButtonText: '取消' },
    );
  } catch { return; }
  try {
    const res = await adminApi.dedupeBadWords();
    ElMessage.success(res.data.data?.message || '已清理重复词');
    await Promise.all([loadWords(), loadGroups()]);
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '清理失败');
  }
}

async function loadWords() {
  loading.value = true;
  try {
    const res = await adminApi.getBadWords(wordSearch.value.trim());
    words.value = res.data.data || [];
    // 筛选/删除后当前页可能越界，拉回最后一页
    if ((wordPage.value - 1) * wordPageSize.value >= words.value.length) wordPage.value = 1;
  } catch { /* ignore */ }
  loading.value = false;
}

async function loadFlags() {
  flagLoading.value = true;
  try {
    const res = await adminApi.getBadWordFlags({ status: flagStatus.value, page: flagPage.value, page_size: flagPageSize });
    const d = res.data.data || {};
    flags.value = d.items || [];
    flagTotal.value = d.total || 0;
    pendingCount.value = d.pending_count ?? 0;
  } catch { /* ignore */ }
  flagLoading.value = false;
}

async function loadPendingCount() {
  try {
    const res = await adminApi.getBadWordFlags({ status: 'pending', page: 1, page_size: 1 });
    pendingCount.value = (res.data.data || {}).total || 0;
  } catch { /* ignore */ }
}

function switchToFlags() {
  activeTab.value = 'flags';
  flagStatus.value = 'pending';
  loadFlags();
}

async function toggleEnabled(row: any, v: boolean) {
  try {
    await adminApi.updateBadWord(row.id, { enabled: v });
    row.enabled = v;
    ElMessage.success(v ? '已启用' : '已禁用');
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '操作失败');
    await loadWords();
  }
}

async function removeWord(row: any) {
  try {
    await ElMessageBox.confirm(`确定要删除违禁词「${row.name}」吗？`, '确认删除', { type: 'warning' });
    await adminApi.deleteBadWord(row.id);
    ElMessage.success('已删除');
    await Promise.all([loadWords(), loadGroups()]);
  } catch { /* cancelled */ }
}

async function handleFlag(row: any, status: string, deleteContent = false) {
  const label = status === 'confirmed' ? (deleteContent ? '确认违规并删除该内容？删除将软删除并留证，可追溯。' : '确认该内容违规？') : '确认该内容为误报并放行？';
  try {
    await ElMessageBox.confirm(label, status === 'dismissed' ? '放行' : '确认违规', { type: 'warning' });
    await adminApi.handleBadWordFlag(row.id, { status, delete_content: deleteContent });
    ElMessage.success(deleteContent ? '已确认违规并删除内容' : '已处理');
    await loadFlags();
    await loadPendingCount();
  } catch { /* cancelled */ }
}

// ═══════════ 展示辅助 ═══════════
// ═══════════ 导出 / 导入 JSON ═══════════
async function doExport() {
  try {
    const res = await adminApi.exportBadWords();
    const data = res.data?.data || [];
    const blob = new Blob([JSON.stringify(data, null, 2)], { type: 'application/json;charset=utf-8' });
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = `bad-words-${new Date().toISOString().slice(0, 10)}.json`;
    a.click();
    URL.revokeObjectURL(url);
    ElMessage.success(`已导出 ${data.length} 条规则`);
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '导出失败');
  }
}

onMounted(() => {
  loadWords();
  loadGroups();
  loadPendingCount();
});
const editRef = ref<any>(null);
const testRef = ref<any>(null);
const importRef = ref<any>(null);
const augmentRef = ref<any>(null);

async function refreshRules() {
  await loadWords();
  await loadGroups();
  await loadPendingCount();
}
</script>

<style scoped src="./parts/badwords.css"></style>
