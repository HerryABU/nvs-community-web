<template>
    <!-- ============ 从渠道拉取模型对话框（L5：输入渠道地址 + key 拉出模型清单） ============ -->
    <el-dialog v-model="pullDialogVisible" title="从渠道拉取模型" width="820px" :close-on-click-modal="false">
      <div class="pull-step">
        <el-alert type="info" :closable="false" show-icon
          style="margin-bottom:12px"
          title="输入上游渠道地址与密钥，一键拉出该渠道全部模型；勾选需要导入的，导入后默认对用户隐藏，到密钥池补密钥并手动开放可见性即可。"
        />
        <el-form label-width="110px" inline>
          <el-form-item label="上游地址" required style="width:420px">
            <el-input v-model="pullForm.base_url" placeholder="如 https://api.openai.com/v1（不含 /chat/completions）" />
          </el-form-item>
          <el-form-item label="API Key">
            <el-input
              v-model="pullForm.api_key"
              placeholder="留空则用该渠道已加密保存的密钥"
              style="width: 240px"
              type="password"
              show-password
            />
            <span class="muted small" style="margin-left: 8px">
              先「监控 → 保存到渠道」后，这里就能留空
            </span>
          </el-form-item>
          <el-form-item>
            <el-button type="primary" :loading="pulling" @click="doPull">拉取模型</el-button>
          </el-form-item>
        </el-form>

        <div v-if="pullError" class="pull-error">{{ pullError }}</div>

        <div v-if="pullList.length" class="pull-result">
          <div class="pull-result-head">
            <span class="muted small">共 {{ pullList.length }} 个模型，已选 {{ pullSelected.length }} 个</span>
            <span class="pull-result-ops">
              <el-popover placement="bottom-end" :width="230" trigger="click">
                <template #reference>
                  <el-button size="small">列显示</el-button>
                </template>
                <div class="pull-col-toggles">
                  <div class="pull-col-title">按需显示拆解字段</div>
                  <el-checkbox v-for="c in PULL_COLS" :key="c.key" v-model="pullCols[c.key]">{{ c.label }}</el-checkbox>
                  <div class="pull-col-tip">模型名会被拆成「家族 / 版本 / 类型 / 子号」四段，便于按档位与快照筛选</div>
                </div>
              </el-popover>
              <el-button size="small" @click="toggleAllPull(true)">全选</el-button>
              <el-button size="small" @click="toggleAllPull(false)">取消全选</el-button>
            </span>
          </div>
          <el-table ref="pullTableRef" :data="pullList" max-height="360" @selection-change="onPullSelection">
            <el-table-column type="selection" width="46" />
            <el-table-column prop="alias" label="展示别名" min-width="150" show-overflow-tooltip />
            <el-table-column prop="raw_id" label="上游模型 ID" min-width="180" show-overflow-tooltip />
            <el-table-column v-if="pullCols.family" prop="prefix" label="模型大名" width="110" show-overflow-tooltip />
            <el-table-column v-if="pullCols.version" prop="version" label="版本" width="80" />
            <el-table-column v-if="pullCols.variant" prop="variant" label="类型" width="120" show-overflow-tooltip />
            <el-table-column v-if="pullCols.build" prop="build" label="子号" width="110" show-overflow-tooltip />
            <el-table-column v-if="pullCols.vendor" prop="vendor" label="厂商" width="100" />
            <el-table-column v-if="pullCols.channel" prop="channel" label="渠道" width="100" />
            <el-table-column label="类别" width="100">
              <template #default="{ row }"><el-tag size="small" :type="kindTag(row.category)">{{ kindLabel(row.category) }}</el-tag></template>
            </el-table-column>
            <el-table-column label="导入后对用户可见" width="140">
              <template #default="{ row }"><el-switch v-model="row.user_visible" size="small" /></template>
            </el-table-column>
          </el-table>
          <div class="pull-import-bar">
            <el-input v-model="pullChannel" placeholder="渠道分组名（如 openai / 我的中转），留空按推断分组" style="width:260px" />
            <el-button type="success" :loading="importing" :disabled="!pullSelected.length" @click="doImport">导入选中（{{ pullSelected.length }}）</el-button>
          </div>
        </div>
      </div>
    </el-dialog>
</template>

<script setup lang="ts">
import { ref, reactive } from 'vue';
import { ElMessage } from 'element-plus';
import { aiApi, type ProviderModelSuggestion } from '@/api/ai';
import { kindLabel, kindTag, kindHint, apiKindHint, fmtTok, fmtMoney } from './poolHelpers';

// 站长可按需勾选显示哪几列，避免默认表格过宽。
const PULL_COLS = [
  { key: 'family', label: '模型大名（如 deepseek）' },
  { key: 'version', label: '版本（如 v4.1）' },
  { key: 'variant', label: '类型（如 flash / pro）' },
  { key: 'build', label: '子号（如 1017）' },
  { key: 'vendor', label: '厂商' },
  { key: 'channel', label: '渠道' },
] as const;
const pullCols = reactive<Record<string, boolean>>({
  family: true, version: true, variant: true, build: true, vendor: false, channel: true,
});

const emit = defineEmits<{ changed: [] }>();
const pullDialogVisible = ref(false);
const pullForm = reactive({ base_url: '', api_key: '' });
const pullList = ref<ProviderModelSuggestion[]>([]);
const pullSelected = ref<ProviderModelSuggestion[]>([]);
const pulling = ref(false);
const importing = ref(false);
const pullError = ref('');
const pullChannel = ref('');
const pullTableRef = ref<any>(null);

/** 打开拉取弹窗；传 baseUrl 时预填该渠道（密钥可留空，后端会用已加密保存的那份） */
function openPull(baseUrl?: string) {
  pullForm.base_url = (baseUrl || '').trim();
  pullForm.api_key = '';
  pullList.value = [];
  pullSelected.value = [];
  pullError.value = '';
  pullChannel.value = '';
  pullDialogVisible.value = true;
}

async function doPull() {
  if (!pullForm.base_url.trim()) {
    ElMessage.warning('请填写上游地址');
    return;
  }
  pulling.value = true;
  pullError.value = '';
  pullList.value = [];
  pullSelected.value = [];
  try {
    const res = await aiApi.pullModels({ base_url: pullForm.base_url.trim(), api_key: pullForm.api_key.trim() });
    if (res.data.code === 0) {
      pullList.value = (res.data.data.items || []).map((it) => ({ ...it, user_visible: false }));
      if (!pullList.value.length) {
        pullError.value = '该渠道未返回任何模型（可能是地址错误、密钥无效，或上游不支持 /models 端点）';
      }
    } else {
      // 后端明确返回失败时也要显示，否则弹窗看起来只是「没反应」
      pullError.value = res.data?.message || '拉取失败，请检查上游地址和密钥';
    }
  } catch (e: any) {
    pullError.value = e?.response?.data?.message || '拉取失败';
  }
  pulling.value = false;
}

function onPullSelection(rows: any[]) {
  pullSelected.value = rows as ProviderModelSuggestion[];
}

function toggleAllPull(v: boolean) {
  // Element Plus 表格多选由内部维护，这里通过 ref 触发：
  const tbl = pullTableRef.value;
  if (!tbl) return;
  if (v) pullList.value.forEach((r) => tbl.toggleRowSelection(r, true));
  else tbl.clearSelection();
}

async function doImport() {
  if (!pullSelected.value.length) {
    ElMessage.warning('请先勾选要导入的模型');
    return;
  }
  importing.value = true;
  try {
    const res = await aiApi.importModels({
      base_url: pullForm.base_url.trim(),
      api_key: pullForm.api_key.trim(),
      channel: pullChannel.value.trim(),
      items: pullSelected.value.map((it) => ({
        raw_id: it.raw_id,
        alias: it.alias,
        vendor: it.vendor,
        category: it.category,
        user_visible: it.user_visible,
      })),
    });
    if (res.data.code === 0) {
      const d = res.data.data || { created: 0 };
      const detail = [`新增 ${d.created}`];
      if (d.skipped) detail.push(`跳过 ${d.skipped} 个已存在`);
      if (d.failed) detail.push(`${d.failed} 个失败（已记服务端日志）`);
      ElMessage.success(d.created > 0
        ? `已导入：${detail.join('，')}。新模型默认隐藏，到密钥池补密钥并开放可见性`
        : `没有新增模型（${detail.join('，')}）`);
      pullDialogVisible.value = false;
      emit('changed');
    } else {
      // 与 doPull 同样的问题：后端明确返回失败时不能静默，否则弹窗像没反应
      ElMessage.error(res.data?.message || '导入失败，请检查地址与密钥');
    }
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '导入失败');
  }
  importing.value = false;
}
defineExpose({ open: openPull });
</script>

<style scoped src="./pool.css"></style>
