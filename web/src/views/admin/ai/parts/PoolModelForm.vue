<template>
    <!-- ============ 创建 / 编辑对话框 ============ -->
    <el-dialog v-model="dialogVisible" :title="editing ? '编辑模型' : '添加模型'" width="560px">
      <el-form :model="form" label-width="110px">
        <el-form-item label="类型" required>
          <el-radio-group v-model="form.kind">
            <el-radio-button value="chat">对话</el-radio-button>
            <el-radio-button value="image">绘画</el-radio-button>
            <el-radio-button value="video">视频</el-radio-button>
          </el-radio-group>
          <div class="kind-hint">{{ kindHint(form.kind) }}</div>
        </el-form-item>
        <el-form-item label="展示名" required>
          <el-input v-model="form.name" placeholder="作者可见的名称，如：默认模型" maxlength="64" />
        </el-form-item>
        <el-form-item label="上游模型 ID" required>
          <el-input v-model="form.model_id" placeholder="如 gpt-4o-mini / deepseek-chat" maxlength="128" />
        </el-form-item>
        <el-form-item label="上游地址" required>
          <el-input v-model="form.base_url" placeholder="如 https://api.openai.com/v1（不含 /chat/completions）" />
        </el-form-item>
        <el-form-item label="快速预设">
          <el-select v-model="presetKey" clearable filterable placeholder="选择厂商预设，一键填充上游参数" style="width:100%" @change="applyPreset">
            <el-option v-for="p in presets" :key="p.key" :label="`${p.name} · ${kindLabel(p.kind)}`" :value="p.key" />
          </el-select>
          <div v-if="presetNote" class="kind-hint">{{ presetNote }}</div>
        </el-form-item>
        <el-form-item label="上游协议">
          <el-radio-group v-model="form.api_kind">
            <el-radio-button value="openai">OpenAI 兼容</el-radio-button>
            <el-radio-button value="claude">Claude</el-radio-button>
            <el-radio-button v-if="form.kind !== 'chat'" value="mj">MJ 代理</el-radio-button>
            <el-radio-button v-if="form.kind !== 'chat'" value="gemini">Gemini</el-radio-button>
          </el-radio-group>
          <div class="kind-hint">{{ apiKindHint(form.api_kind) }}</div>
        </el-form-item>
        <el-form-item label="厂商">
          <el-input v-model="form.vendor" placeholder="如 OpenAI / Anthropic / Google / 字节跳动（用于前台厂商筛选）" maxlength="32" />
        </el-form-item>
        <el-form-item label="上游归属">
          <el-select v-model="form.provider_hint" clearable placeholder="未标注" style="width:200px">
            <el-option label="境内（domestic）" value="domestic" />
            <el-option label="境外（overseas）" value="overseas" />
          </el-select>
          <span class="muted small">用于合规提示：境外端点会提示数据出境风险</span>
        </el-form-item>
        <el-form-item label="API Key">
          <el-input
            v-model="form.api_key"
            type="password"
            show-password
            :placeholder="editing ? '留空表示不更换（当前已加密存储）' : '上游密钥，加密后存储'"
          />
        </el-form-item>
        <el-form-item label="余额查询方式">
          <el-select v-model="form.balance_provider" style="width:220px">
            <el-option label="自动（按域名推断）" value="" />
            <el-option label="DeepSeek 官方（/user/balance）" value="deepseek" />
            <el-option label="New API 中转站（nap_ + 用户ID）" value="newapi" />
            <el-option label="自定义规则（自己填 URL 与字段）" value="custom" />
            <el-option label="不查询余额" value="none" />
          </el-select>
          <span class="muted small">官方与中转站逻辑完全不同，建议显式选择，别依赖猜</span>
        </el-form-item>
        <template v-if="form.balance_provider === 'custom'">
          <el-form-item label="余额接口 URL">
            <el-input v-model="form.balance_url" placeholder="如 https://api.example.com/stat/credit" />
          </el-form-item>
          <el-form-item label="取哪个字段">
            <el-input v-model="form.balance_field" placeholder="如 data.credit.available；用点号逐层，支持数组下标" />
            <span class="muted small">最终金额 =（原始值 ÷ 除数）× 乘数</span>
          </el-form-item>
          <el-form-item label="除数 / 乘数">
            <el-input-number v-model="form.balance_divisor" :min="0" :controls="false" placeholder="除数，如 500000" style="width:150px" />
            <span class="muted small" style="margin:0 6px">×</span>
            <el-input-number v-model="form.balance_multiplier" :min="0" :controls="false" placeholder="乘数，通常 1" style="width:150px" />
            <el-input v-model="form.balance_currency" placeholder="单位，如 USD" style="width:110px;margin-left:8px" />
          </el-form-item>
        </template>
        <el-form-item label="系统访问令牌">
          <el-input v-model="form.account_token" type="password" show-password
            :placeholder="editing ? '留空表示不更换（nap_ 开头，查账户余额用）' : 'nap_ 开头的系统访问令牌；sk_ 查不到账户余额'" />
          <span class="muted small">New API 体系里 sk_ 只能查该令牌自身用量；账户剩余需 nap_ 令牌 + 用户 ID 调 /api/user/self</span>
        </el-form-item>
        <el-form-item label="令牌用户 ID">
          <el-input v-model="form.token_user_id" placeholder="中转站（one-api/new-api）的用户 ID，如 56347；官方渠道留空" />
          <span class="muted small">中转站查额度要用「访问令牌 + 用户 ID」成对认证（New-Api-User 头）</span>
        </el-form-item>
        <el-form-item label="本渠道成本比例">
          <el-input-number v-model="form.rate_real_amount" :min="0" :precision="4" :controls="false" style="width:120px" />
          <el-select v-model="form.rate_real_currency" style="width:92px;margin:0 6px">
            <el-option v-for="c in realCurrencies" :key="c" :label="c" :value="c" />
          </el-select>
          <span class="ch-rate-eq">=</span>
          <el-input-number v-model="form.rate_virtual_amount" :min="0" :precision="4" :controls="false" style="width:120px" />
          <span class="muted small" style="margin-left:6px">虚拟单位</span>
          <span class="muted small">
            两数都填 0 = 跟随站点全局比例。例：充 100 元得 1000 虚拟美元 → 100 = 1000
          </span>
        </el-form-item>
        <template v-if="form.kind === 'chat'">
          <el-form-item label="输入价格">
            <el-input-number v-model="form.price_in" :min="0" :max="1000000" :step="1" controls-position="right" />
            <span class="muted small">每 1K 输入 tokens 代币数，0 = 免费</span>
          </el-form-item>
          <el-form-item label="输出价格">
            <el-input-number v-model="form.price_out" :min="0" :max="1000000" :step="1" controls-position="right" />
            <span class="muted small">每 1K 输出 tokens 代币数，0 = 免费</span>
          </el-form-item>
          <el-form-item label="默认输出上限">
            <el-input-number v-model="form.max_tokens" :min="256" :max="8192" :step="256" controls-position="right" />
            <span class="muted small">tokens，单次调用上限 8192</span>
          </el-form-item>
          <el-form-item label="温度">
            <el-input-number v-model="form.temperature" :min="0" :max="2" :step="0.1" controls-position="right" />
          </el-form-item>
        </template>
        <el-form-item v-else label="单次价格">
          <el-input-number v-model="form.price_call" :min="0" :max="1000000" :step="1" controls-position="right" />
          <span class="muted small">每次生成收取代币数，0 = 免费（{{ form.kind === 'image' ? '绘画' : '视频' }}按次计费）</span>
        </el-form-item>
        <el-form-item label="优先级">
          <el-input-number v-model="form.priority" :min="0" :max="999" :step="1" controls-position="right" />
          <span class="muted small">大者优先（备用池预留）</span>
        </el-form-item>
        <el-form-item label="启用">
          <el-switch v-model="form.enabled" />
        </el-form-item>
        <el-form-item v-if="form.kind === 'chat'" label="思考型">
          <el-switch v-model="form.thinking" />
          <span class="muted small">
            先输出推理过程再给正文（DeepSeek-R1 / GLM / Qwen thinking 等）。
            勾选后前端会把思考过程折叠展示，不会因为「正文来晚了」被当成卡死
          </span>
        </el-form-item>
        <el-form-item v-if="form.kind === 'chat'" label="联网检索">
          <el-switch v-model="form.search_endpoint" />
          <span class="muted small">
            上游提供 <code>/search</code> 检索接口（DeepSeek/Kimi 的 <code>/v1/tools/search</code>、Perplexity 的 <code>/search</code> 等）。
            勾选后「违禁词联网补充」会先调它检索公开资料，再交给模型归纳成规则（结果可控、可截断）
          </span>
        </el-form-item>
        <el-form-item v-if="form.kind === 'chat'" label="原生联网">
          <el-switch v-model="form.search_native" />
          <span class="muted small">
            对话接口自带联网检索（OpenAI 的 <code>*-search-preview</code> 等）。
            勾选后平台会在请求里带上网检索参数，由模型自己联网。
            上游不认该参数时会自动去掉参数重试一次，不会直接失败
          </span>
        </el-form-item>
        <el-form-item label="备注">
          <el-input v-model="form.note" placeholder="选填" maxlength="256" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="saveModel">保存</el-button>
      </template>
    </el-dialog>
</template>

<script setup lang="ts">
import { ref, reactive } from 'vue';
import { ElMessage } from 'element-plus';
import { aiApi, type AdminAiModel, type AiModelPreset } from '@/api/ai';
import { kindLabel, kindTag, kindHint, apiKindHint, fmtTok, fmtMoney } from './poolHelpers';

const emit = defineEmits<{ changed: [] }>();
const dialogVisible = ref(false);
const saving = ref(false);
const realCurrencies = ['CNY', 'USD', 'EUR', 'JPY', 'HKD'];
const editing = ref<AdminAiModel | null>(null);

function blankForm() {
  return {
    name: '', kind: 'chat', model_id: '', base_url: '', api_key: '',
    price_in: 0, price_out: 0, price_call: 0, max_tokens: 2048,
    temperature: 0.7, priority: 0, enabled: true, note: '',
    api_kind: 'openai', provider_hint: '', vendor: '', thinking: false, token_user_id: '', account_token: '',
    search_endpoint: false, search_native: false,
    balance_provider: '', balance_url: '', balance_field: '',
    balance_divisor: 0, balance_multiplier: 0, balance_currency: '',
    rate_real_amount: 0, rate_virtual_amount: 0, rate_real_currency: 'CNY',
  };
}
const form = reactive(blankForm());

function kindLabel(kind: string) {
  const map: Record<string, string> = { chat: '对话', image: '绘画', video: '视频' };
  return map[kind] || kind;
}
function kindTag(kind: string) {
  const map: Record<string, string> = { chat: 'primary', image: 'success', video: 'warning' };
  return (map[kind] as any) || 'info';
}
function kindHint(kind: string) {
  const map: Record<string, string> = {
    chat: '按 tokens 计费：流式对话 / 编辑区 AI 助手（/chat/completions）',
    image: '按次计费：同步出图（/images/generations），成功才扣款',
    video: '按次计费：异步任务（/videos 提交 + 查询），提交即扣款、失败退款',
  };
  return map[kind] || '';
}

// ---------- 拉取结果：按需显示的列 ----------
// 模型名会被拆成「模型大名 / 版本 / 类型 / 子号」四段（后端 aiapi/vendor.ParseModelID），
const presets = ref<AiModelPreset[]>([]);
const presetKey = ref('');
const presetNote = ref('');

async function loadPresets() {
  try {
    const res = await aiApi.aiModelPresets();
    if (res.data.code === 0) presets.value = res.data.data.list || [];
  } catch { /* ignore */ }
}

function applyPreset(key: string) {
  const p = presets.value.find((x) => x.key === key);
  if (!p) { presetNote.value = ''; return; }
  form.kind = p.kind;
  form.name = p.name;
  form.model_id = p.model_id;
  form.base_url = p.base_url || form.base_url;
  form.api_kind = p.api_kind;
  form.provider_hint = p.provider_hint;
  form.vendor = p.vendor || '';
  if (p.price_call) form.price_call = p.price_call;
  form.note = p.note;
  presetNote.value = `${p.note}${p.base_url ? '' : '（该厂商无统一公共端点，请填你自己中转的地址）'}`;
}

// ---------- 空态「一键创建」----------
// 只展示 8 个，并且把「开箱可用」（base_url 非空）的排前面：
// MJ / Kling / Sora 这类没有统一公共端点，必须填中转地址，直接创建会得到一个连不上的模型。
function openCreate() {
  editing.value = null;
  Object.assign(form, blankForm());
  dialogVisible.value = true;
}

/** 空态一键创建遇到没有统一公共端点的预设：打开表单并预填该预设，让站长补中转地址 */
function openCreateWithPreset(key: string) {
  openCreate();
  presetKey.value = key;
  applyPreset(key);
}

function openEdit(row: AdminAiModel) {
  editing.value = row;
  Object.assign(form, {
    name: row.name, kind: row.kind || 'chat', model_id: row.model_id, base_url: row.base_url, api_key: '',
    price_in: row.price_in, price_out: row.price_out, price_call: row.price_call || 0,
    max_tokens: row.max_tokens,
    temperature: row.temperature, priority: row.priority, enabled: row.enabled, note: row.note,
    api_kind: row.api_kind || 'openai', provider_hint: row.provider_hint || '', token_user_id: row.token_user_id || '',
    balance_provider: row.balance_provider || '', balance_url: row.balance_url || '',
    balance_field: row.balance_field || '', balance_divisor: row.balance_divisor || 0,
    balance_multiplier: row.balance_multiplier || 0, balance_currency: row.balance_currency || '',
    rate_real_amount: row.rate_real_amount || 0, rate_virtual_amount: row.rate_virtual_amount || 0,
    rate_real_currency: row.rate_real_currency || 'CNY',
    vendor: row.vendor || '', thinking: !!row.thinking,
    search_endpoint: !!row.search_endpoint, search_native: !!row.search_native,
  });
  dialogVisible.value = true;
}

async function saveModel() {
  if (!form.name.trim() || !form.model_id.trim() || !form.base_url.trim()) {
    ElMessage.warning('展示名、上游模型 ID、上游地址均为必填');
    return;
  }
  saving.value = true;
  try {
    const payload: any = {
      name: form.name.trim(),
      kind: form.kind,
      model_id: form.model_id.trim(),
      base_url: form.base_url.trim(),
      price_in: form.price_in,
      price_out: form.price_out,
      price_call: form.price_call,
      max_tokens: form.max_tokens,
      temperature: form.temperature,
      priority: form.priority,
      enabled: form.enabled,
      api_kind: form.api_kind,
      provider_hint: form.provider_hint,
      vendor: form.vendor,
      thinking: !!form.thinking,
      // 联网检索能力位（违禁词「联网补充」按此决定走 /search 检索还是模型原生联网）
      search_endpoint: !!form.search_endpoint,
      search_native: !!form.search_native,
      note: form.note.trim(),
      // 中转站用户 ID（非机密，允许清空）
      token_user_id: form.token_user_id.trim(),
      // 余额查询方式：官方 / 中转站 / 自定义规则 / 不查
      balance_provider: form.balance_provider,
      balance_url: form.balance_url.trim(),
      balance_field: form.balance_field.trim(),
      balance_divisor: form.balance_divisor || 0,
      balance_multiplier: form.balance_multiplier || 0,
      balance_currency: form.balance_currency.trim(),
      // 渠道级真实成本比例（两数都 0 = 跟随站点全局）
      rate_real_amount: form.rate_real_amount || 0,
      rate_virtual_amount: form.rate_virtual_amount || 0,
      rate_real_currency: form.rate_real_currency,
    };
    if (form.api_key.trim()) payload.api_key = form.api_key.trim();
    if (form.account_token.trim()) payload.account_token = form.account_token.trim();
    const res = editing.value
      ? await aiApi.updateModel(editing.value.id, payload)
      : await aiApi.createModel(payload);
    if (res.data.code === 0) {
      ElMessage.success('已保存');
      dialogVisible.value = false;
      emit('changed');
    }
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '保存失败');
  }
  saving.value = false;
}
defineExpose({ openCreate, openCreateWithPreset, openEdit });
</script>

<style scoped src="./pool.css"></style>
