import { ref, computed } from 'vue';
import { useRouter } from 'vue-router';
import { ElMessage } from 'element-plus';
import { useAppStore } from '@/stores/app';
import { aiCostApi } from '@/api/admin/costrisk';

/** 阅读页语音朗读：浏览器 Web Speech（免费）/ 云端 TTS（按次计费），自管音频与队列。 */
export function useReaderTTS(getContent: () => string, isLoggedIn: () => boolean) {
  const router = useRouter();
  const appStore = useAppStore();
// ---------- 语音朗读（服务端合成 POST /api/ai/speech，分段顺序播放）----------
// 后端限制单次 ≤2000 字且按次计费，所以按句切段（每段 ≤1800 字）、一次最多 8 段，
// 避免一次点击就把免费额度/代币刷光；播放中可以随时停止，离开页面必须 stopTTS 释放音频。
const TTS_MAX_RUNES = 1800;
const TTS_MAX_CHUNKS = 8;
const ttsLoading = ref(false);
const ttsPlaying = ref(false);
const ttsQueue = ref<string[]>([]);
let ttsAudio: HTMLAudioElement | null = null;
let ttsCursor = 0;

// 朗读引擎：browser=浏览器 Web Speech API（免费、免计费、无需登录）；cloud=云端 TTS（站长可配）

const ttsEngineOverride = ref('');
const ttsEngine = computed<string>(() => ttsEngineOverride.value || (appStore.siteInfo?.reader_tts_engine as string) || 'cloud');

function ttsEngineCommand(cmd: string) {
  if (cmd === 'toggle') { toggleTTS(); return; }
  if (cmd === 'browser' || cmd === 'cloud') {
    ttsEngineOverride.value = cmd;
    ElMessage.success(cmd === 'browser' ? '已切换：浏览器朗读（免费）' : '已切换：云端 TTS');
  }
}
const ttsRate = computed<number>(() => {
  const r = Number(appStore.siteInfo?.reader_tts_rate);
  return r > 0 ? r : 1;
});
const ttsVoice = computed<string>(() => (appStore.siteInfo?.reader_tts_voice as string) || '');
const browserTTSSupported = typeof window !== 'undefined' && 'speechSynthesis' in window;

/** 浏览器 TTS：逐句朗读（无网络、无计费） */
function playBrowserChunk(i: number) {
  const queue = ttsQueue.value;
  if (i >= queue.length) { stopTTS(); return; }
  ttsCursor = i;
  if (!browserTTSSupported) {
    ElMessage.error('当前浏览器不支持语音朗读，可切换云端 TTS');
    stopTTS();
    return;
  }
  const u = new SpeechSynthesisUtterance(queue[i]);
  u.lang = 'zh-CN';
  u.rate = ttsRate.value;
  const voiceName = ttsVoice.value;
  if (voiceName) {
    const v = window.speechSynthesis.getVoices().find((x) => x.name === voiceName || x.lang.startsWith('zh'));
    if (v) u.voice = v;
  }
  u.onend = () => { if (ttsCursor === i) playBrowserChunk(i + 1); };
  u.onerror = () => { stopTTS(); };
  ttsPlaying.value = true;
  window.speechSynthesis.speak(u);
}

/** 取可朗读的纯文本：剔除代码块/图片/HTML 标签/Markdown 标记（代码念出来没有意义） */
function ttsPlainText(): string {
  const raw = getContent();
  return raw
    .replace(/```[\s\S]*?```/g, ' ')
    .replace(/!\[[^\]]*\]\([^)]*\)/g, ' ')
    .replace(/\[([^\]]*)\]\([^)]*\)/g, '$1')
    .replace(/<[^>]+>/g, ' ')
    .replace(/[#>*_~`|]/g, ' ')
    .replace(/\s+/g, ' ')
    .trim();
}

/** 按句切段（不用 lookbehind 正则，避免旧 Safari 解析期报错） */
function ttsSplit(text: string): string[] {
  const sentences = text.match(/[^。！？；.!?;]+[。！？；.!?;]?/g) || [text];
  const out: string[] = [];
  let buf = '';
  for (const sRaw of sentences) {
    let s = sRaw.trim();
    if (!s) continue;
    while (s.length > TTS_MAX_RUNES) {
      if (buf) { out.push(buf); buf = ''; }
      out.push(s.slice(0, TTS_MAX_RUNES));
      s = s.slice(TTS_MAX_RUNES);
    }
    if ((buf + s).length > TTS_MAX_RUNES) {
      if (buf) out.push(buf);
      buf = s;
    } else {
      buf += s;
    }
  }
  if (buf.trim()) out.push(buf);
  return out.slice(0, TTS_MAX_CHUNKS);
}

function stopTTS() {
  ttsPlaying.value = false;
  ttsLoading.value = false;
  ttsQueue.value = [];
  ttsCursor = 0;
  // 浏览器 TTS 也要停止
  if (browserTTSSupported) window.speechSynthesis.cancel();
  if (ttsAudio) {
    ttsAudio.onended = null;
    ttsAudio.onerror = null;
    ttsAudio.pause();
    ttsAudio.src = '';
    ttsAudio = null;
  }
}

async function playTTSAt(i: number) {
  const queue = ttsQueue.value;
  if (i >= queue.length) { stopTTS(); return; }
  ttsCursor = i;
  ttsLoading.value = true;
  try {
    const res = await aiCostApi.speech({ text: queue[i], kind: 'tts' });
    const url = res.data?.data?.url;
    if (!url) throw new Error('未返回音频地址');
    if (ttsCursor !== i) return; // 期间被停止/重新开始
    const audio = new Audio(url);
    ttsAudio = audio;
    audio.onended = () => { if (ttsAudio === audio) playTTSAt(i + 1); };
    audio.onerror = () => { ElMessage.error('音频播放失败'); stopTTS(); };
    await audio.play();
    ttsPlaying.value = true;
  } catch (e: any) {
    stopTTS();
    const msg = e?.response?.data?.message || e?.message || '语音合成失败';
    ElMessage.error(msg);
  } finally {
    ttsLoading.value = false;
  }
}

async function toggleTTS() {
  if (ttsPlaying.value || ttsLoading.value) { stopTTS(); return; }
  // 云端 TTS 需登录（计费）；浏览器 TTS 免费、无需登录
  if (ttsEngine.value !== 'browser' && !isLoggedIn()) {
    ElMessage.warning('登录后才能使用云端朗读；可在设置中切换浏览器朗读');
    router.push('/login');
    return;
  }
  const text = ttsPlainText();
  if (!text) { ElMessage.warning('本章没有可朗读的正文'); return; }
  const chunks = ttsSplit(text);
  if (!chunks.length) { ElMessage.warning('本章没有可朗读的正文'); return; }
  ttsQueue.value = chunks;
  if (ttsEngine.value === 'browser') {
    playBrowserChunk(0);
  } else {
    await playTTSAt(0);
  }
}

// 叙事形态：章节形态优先（script 话本 / mixed 散文与话本混排），未设置则继承作品
// ---------- 阅读字号（小 / 中 / 大，持久化）----------

  return { ttsLoading, ttsPlaying, ttsEngine, ttsEngineCommand, toggleTTS, stopTTS };
}
