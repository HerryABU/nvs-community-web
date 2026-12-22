<template>
    <!-- ============ 渠道卡密池（按渠道，模型共用） ============ -->
    <el-dialog v-model="ckDialog" title="渠道卡密池" width="780px">
      <div class="ch-overview-tip">
        卡密池归属<b>渠道</b>而不是模型：同一条渠道下的所有模型共用这个池，按权重轮询、连续失败自动摘除。
        模型只记录「走哪条渠道」。
        <br />当前渠道：<code class="mono">{{ ckBase }}</code>
      </div>

      <div class="key-add">
        <el-input v-model="ckForm.keys" type="textarea" :rows="3"
          placeholder="粘贴卡密，一行一把（也支持逗号分隔）；同渠道重复的会自动跳过" />
        <div class="key-add-row">
          <el-input v-model="ckForm.label" placeholder="标签（可选，留空自动编号）" style="width:200px" />
          <el-input-number v-model="ckForm.weight" :min="1" :max="100" style="width:120px" />
          <el-button type="primary" :loading="ckSaving" @click="ckAdd">添加</el-button>
          <span class="muted small">权重越大被选中概率越高</span>
        </div>
      </div>

      <el-table :data="ckList" size="small" max-height="300" stripe>
        <template #empty>
          <StateBlock state="empty" compact title="这个渠道还没有卡密"
            description="老站点升级会自动把模型里已存的密钥迁移过来；也可在上方粘贴新增。" />
        </template>
        <el-table-column prop="label" label="标签" min-width="130" show-overflow-tooltip />
        <el-table-column prop="hint" label="卡密" width="110">
          <template #default="{ row }"><span class="mono">{{ row.hint || '—' }}</span></template>
        </el-table-column>
        <el-table-column prop="weight" label="权重" width="70" />
        <el-table-column label="状态" width="150">
          <template #default="{ row }">
            <el-tag size="small" :type="row.enabled ? 'success' : 'info'">{{ row.enabled ? '启用' : '停用' }}</el-tag>
            <span v-if="row.fail_count > 0" class="key-fail">连败 {{ row.fail_count }}</span>
          </template>
        </el-table-column>
        <el-table-column label="累计 成功/失败" width="130">
          <template #default="{ row }">
            <span class="muted small">{{ row.success_total }} / {{ row.fail_total }}</span>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="190">
          <template #default="{ row }">
            <el-button link size="small" :loading="row._testing" @click="ckTest(row)">测试</el-button>
            <el-button link size="small" @click="ckToggle(row)">{{ row.enabled ? '停用' : '启用' }}</el-button>
            <el-button link size="small" type="danger" @click="ckRemove(row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>
      <template #footer>
        <el-button @click="onMonitor">监控这个渠道（临时令牌，不落库）</el-button>
        <el-button type="primary" @click="ckDialog = false">关闭</el-button>
      </template>
    </el-dialog>
</template>

<script setup lang="ts">
import { ref, reactive } from 'vue';
import { ElMessage, ElMessageBox } from 'element-plus';
import { aiApi } from '@/api/ai';
const emit = defineEmits<{ changed: []; 'open-monitor': [url: string] }>();
function onMonitor() { emit('open-monitor', ckBase.value); }
const ckDialog = ref(false);
const ckBase = ref('');
const ckSaving = ref(false);
const ckList = ref<any[]>([]);
const ckStats = ref<Record<string, { total: number; enabled: number; disabled: number }>>({});
const ckForm = reactive({ keys: '', label: '', weight: 1 });

async function ckOpen(baseURL: string) {
  ckBase.value = baseURL;
  ckDialog.value = true;
  ckForm.keys = '';
  ckForm.label = '';
  ckForm.weight = 1;
  await ckReload();
}

async function ckReload() {
  if (!ckBase.value) return;
  try {
    const res = await aiApi.channelKeys(ckBase.value);
    if (res.data.code === 0) {
      ckList.value = res.data.data.list || [];
      const enabled = ckList.value.filter((k) => k.enabled).length;
      ckStats.value = { ...ckStats.value, [ckBase.value]: { total: ckList.value.length, enabled, disabled: ckList.value.length - enabled } };
    }
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '读取卡密失败');
  }
}

async function ckAdd() {
  if (!ckForm.keys.trim()) {
    ElMessage.warning('请粘贴至少一把卡密');
    return;
  }
  ckSaving.value = true;
  try {
    const res = await aiApi.addChannelKeys({
      base_url: ckBase.value, keys: ckForm.keys, label: ckForm.label, weight: ckForm.weight,
    });
    if (res.data.code === 0) {
      ElMessage.success(res.data.data.message);
      ckForm.keys = '';
      await ckReload();
      emit('changed');
    } else {
      ElMessage.error(res.data.message || '添加失败');
    }
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '添加失败');
  } finally {
    ckSaving.value = false;
  }
}

async function ckToggle(row: any) {
  try {
    await aiApi.updateChannelKey(row.id, { base_url: ckBase.value, enabled: !row.enabled });
    await ckReload();
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '操作失败');
  }
}

async function ckRemove(row: any) {
  try {
    await ElMessageBox.confirm(`删除卡密「${row.label || row.hint}」？此操作不可恢复。`, '确认删除', { type: 'warning' });
  } catch { return; }
  try {
    await aiApi.deleteChannelKey(row.id);
    ElMessage.success('已删除');
    await ckReload();
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '删除失败');
  }
}

async function ckTest(row: any) {
  row._testing = true;
  try {
    const res = await aiApi.testChannelKey(row.id, ckBase.value);
    const d = res.data?.data;
    if (d?.ok) ElMessage.success(`连通正常，可用模型 ${d.model_count ?? '?'} 个`);
    else ElMessage.error(d?.error || '连通失败');
    await ckReload();
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '测试失败');
  } finally {
    row._testing = false;
  }
}

// ---------- 渠道监控（临时令牌，不落库） ----------
defineExpose({ open: ckOpen });
</script>

<style scoped src="./pool.css"></style>
