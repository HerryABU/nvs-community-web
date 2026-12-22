<template>
    <!-- ============ 渠道监控（临时令牌，不落库） ============ -->
    <el-dialog v-model="monDialog" :title="monTitle" width="680px">
      <div class="ch-overview-tip">
        <template v-if="mon.locked">
          从渠道 <b>{{ mon.base_url }}</b> 进入 —— 地址已按该渠道填好。
        </template>
        <template v-else>
          想先看看一条渠道「通不通 / 还剩多少 / 最近花了多少」，又不想把它存进模型池时用这里。
          也可以直接在「渠道余额一览」里点某条渠道的「监控」，地址会自动带过来。
        </template>
        <template v-if="monSaved && monSaved.has_token">
          <br />
          <b class="mon-saved">该渠道已保存凭据</b>（令牌 …{{ monSaved.token_tail || '****' }}
          <template v-if="monSaved.user_id">· 用户 {{ monSaved.user_id }}</template>
          <template v-if="monSaved.has_model_key">· 模型密钥 …{{ monSaved.model_key_tail }}</template>），
          令牌可留空直接查询。
        </template>
        <template v-else>
          未保存时令牌只在本次查询里用，<b>不写库、不写日志</b>。
        </template>
      </div>
      <el-form label-width="96px" class="mon-form">
        <el-form-item label="渠道地址">
          <el-input v-model="mon.base_url" :disabled="mon.locked" placeholder="填站点根地址，如 https://api.example.com" />
          <span class="muted small">粘成 /api/user/self、/v1/models 这类具体接口也没关系，会自动还原成站点根</span>
        </el-form-item>
        <el-form-item label="令牌">
          <el-input v-model="mon.token" type="password" show-password
            :placeholder="monSaved && monSaved.has_token ? '留空则用已保存的令牌' : '模型密钥 sk_ 或中转站系统访问令牌 nap_'" />
          <span class="muted small">sk_ 只能查该密钥自身用量；账户余额要 nap_ 令牌 + 用户 ID</span>
        </el-form-item>
        <el-form-item label="用户 ID">
          <el-input v-model="mon.user_id" :placeholder="monSaved && monSaved.user_id ? `留空则用已保存的用户 ID（${monSaved.user_id}）` : '中转站的数字用户 ID（New-Api-User），官方渠道留空'" />
        </el-form-item>
        <el-form-item label="模型密钥">
          <el-input v-model="mon.model_key" type="password" show-password
            :placeholder="monSaved && monSaved.has_model_key ? '留空则用已保存的模型密钥' : '可选，sk_ 开头；用来探测「这条渠道能拉到多少模型」'" />
          <span class="muted small">账户令牌 nap_ 不能调模型接口，探模型列表要用 sk_</span>
        </el-form-item>
        <el-form-item label="查询方式">
          <el-select v-model="mon.kind" style="width:220px">
            <el-option label="自动判断" value="" />
            <el-option label="New API 中转站" value="newapi" />
            <el-option label="DeepSeek 官方" value="deepseek" />
            <el-option label="通用 / 自建" value="generic" />
          </el-select>
        </el-form-item>
      </el-form>

      <div v-if="monResult" class="mon-result">
        <!-- 自动纠正过什么必须说出来，否则站长不知道自己的填法有问题 -->
        <!-- 提示类（不是纠正）：例如「已使用该渠道保存的凭据」 -->
        <div v-if="monResult.notices && monResult.notices.length" class="mon-notice-list">
          <div v-for="(n, i) in monResult.notices" :key="i" class="mon-notice-item">{{ n }}</div>
        </div>
        <div v-if="monResult.warnings && monResult.warnings.length" class="mon-warn-list">
          <div v-for="(w, i) in monResult.warnings" :key="i" class="mon-warn-item">已自动纠正：{{ w }}</div>
        </div>
        <div class="mon-row">
          <span class="mon-k">连通性</span>
          <el-tag :type="monResult.probe_ok ? 'success' : (monResult.probe_skipped ? 'info' : 'danger')" size="small">
            {{ monResult.probe_ok ? '正常' : (monResult.probe_skipped ? '已跳过' : '失败') }}
          </el-tag>
          <span class="muted small" v-if="monResult.probe_ok">可用模型 {{ monResult.model_count }} 个</span>
          <span class="mon-bad small" v-else>{{ monResult.probe_error }}</span>
        </div>
        <div class="mon-row">
          <span class="mon-k">账户余额</span>
          <template v-if="monResult.balance_ok">
            <b class="ch-est">{{ fmtMoney(monResult.remaining) }} <em class="unit">{{ monResult.currency || '' }}</em></b>
            <span class="muted small">已消费 {{ fmtMoney(monResult.used) }}</span>
          </template>
          <span v-else class="mon-bad small">{{ monResult.balance_error }}</span>
        </div>
        <div class="mon-row" v-if="monResult.recent_logs && monResult.recent_logs.length">
          <span class="mon-k">最近调用</span>
          <div class="mon-logs">
            <div v-for="(l, i) in monResult.recent_logs.slice(0, 3)" :key="i" class="mon-log">
              <span class="mon-model">{{ l.model_name || '—' }}</span>
              <span class="ch-est">≈{{ fmtMoney(l.quota) }} <em class="unit">{{ monResult.currency || 'USD' }}</em></span>
              <span class="muted small">{{ fmtTok(l.tokens_in) }} / {{ fmtTok(l.tokens_out) }}</span>
            </div>
          </div>
        </div>
        <div class="mon-row" v-else-if="monResult.logs_error">
          <span class="mon-k">最近调用</span>
          <span class="muted small">{{ monResult.logs_error }}</span>
        </div>
      </div>

      <template #footer>
        <el-button @click="monDialog = false">关闭</el-button>
        <el-button :loading="monSaving" @click="saveMonitorCredentials">
          保存到渠道（加密）
        </el-button>
        <el-button type="primary" :loading="monLoading" @click="runMonitor">查询</el-button>
      </template>
    </el-dialog>
</template>

<script setup lang="ts">
import { ref, reactive, computed } from 'vue';
import { ElMessage } from 'element-plus';
import { aiApi, channelAccountApi, type AiChannelAccount } from '@/api/ai';
import { kindLabel, kindTag, kindHint, apiKindHint, fmtTok, fmtMoney } from './poolHelpers';

const monDialog = ref(false);
const monLoading = ref(false);
const mon = reactive({ base_url: '', token: '', user_id: '', model_key: '', kind: '', locked: false });
const monResult = ref<any>(null);
// 该渠道已加密保存的凭据（只含「有没有 / 尾号 / 上次结果」，绝无明文）
const monSaved = ref<AiChannelAccount | null>(null);
const monSaving = ref(false);

/** 从某个渠道进来：地址预填且锁住（站长只该填令牌和用户 ID，别再让他在地址上出错） */
async function openMonitor(baseUrl?: string) {
  monResult.value = null;
  mon.base_url = (baseUrl || '').trim();
  mon.locked = !!(baseUrl && baseUrl.trim());
  mon.token = '';
  mon.user_id = '';
  mon.model_key = '';
  mon.kind = '';
  monSaved.value = null;
  monDialog.value = true;
  if (mon.base_url) await loadSavedAccount(mon.base_url);
}

/** 查该渠道有没有保存过凭据（有就不必再粘贴一遍） */
async function loadSavedAccount(baseUrl: string) {
  try {
    const res = await channelAccountApi.get(baseUrl);
    monSaved.value = res.data?.data?.exists ? (res.data.data.account as AiChannelAccount) : null;
  } catch {
    monSaved.value = null;
  }
}

/**
 * 保存到渠道：nap_ 权限很大，服务端只存 AES-256-GCM 密文，这里传完就清空输入框。
 * 留空的字段表示「不改」，所以已保存过的渠道可以只改用户 ID。
 */
async function saveMonitorCredentials() {
  const base = mon.base_url.trim();
  if (!base) {
    ElMessage.warning('先填渠道地址');
    return;
  }
  const hasNew = !!(mon.token.trim() || mon.model_key.trim());
  if (!hasNew && !monSaved.value) {
    ElMessage.warning('至少填一项令牌或模型密钥再保存');
    return;
  }
  monSaving.value = true;
  try {
    await channelAccountApi.save({
      base_url: base,
      user_id: mon.user_id.trim() || undefined,
      access_token: mon.token.trim() || undefined,
      model_key: mon.model_key.trim() || undefined,
    });
    mon.token = '';
    mon.model_key = '';
    await loadSavedAccount(base);
    ElMessage.success('已加密保存；之后这个渠道可以直接点查询或「拉取模型」');
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '保存失败');
  } finally {
    monSaving.value = false;
  }
}

const monTitle = computed(() =>
  mon.locked ? `渠道监控 · ${mon.base_url.replace(/^https?:\/\//, '')}` : '渠道监控（临时查询，不落库）',
);

async function runMonitor() {
  if (!mon.base_url.trim() || (!mon.token.trim() && !(monSaved.value && monSaved.value.has_token))) {
    ElMessage.warning(monSaved.value?.has_token ? '渠道地址为空' : '请填写渠道地址与令牌');
    return;
  }
  monLoading.value = true;
  monResult.value = null;
  try {
    const res = await aiApi.channelMonitor({
      base_url: mon.base_url.trim(),
      token: mon.token.trim(),
      user_id: mon.user_id.trim(),
      model_key: mon.model_key.trim(),
      kind: mon.kind,
    });
    if (res.data.code === 0) monResult.value = res.data.data;
    else ElMessage.error(res.data.message || '查询失败');
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '查询失败');
  } finally {
    monLoading.value = false;
  }
}

// ---------- 渠道余额一览 ----------
defineExpose({ open: openMonitor });
</script>

<style scoped src="./pool.css"></style>
