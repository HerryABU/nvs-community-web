<template>
  <div class="aep">
    <div class="aep-tip">
      在下方小窗里使用其它 AI（登录态沿用你的浏览器）；生成完成后，把答案复制进「结果」框，点
      <b>放回编辑器</b> 即可写入正文。
    </div>

    <!-- 站点选择：常用内置 + 自定义 + 站内反代前缀 -->
    <div class="aep-row">
      <label>AI 站点</label>
      <el-select v-model="selected" size="small" style="flex:1" @change="onSiteChange">
        <el-option v-for="s in SITES" :key="s.key" :label="s.label" :value="s.key" />
        <el-option value="custom" label="自定义网址…" />
        <el-option value="proxy" label="站内反代（管理员配置）…" />
      </el-select>
    </div>
    <div v-if="selected === 'custom'" class="aep-row">
      <label>网址</label>
      <el-input v-model="customUrl" size="small" placeholder="https://…" style="flex:1" @keyup.enter="applyUrl" />
      <el-button size="small" type="primary" @click="applyUrl">打开</el-button>
    </div>
    <div v-if="selected === 'proxy'" class="aep-row">
      <label>反代前缀</label>
      <el-input v-model="proxyPrefix" size="small" placeholder="/proxy/deepseek" style="flex:1" @keyup.enter="applyUrl" />
      <el-button size="small" type="primary" @click="applyUrl">打开</el-button>
    </div>

    <!-- 写作依据：一键复制，便于粘贴到第三方 AI -->
    <div class="aep-context">
      <div class="aep-context-head">
        <span>写作依据（复制给外部 AI 用）</span>
        <el-button text size="small" type="primary" @click="copyContext()">复制依据</el-button>
      </div>
      <div class="aep-context-body">{{ contextText || '（当前无正文，可直接粘贴你的创作指令）' }}</div>
    </div>

    <!-- iframe 小窗 -->
    <div class="aep-frame-wrap">
      <iframe
        v-if="frameUrl"
        ref="frameRef"
        :src="frameUrl"
        :key="frameKey"
        class="aep-frame"
        allow="clipboard-write; clipboard-read; fullscreen"
        referrerpolicy="no-referrer-when-downgrade"
        title="外部 AI 小窗"
      />
      <div v-else class="aep-frame-empty">请选择一个 AI 站点以打开小窗</div>
    </div>

    <!-- 结果回填 -->
    <div class="aep-context-head">
      <span>结果（从外部 AI 复制粘贴到这里）</span>
      <el-button text size="small" @click="pasteFromClipboard()">从剪贴板粘贴</el-button>
    </div>
    <el-input
      v-model="resultText"
      type="textarea"
      :rows="4"
      resize="none"
      placeholder="把外部 AI 的回答粘贴到这里，再点「放回编辑器」"
    />
    <div class="aep-actions">
      <el-button type="primary" :disabled="!resultText.trim()" @click="insertIntoEditor()">放回编辑器</el-button>
      <el-button @click="resultText = ''">清空</el-button>
      <span class="aep-hint">{{ SITES.find((s) => s.key === selected)?.note || '外部站点内容不受本站管理，请自行甄别' }}</span>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref } from 'vue';
import { ElMessage } from 'element-plus';

const props = defineProps<{
  contextText?: string;
  scene?: 'novel_chapter' | 'novel_script' | 'blog';
}>();

const emit = defineEmits<{
  (e: 'insert', text: string): void;
}>();

const SITES: Array<{ key: string; label: string; url: string; note: string }> = [
  { key: 'deepseek', label: 'DeepSeek', url: 'https://chat.deepseek.com/', note: '登录态沿用浏览器；部分站点禁止 iframe，可改用「站内反代」' },
  { key: 'doubao', label: '豆包', url: 'https://www.doubao.com/chat/', note: '若显示空白或被拒绝嵌套，请改用「站内反代」' },
  { key: 'kimi', label: 'Kimi', url: 'https://kimi.moonshot.cn/', note: '若显示空白或被拒绝嵌套，请改用「站内反代」' },
  { key: 'tongyi', label: '通义千问', url: 'https://tongyi.aliyun.com/qianwen/', note: '若显示空白或被拒绝嵌套，请改用「站内反代」' },
  { key: 'yuanbao', label: '腾讯元宝', url: 'https://yuanbao.tencent.com/', note: '若显示空白或被拒绝嵌套，请改用「站内反代」' },
  { key: 'chatgpt', label: 'ChatGPT', url: 'https://chatgpt.com/', note: '需自行解决网络与登录；部分站点禁止 iframe' },
];

const selected = ref(SITES[0].key);
const customUrl = ref('');
const proxyPrefix = ref('');
const frameUrl = ref(SITES[0].url);
const frameKey = ref(0);
const resultText = ref('');

function onSiteChange(key: string) {
  if (key === 'custom' || key === 'proxy') {
    frameUrl.value = '';
    return;
  }
  const site = SITES.find((s) => s.key === key);
  frameUrl.value = site?.url || '';
  frameKey.value++;
}

function applyUrl() {
  if (selected.value === 'custom') {
    const u = customUrl.value.trim();
    if (!/^https?:\/\//i.test(u)) {
      ElMessage.warning('请填写以 http:// 或 https:// 开头的完整网址');
      return;
    }
    frameUrl.value = u;
  } else if (selected.value === 'proxy') {
    const p = proxyPrefix.value.trim();
    if (!p) {
      ElMessage.warning('请填写管理员配置的反代前缀');
      return;
    }
    // 站内反代：前端严禁硬编码部署前缀，直接用相对路径（自动跟随站点部署前缀）
    frameUrl.value = p.startsWith('/') ? p : '/' + p;
  }
  frameKey.value++;
}

async function copyContext() {
  const text = props.contextText || '';
  if (!text) {
    ElMessage.warning('当前没有可复制的正文');
    return;
  }
  try {
    await navigator.clipboard.writeText(text);
    ElMessage.success('写作依据已复制，可粘贴到外部 AI');
  } catch {
    ElMessage.warning('浏览器拒绝访问剪贴板，请手动选择复制');
  }
}

async function pasteFromClipboard() {
  try {
    const text = await navigator.clipboard.readText();
    if (text) {
      resultText.value = (resultText.value ? resultText.value + '\n\n' : '') + text;
      ElMessage.success('已粘贴，可继续编辑后放回编辑器');
    } else {
      ElMessage.warning('剪贴板为空');
    }
  } catch {
    ElMessage.warning('浏览器拒绝读取剪贴板，请手动粘贴到结果框');
  }
}

function insertIntoEditor() {
  const text = resultText.value.trim();
  if (!text) return;
  emit('insert', text);
  ElMessage.success('已放回编辑器');
  resultText.value = '';
}
</script>

<style scoped>
.aep { display: flex; flex-direction: column; gap: 8px; }
.aep-tip {
  font-size: 0.74rem; line-height: 1.6; color: var(--text-muted, #6b7280);
  background: var(--bg-soft, #f5f7fa); border-radius: 8px; padding: 6px 8px;
}
.aep-row { display: flex; align-items: center; gap: 8px; }
.aep-row > label { width: 62px; font-size: 0.82rem; color: var(--text-muted, #6b7280); flex-shrink: 0; }
.aep-context-head {
  display: flex; align-items: center; justify-content: space-between;
  font-size: 0.82rem; font-weight: 600;
}
.aep-context-body {
  max-height: 72px; overflow: auto; white-space: pre-wrap; word-break: break-word;
  background: var(--bg-soft, #f8f9fa); border-radius: 8px; padding: 6px 8px;
  font-size: 0.76rem; line-height: 1.6; color: var(--text-color, #1f2937);
}
.aep-frame-wrap {
  border: 1px solid var(--border-color, #e5e7eb); border-radius: 8px; overflow: hidden;
  background: #fff; height: 320px;
}
.aep-frame { width: 100%; height: 100%; border: 0; display: block; }
.aep-frame-empty {
  width: 100%; height: 100%; display: flex; align-items: center; justify-content: center;
  font-size: 0.82rem; color: var(--text-muted, #6b7280);
}
.aep-actions { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.aep-hint { font-size: 0.7rem; color: var(--text-muted, #6b7280); flex: 1; min-width: 120px; }
</style>
