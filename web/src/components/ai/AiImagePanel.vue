<template>
  <!-- AI 绘画面板：左侧 320 参数区 + 右侧纵向作品流（布局参照参考站 painting 页） -->
  <div class="ai-paint">
    <!-- ===== 左：参数（固定 320，独立滚动） ===== -->
    <aside class="pd-side">
      <div class="pd-side-scroll">
        <div class="pd-block">
          <div class="pd-block-title">模式</div>
          <div class="pd-modes">
            <button
              v-for="m in MODES"
              :key="m.key"
              type="button"
              :class="['pd-mode', { active: mode === m.key }]"
              @click="mode = m.key"
            >
              <b>{{ m.name }}</b>
              <span>{{ m.desc }}</span>
            </button>
          </div>
        </div>

        <div class="pd-block">
          <div class="pd-block-title">模型</div>
          <div v-if="!status.image_models.length" class="pd-empty">暂无绘画模型</div>
          <button
            v-for="m in status.image_models"
            :key="m.id"
            type="button"
            :class="['pd-model', { active: modelId === m.id }]"
            @click="modelId = m.id"
          >
            <span class="pd-model-main">
              <span class="pd-model-name">{{ m.name }}</span>
              <span v-if="apiKindTag(m)" class="pd-model-tag">{{ apiKindTag(m) }}</span>
            </span>
            <span class="pd-model-price">{{ m.price_call || 0 }} {{ status.token_name }}/张</span>
          </button>
        </div>

        <div class="pd-block">
          <div class="pd-block-title">
            提示词
            <span class="pd-block-actions">
              <button class="pd-link" type="button" :disabled="optimizing" @click="doOptimizePrompt">
                {{ optimizing ? '优化中…' : '✨ 优化' }}
              </button>
              <button class="pd-link" type="button" @click="promptOpen = true">提示词库</button>
            </span>
          </div>
          <el-input v-model="prompt" type="textarea" :rows="4" resize="none" :placeholder="promptPlaceholder" />
          <div v-if="optimizedPrompt && optimizedPrompt !== prompt" class="pd-optimized-hint">
            已按优化结果填入提示词框
            <button class="pd-link" type="button" @click="prompt = optimizedPrompt; optimizedPrompt = ''">撤销</button>
          </div>
        </div>

        <div class="pd-block">
          <div class="pd-block-title">比例</div>
          <div class="pd-ratios">
            <button
              v-for="r in RATIOS"
              :key="r.value"
              type="button"
              :class="['pd-ratio', { active: ratio === r.value }]"
              @click="ratio = r.value"
            >
              <b>{{ r.value }}</b>
              <span>{{ r.label }}</span>
            </button>
          </div>
        </div>

        <!-- 参考图（混图 / 换脸） -->
        <div v-if="mode !== 't2i'" class="pd-block">
          <div class="pd-block-title">
            参考图 <span class="pd-block-sub">{{ refImages.length }}/{{ maxRefs }}</span>
          </div>
          <div class="pd-refs">
            <div v-for="(img, i) in refImages" :key="i" class="pd-ref">
              <img :src="img" alt="参考图" />
              <span class="pd-ref-del" @click="removeRef(i)">×</span>
              <span class="pd-ref-index">{{ i + 1 }}</span>
            </div>
            <label v-if="refImages.length < maxRefs" class="pd-ref-add">
              <input type="file" accept="image/png,image/jpeg,image/webp" hidden @change="onPickRef" />
              <span>＋</span>
            </label>
          </div>
          <p class="pd-hint">{{ modeHint }}</p>
        </div>

        <div class="pd-block">
          <div class="pd-block-title">风格</div>
          <el-input v-model="style" size="small" placeholder="可选，如 anime / 国风" />
        </div>

        <div class="pd-block">
          <div class="pd-block-title">张数</div>
          <el-radio-group v-model="n" size="small" :disabled="isMJ">
            <el-radio-button :value="1">1</el-radio-button>
            <el-radio-button :value="2">2</el-radio-button>
            <el-radio-button :value="4">4</el-radio-button>
          </el-radio-group>
          <p v-if="isMJ" class="pd-hint">Midjourney 协议单次 1 张</p>
        </div>

        <!-- AI 中台内部画廊：生成时可选直接公开 -->
        <div class="pd-block">
          <div class="pd-block-title">画廊公开</div>
          <el-checkbox v-model="autoPublish">生成后公开到「灵感广场」</el-checkbox>
          <el-input
            v-if="autoPublish"
            v-model="publishTitle"
            size="small"
            maxlength="128"
            placeholder="公开标题（可选，默认取提示词）"
          />
          <p class="pd-hint">公开后访客可在 AI 中台「灵感广场」看到作品与提示词；随时可在下方作品流取消公开。</p>
        </div>
      </div>

      <!-- 底部固定：费用 + 生成 -->
      <div class="pd-side-foot">
        <div class="pd-cost">
          <span class="pd-cost-model">{{ currentModel?.name || '未选模型' }}</span>
          <span class="pd-cost-balance">余额 {{ status.balance }} {{ status.token_name }}</span>
        </div>
        <el-button
          type="primary"
          size="large"
          class="pd-generate"
          :loading="generating"
          :disabled="!prompt.trim()"
          @click="generate()"
        >
          生成 · {{ (currentModel?.price_call || 0) * n }} {{ status.token_name }}
        </el-button>
      </div>
    </aside>

    <!-- ===== 右：纵向作品流 ===== -->
    <section class="pd-stream">
      <header class="pd-stream-head">
        <div>
          <h2 class="pd-stream-title">作品流</h2>
          <p class="pd-stream-sub">
            <template v-if="history.length">共 {{ history.length }} 次生成，按时间倒序</template>
            <template v-else>生成结果会按时间倒序出现在这里</template>
          </p>
        </div>
        <el-button size="small" text :loading="exporting" @click="exportHistory">导出 ZIP</el-button>
      </header>

      <!-- 本次结果提示：结果本身已经在下面的流里，这里只交代花了多少 -->
      <div v-if="lastImages.length" class="pd-notice">
        <span v-if="lastFree">本次使用免费额度，余额 {{ lastBalance }} {{ status.token_name }}</span>
        <span v-else>本次扣除 {{ lastCost }} {{ status.token_name }}，余额 {{ lastBalance }}</span>
      </div>

      <StateBlock
        v-if="!history.length"
        state="empty"
        title="还没有作品"
        description="在左侧写好提示词，点「生成」即可。每次生成会在这里留下一张任务卡。"
      />

      <!-- 任务卡：每次生成一张，纵向堆叠 -->
      <article
        v-for="t in history"
        :key="t.id"
        class="pd-card"
        :class="{ 'is-latest': isLatest(t), 'is-failed': t.status === 'failed' }"
      >
        <header class="pd-card-head">
          <span class="pd-card-model">{{ t.model_name || 'AI 绘画' }}</span>
          <span class="pd-card-time">{{ formatTime(t.created_at) }}</span>
          <span v-if="t.is_public" class="pd-card-flag">已发布</span>
          <span v-if="t.status === 'failed'" class="pd-card-flag is-err">失败</span>
          <span v-if="t.cost" class="pd-card-cost">-{{ t.cost }} {{ status.token_name }}</span>
          <span class="pd-card-spacer" />
          <button class="pd-card-tool" type="button" @click="reusePrompt(t)">再来一张</button>
          <button class="pd-card-tool" type="button" @click="copyPrompt(t)">复制提示词</button>
          <button class="pd-card-tool" type="button" @click="publishRef.open(t)">
            {{ t.is_public ? '管理发布' : '发布' }}
          </button>
          <button class="pd-card-tool" type="button" @click="exportOne(t)">导出</button>
        </header>

        <p
          class="pd-card-prompt"
          :class="{ 'is-open': expandedIds.has(t.id) }"
          :title="expandedIds.has(t.id) ? '点击收起' : '点击展开'"
          @click="toggleExpand(t.id)"
        >
          {{ t.prompt || '（无提示词）' }}
        </p>

        <p v-if="t.status === 'failed' && t.error" class="pd-card-error">{{ t.error }}</p>

        <div class="pd-card-images" :class="`cols-${imgCount(t)}`">
          <!-- 下载必须走服务端出口管道：前端只发裁剪参数，角标与元数据都由 Go 端写 -->
          <div v-for="(img, i) in parseImages(t.result)" :key="i" class="pd-img-wrap">
            <img
              :src="mediaUrl(img)"
              alt="AI 绘画结果"
              loading="lazy"
              @click="preview(img)"
            />
            <!-- 展示层显式标识：文案取平台配置；导出图仍由服务端烧录角标 + XMP -->
            <span v-if="aiLabelText && !resultLabeled(t)" class="pd-ai-label">{{ aiLabelText }}</span>
            <button
              type="button"
              class="pd-img-dl"
              title="导出（服务端加 AI 标识）"
              @click.stop="openAigcExport(t, img, i)"
            >
              下载
            </button>
          </div>
        </div>

        <footer v-if="attachmentsOf(t).length" class="pd-card-foot">
          参考图 {{ attachmentsOf(t).length }} 张
        </footer>
      </article>
    </section>

    <!-- 大图预览：自建遮罩层（按需导入模式下 el-image-viewer 不会自动注册） -->
    <div v-if="previewVisible" class="pd-preview" @click="previewVisible = false">
      <img :src="mediaUrl(previewSrc)" alt="预览" @click.stop />
      <button class="pd-preview-close" type="button" title="关闭" @click.stop="previewVisible = false">×</button>
    </div>

    <!-- AIGC 导出：裁剪参数 + 豁免申请 + 提示词，像素与元数据都在服务端处理 -->
    <AiImageExportDialog
      v-model="aigcExportOpen"
      :task-id="aigcExportTarget.taskId"
      :image-index="aigcExportTarget.index"
      :image-url="aigcExportTarget.imageUrl"
      :prompt="aigcExportTarget.prompt"
    />

    <!-- 发布弹窗 -->    <ImagePublishDialog ref="publishRef" @published="loadHistory" />

    <AiPromptLibrary v-model="promptOpen" kind="image" :draft="prompt" @pick="onPickPrompt" />
  </div>
</template>

<script setup lang="ts">
import { ref, computed, watch, onMounted } from 'vue';
import { ElMessage, ElMessageBox } from 'element-plus';
import { Collection } from '@element-plus/icons-vue';
import { aiHubApi, type AiHubModel, type AiHubStatus } from '@/api/ai/aiHub';
import { usePasteImage } from '@/composables/usePasteImage';
import { mediaUrl } from '@/utils/prefix';
import { aigcApi } from '@/api/ai/aigc';
import AiPromptLibrary from '@/components/ai/AiPromptLibrary.vue';
import AiImageExportDialog from '@/components/ai/AiImageExportDialog.vue';
import ImagePublishDialog from './parts/ImagePublishDialog.vue';
import StateBlock from '@/components/common/StateBlock.vue';

const props = defineProps<{ status: AiHubStatus; initialPrompt?: string }>();

const MODES = [
  { key: 't2i' as const, name: '文生图', desc: '文字直接出图' },
  { key: 'i2i' as const, name: '混图', desc: '参考图 + 描述再创作' },
  { key: 'faceswap' as const, name: '换脸', desc: '2 张图：目标人物 + 面部来源' },
];
const RATIOS = [
  { value: '1:1', label: '头像' },
  { value: '9:16', label: '竖版海报' },
  { value: '2:3', label: '手机壁纸' },
  { value: '3:4', label: '社交媒体' },
  { value: '4:3', label: '横版' },
];

const mode = ref<'t2i' | 'i2i' | 'faceswap'>('t2i');
const modelId = ref(0);
const prompt = ref('');
const ratio = ref('1:1');
const style = ref('');
const n = ref(1);
const generating = ref(false);
// 生成时可选公开到 AI 中台内部画廊（灵感广场）
const autoPublish = ref(false);
const publishTitle = ref('');
// 展示层 AIGC 显式标识（导出图另有服务端烧录）
const aiLabelText = ref('AI生成');

// Ctrl+V 直接粘贴参考图（仅混图/换脸模式）
usePasteImage({
  enabled: computed(() => mode.value !== 't2i'),
  multiple: true,
  maxSizeMB: 8,
  onImage: (f) => handleRefFile(f),
  onError: (m) => ElMessage.warning(m),
});
const refImages = ref<string[]>([]);
const lastImages = ref<string[]>([]);
// 交付副本元信息（key / labeled）：进本地作品卡时一起带上，前端才知道要不要叠角标
const lastItems = ref<any[]>([]);
const lastCost = ref(0);
const lastFree = ref(false);
const lastBalance = ref(0);
const history = ref<any[]>([]);
const promptOpen = ref(false);
// 提示词优化：optimizedPrompt 保存优化结果，prompt 是当前输入框内容（用于判断是否变化）
const optimizing = ref(false);
const optimizedPrompt = ref('');

const maxRefs = computed(() => (mode.value === 'faceswap' ? 2 : 3));
// 参考图同时上传一份到站内（attach_urls），这样历史里能看到「当时用了什么图」，也能随导出带走
const attachUrls = ref<string[]>([]);
const promptPlaceholder = computed(() => {
  if (mode.value === 'faceswap') return '描述换脸后想要的风格/光影；面部替换动作由前两张图决定';
  if (mode.value === 'i2i') return '描述要保留什么、改变什么，如：保留人物姿态，改为赛博朋克夜景霓虹光';
  return '描述你想生成的画面，如：雨夜霓虹下的旧书店，暖黄灯光，电影感';
});
const modeHint = computed(() =>
  mode.value === 'faceswap'
    ? '顺序很重要：第 1 张是目标人物底图，第 2 张提供面部'
    : '支持 1–3 张，仅接受本地上传（不走外链，防 SSRF）',
);

watch(
  () => props.status.image_models,
  (list) => {
    if (!modelId.value && list.length) modelId.value = list[0].id;
  },
  { immediate: true },
);
watch(mode, () => {
  if (refImages.value.length > maxRefs.value) refImages.value = refImages.value.slice(0, maxRefs.value);
});
// 灵感广场「复刻同款」注入提示词
watch(
  () => props.initialPrompt,
  (v) => { if (v) prompt.value = v; },
  { immediate: true },
);

const currentModel = computed<AiHubModel | undefined>(() =>
  props.status.image_models.find((m) => m.id === modelId.value),
);
const apiKind = computed(() => currentModel.value?.api_kind || 'openai');
const isMJ = computed(() => apiKind.value === 'mj');
watch(isMJ, (v) => { if (v) n.value = 1; });

function apiKindTag(m: AiHubModel) {
  const map: Record<string, string> = { mj: 'MJ 代理', gemini: 'Gemini', openai: 'OpenAI 兼容' };
  return map[m.api_kind || 'openai'] || '';
}

function onPickPrompt(content: string) {
  prompt.value = prompt.value.trim() ? `${prompt.value}\n\n${content}` : content;
}

// 优化提示词：把简短描述扩写成信息密度更高的版本。
// 直接覆盖输入框（用户能立刻看到并改），同时保留原文供「撤销」。
async function doOptimizePrompt() {
  const raw = prompt.value.trim();
  if (!raw) {
    ElMessage.warning('请先输入提示词');
    return;
  }
  optimizing.value = true;
  try {
    const res = await aiHubApi.optimizePrompt({ prompt: raw });
    const opt = res?.data?.data?.prompt || '';
    if (!opt) {
      ElMessage.warning('优化结果为空');
      return;
    }
    if (opt.trim() === raw) {
      ElMessage.info('提示词已经很完整了，无需优化');
      return;
    }
    prompt.value = opt;
    optimizedPrompt.value = opt;
    ElMessage.success('提示词已优化');
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '优化失败，请稍后再试');
  } finally {
    optimizing.value = false;
  }
}

/** 结果是否已由服务端烧录显式标识（烧过就不再叠 CSS 角标，避免双重） */
function resultLabeled(t: any): boolean {
  try {
    const items = JSON.parse(t?.result || '{}').items || [];
    return items.length > 0 && items.every((x: any) => !!x.labeled);
  } catch {
    return false;
  }
}

function parseImages(result: string): string[] {
  try {
    return JSON.parse(result).images || [];
  } catch {
    return [];
  }
}

/** 本地图片 → data URL（仅前端读取，不上传服务器） */
function onPickRef(e: Event) {
  const input = e.target as HTMLInputElement;
  const f = input.files?.[0];
  input.value = '';
  if (f) handleRefFile(f);
}

function handleRefFile(f: File) {
  if (f.size > 8 * 1024 * 1024) {
    ElMessage.warning('单张参考图上限 8MB');
    return;
  }
  const reader = new FileReader();
  reader.onload = () => {
    const s = String(reader.result || '');
    if (!s.startsWith('data:image/')) {
      ElMessage.warning('仅支持图片文件');
      return;
    }
    refImages.value.push(s);
  };
  reader.readAsDataURL(f);
  // 附件落库（异步）：失败只提示，不阻断出图
  aiHubApi.attachMedia(f).then((res) => {
    const url = res.data?.data?.url;
    if (url) attachUrls.value.push(url);
  }).catch(() => {
    ElMessage.warning('参考图已用于生成，但附件未能保存（历史里看不到这张图）');
  });
}

function removeRef(i: number) {
  refImages.value.splice(i, 1);
  // data URL 与 attach URL 一一对应（同一顺序），同步删掉
  if (attachUrls.value.length > i) attachUrls.value.splice(i, 1);
}

async function generate(confirmed = false) {
  if (!modelId.value) {
    ElMessage.warning('请先选择模型');
    return;
  }
  if (mode.value === 'i2i' && !refImages.value.length) {
    ElMessage.warning('混图需先上传参考图');
    return;
  }
  if (mode.value === 'faceswap' && refImages.value.length < 2) {
    ElMessage.warning('换脸需上传 2 张图');
    return;
  }
  generating.value = true;
  try {
    const res = await aiHubApi.image({
      model_id: modelId.value,
      prompt: prompt.value.trim(),
      ratio: ratio.value,
      style: style.value.trim() || undefined,
      n: n.value,
      mode: mode.value,
      ref_images: refImages.value.length ? refImages.value : undefined,
      attach_urls: attachUrls.value.length ? attachUrls.value : undefined,
      confirm: confirmed || undefined,
    });
    if (res.data.code === 0) {
      lastImages.value = res.data.data.images || [];
      lastItems.value = res.data.data.items || [];
      // 附件已随任务落库，清空避免串到下一次生成
      attachUrls.value = [];
      lastCost.value = res.data.data.cost;
      lastFree.value = !!res.data.data.free;
      lastBalance.value = res.data.data.balance_after;
      await loadHistory();
      // 本次结果立即进入作品流：BYOK 不落任务表、历史接口延迟/缓存时，
      // 否则会出现「生成成功但页面上一直看不到图」。
      const taskId = res.data.data.task_id;
      if (!taskId || !history.value.some((h: any) => h.id === taskId)) {
        history.value.unshift({
          id: taskId || -(Date.now()),
          kind: 'image',
          result: JSON.stringify({ images: lastImages.value, items: lastItems.value }),
          prompt: prompt.value.trim(),
          created_at: new Date().toISOString(),
          like_count: 0, favorite_count: 0, comment_count: 0, share_count: 0,
          is_public: false,
        });
      }
      // 用户可在生成时直接选择公开到 AI 中台内部画廊
      if (autoPublish.value && res.data.data.task_id) {
        try {
          const pr = await aiHubApi.publishMedia(res.data.data.task_id, {
            public: true,
            title: publishTitle.value.trim() || prompt.value.trim().slice(0, 40),
            style: style.value.trim() || '',
          });
          if (pr.data.code === 0) {
            ElMessage.success('已生成并公开到「灵感广场」');
          } else {
            ElMessage.warning('生成成功，但公开失败：' + (pr.data.message || '未知原因'));
          }
        } catch {
          ElMessage.warning('生成成功，但公开到画廊失败；可在下方作品流里手动发布');
        }
      } else {
        ElMessage.success('生成成功');
      }
    }
  } catch (e: any) {
    const code = e?.response?.data?.code;
    const msg = e?.response?.data?.message || '生成失败';
    if (code === 42801 && !confirmed) {
      generating.value = false;
      try {
        await ElMessageBox.confirm(msg, '确认消耗', { type: 'warning', confirmButtonText: '确认并继续', cancelButtonText: '取消' });
        await generate(true);
        return;
      } catch {
        ElMessage.info('已取消');
        return;
      }
    }
    ElMessage.error(msg);
  }
  generating.value = false;
}
const publishRef = ref<any>(null);

// ── 导出与附件（gap-audit #17）──
const exporting = ref(false);

function attachmentsOf(t: any): any[] {
  try {
    const arr = JSON.parse(t.attachments || '[]');
    return Array.isArray(arr) ? arr : [];
  } catch {
    return [];
  }
}

function saveBlob(res: any, filename: string) {
  const blob = res.data instanceof Blob ? res.data : new Blob([res.data]);
  const a = document.createElement('a');
  a.href = URL.createObjectURL(blob);
  a.download = filename;
  a.click();
  URL.revokeObjectURL(a.href);
}

async function exportHistory() {
  exporting.value = true;
  try {
    const res = await aiHubApi.exportMedia('image');
    saveBlob(res, `ai-images-${Date.now()}.zip`);
    ElMessage.success('已导出（含 manifest 哈希清单）');
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '导出失败');
  } finally {
    exporting.value = false;
  }
}

// ── AIGC 导出（合规：显式角标 + 隐式字段）──
const aigcExportOpen = ref(false);
const aigcExportTarget = ref({ taskId: 0, index: 0, imageUrl: '', prompt: '' });

function openAigcExport(t: any, img: string, index: number) {
  aigcExportTarget.value = { taskId: t.id, index, imageUrl: img, prompt: t.prompt || '' };
  aigcExportOpen.value = true;
}

async function exportOne(t: any) {
  try {
    const res = await aiHubApi.exportMediaTask(t.id, true);
    saveBlob(res, `ai-media-${t.id}.zip`);
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '导出失败');
  }
}

// ---------- 作品流交互 ----------
const expandedIds = ref<Set<number>>(new Set());
function toggleExpand(id: number) {
  if (expandedIds.value.has(id)) expandedIds.value.delete(id);
  else expandedIds.value.add(id);
  // Set 是引用类型，Vue 不会因 mutate 触发更新，需换一个新实例
  expandedIds.value = new Set(expandedIds.value);
}

/** 最新一条（本次生成后 history 会重排，第一项就是它） */
function isLatest(t: any) {
  return history.value.length > 0 && history.value[0].id === t.id;
}

function imgCount(t: any) {
  const n = parseImages(t.result).length;
  return n >= 4 ? 4 : n === 2 ? 2 : 1;
}

function formatTime(iso: string) {
  if (!iso) return '';
  const d = new Date(iso);
  const pad = (v: number) => String(v).padStart(2, '0');
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

async function copyPrompt(t: any) {
  try {
    await navigator.clipboard.writeText(t.prompt || '');
    ElMessage.success('提示词已复制');
  } catch {
    ElMessage.warning('复制失败，请手动选择');
  }
}

/** 再来一张：回填提示词与风格，滚动到左侧顶部（不自动扣费） */
function reusePrompt(t: any) {
  prompt.value = t.prompt || '';
  if (t.style) style.value = t.style;
  ElMessage.success('提示词已回填，确认参数后点「生成」');
}

// 大图预览
const previewVisible = ref(false);
const previewSrc = ref('');
function preview(src: string) {
  previewSrc.value = src;
  previewVisible.value = true;
}

async function loadHistory() {
  try {
    const res = await aiHubApi.mediaHistory('image', 1);
    if (res.data.code === 0) history.value = res.data.data.list || [];
  } catch { /* ignore */ }
}

onMounted(() => {
  loadHistory();
  aigcApi.options().then((r) => {
    aiLabelText.value = r.data?.data?.enabled ? (r.data?.data?.label_text || 'AI生成') : '';
  }).catch(() => { aiLabelText.value = 'AI生成'; });
});
</script>
<style scoped src="./parts/image-panel.css"></style>
