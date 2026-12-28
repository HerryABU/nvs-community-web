<template>
  <div class="admin-page">
    <AdminHeader title="AI 模型池" subtitle="OpenAI 兼容上游配置：密钥加密存储、按量计费，编辑区 AI 助手的数据来源" :icon="MagicStick" />

    <!-- 两级导航：一级「模型配置 / 模型统计 / 路由与定价」，二级再按渠道·模型·厂商分视图。
         本页信息量太大（原先 5 块全摊一屏），一级切主题、二级切视角，
         当前两级都写进 URL hash（#config/channel），刷新停在原处、可直接分享。 -->
    <div class="pool-nav">
      <div class="pool-tabs pool-tabs-l1" role="tablist">
        <button
          v-for="t in level1Tabs"
          :key="t.key"
          type="button"
          role="tab"
          class="pool-tab"
          :class="{ active: level1 === t.key }"
          :aria-selected="level1 === t.key"
          @click="switchLevel1(t.key)"
        >
          <span class="pool-tab-ico">{{ t.icon }}</span>
          <span class="pool-tab-label">{{ t.label }}</span>
        </button>
      </div>
      <div class="pool-tabs pool-tabs-l2" role="tablist">
        <button
          v-for="t in level2Tabs"
          :key="t.key"
          type="button"
          role="tab"
          class="pool-tab pool-tab-sm"
          :class="{ active: level2 === t.key }"
          :aria-selected="level2 === t.key"
          @click="switchLevel2(t.key)"
        >
          <span class="pool-tab-label">{{ t.label }}</span>
          <span v-if="t.count !== null" class="pool-tab-count">{{ t.count }}</span>
        </button>
      </div>
    </div>

    <div class="admin-page-body">
      <p class="hint-text">
        AI 为<b>默认关闭</b>的增值能力：开启后用户可在 AI 工作台使用对话 / 绘画 / 视频，作者还能在章节编辑器调用「续写 / 润色 / 扩写 / 摘要」。
        <b>对话</b>按 tokens 计费（每 1K 代币价，0 = 免费），<b>绘画 / 视频</b>按次计费（每次调用代币价）；真实用量以上游返回为准，价格快照随代币流水落库可对账。
        上游密钥经 AES-256-GCM 加密落库，<b>只写不读</b>（编辑时留空表示不更换）。
        每种类型至少配置一个启用模型，用户端才会显示对应入口。
      </p>

      <!-- ============ 总开关 ============ -->
      <div class="admin-panel">
        <div class="enable-row">
          <span>启用 AI 功能</span>
          <el-switch v-model="config.enabled" @change="saveConfig" />
        </div>
        <p class="muted small" style="margin:0">关闭后用户端 AI 入口立即隐藏，进行中的调用不受影响。</p>
      </div>

      <PoolRoutePolicy v-show="at('policy', 'route')" />

      <!-- ============ 自由添加（手工逐个建，不受渠道约束） ============ -->
      <div v-show="at('config', 'free')" class="admin-panel" style="margin-top:16px">
        <SectionHeader title="自由添加" subtitle="手工填上游地址与模型 ID，一个也行——不依赖渠道能否列出模型" :icon="'✍️'" gradient="indigo" />
        <div class="free-grid">
          <div class="free-card">
            <div class="free-step">1</div>
            <h5 class="free-title">填上游与模型 ID</h5>
            <p class="free-desc">
              适合上游不支持 <code>/models</code> 列表、或只想接某几个特定模型的情况。
              填完即用，密钥 AES-256-GCM 加密落库。
            </p>
            <el-button type="primary" :icon="Plus" @click="modelFormRef.openCreate()">手动添加模型</el-button>
          </div>
          <div class="free-card">
            <div class="free-step">2</div>
            <h5 class="free-title">也可以从渠道批量拉</h5>
            <p class="free-desc">
              上游是 OpenAI 兼容且开放 <code>/models</code> 时，填一次地址与密钥就能把可用模型全列出来勾选导入，
              免去逐个手填。
            </p>
            <el-button @click="pullRef.open()"><span class="btn-emoji">🔌</span>从渠道拉取</el-button>
          </div>
          <div class="free-card">
            <div class="free-step">3</div>
            <h5 class="free-title">调价与可见性</h5>
            <p class="free-desc">
              添加后在「按模型」里设价格与「导入后对用户可见」；
              对话按 1K tokens 计价，绘画/视频按次计价，0 = 免费。
            </p>
            <el-button @click="switchLevel1('config'); switchLevel2('model')">去按模型查看</el-button>
          </div>
        </div>
      </div>

      <!-- ============ 按渠道（渠道视角：地址 → 模型数 → 拉取/查余额） ============ -->
      <div v-show="at('config', 'channel')" class="admin-panel" style="margin-top:16px">
        <SectionHeader title="按渠道" subtitle="同一个上游地址下的模型共用一份密钥与余额；先看渠道，再决定拉什么" :icon="'🏢'" gradient="teal" />
        <div class="table-toolbar">
          <span class="muted small">
            共 {{ channelGroups.length }} 条渠道 · {{ models.length }} 个模型
            <template v-if="selectedChannels.length"> · 已选 {{ selectedChannels.length }} 条</template>
          </span>
          <span>
            <el-button v-if="selectedChannels.length" @click="batchToggleChannels(false)">批量停用</el-button>
            <el-button v-if="selectedChannels.length" @click="batchToggleChannels(true)">批量启用</el-button>
            <el-button v-if="selectedChannels.length" type="danger" plain @click="batchDeleteChannels">批量删除</el-button>
            <el-button @click="monitorRef.open()">临时监控</el-button>
            <el-button :loading="balanceRef?.loading" @click="balanceRef.open()">渠道余额</el-button>
            <el-button type="primary" @click="pullRef.open()"><span class="btn-emoji">🔌</span>新增渠道并拉取</el-button>
          </span>
        </div>
        <el-table v-if="channelGroups.length" ref="channelTableRef" :data="channelGroups" style="width:100%" size="small"
          row-key="base_url" @selection-change="onChannelSelection">
          <el-table-column type="selection" width="46" reserve-selection />
          <el-table-column prop="base_url" label="上游地址" min-width="280" show-overflow-tooltip />
          <el-table-column prop="models" label="模型数" width="90" />
          <!-- 状态直接取自模型：整条渠道下所有模型都停用才算停用。
               批量启停会同时改模型/账号/卡密，这里只反映用户最关心的「能不能调模型」。 -->
          <el-table-column label="状态" width="110">
            <template #default="{ row }">
              <el-tag :type="row.enabled ? 'success' : 'info'" size="small" effect="plain">
                {{ row.enabled ? '启用' : '已停用' }}
              </el-tag>
            </template>
          </el-table-column>
          <!-- 只按「有没有配置密钥」显示：卡密池的逐渠道可用数要点开才有，
               之前这里引用了不存在的 keyStats，导致每行渲染都抛 TypeError（表格静默出错） -->
          <el-table-column label="密钥来源" width="110">
            <template #default="{ row }">
              <el-tag v-if="row.hasKey" size="small" type="info">模型自带</el-tag>
              <el-tag v-else size="small" type="danger">未配置</el-tag>
            </template>
          </el-table-column>
          <el-table-column label="操作" width="290">
            <template #default="{ row }">
              <el-button link size="small" :type="row.enabled ? 'warning' : 'success'" @click="batchToggleChannels(!row.enabled, row.aliases)">
                {{ row.enabled ? '停用' : '启用' }}
              </el-button>
              <el-button link size="small" type="primary" @click="cardKeysRef.open(row.base_url)">卡密池</el-button>
              <!-- 渠道内直接监控：地址自动带过去，站长只需填令牌与用户 ID -->
              <el-button link size="small" @click="monitorRef.open(row.base_url)">监控</el-button>
              <!-- 直接拉取：密钥留空就用该渠道已加密保存的那份 -->
              <el-button link size="small" @click="pullRef.open(row.base_url)">拉取</el-button>
              <el-button link size="small" @click="switchLevel2('model')">查看模型</el-button>
            </template>
          </el-table-column>
        </el-table>
        <StateBlock v-else state="empty" title="还没有渠道" description="点「新增渠道并拉取」填上游地址与密钥，即可批量导入模型" />
      </div>


      <PoolUsageStats v-show="level1 === 'stats'" :dim="level2 === 'model' || level2 === 'vendor' ? level2 : 'channel'" />
      <PoolChannelSpend v-show="level1 === 'stats'" style="margin-top:16px" />

      <!-- ============ 模型列表 ============ -->
      <div v-show="at('config', 'model')" class="admin-panel" style="margin-top:16px">
        <SectionHeader title="模型列表" subtitle="可配置多个上游，按优先级取用" :icon="'🤖'" gradient="purple" />
        <div class="table-toolbar">
          <span class="muted small">共 {{ models.length }} 个模型（启用 {{ enabledCount }} 个）</span>
          <el-button @click="pullRef.open()"><span class="btn-emoji">🔌</span>从渠道拉取</el-button>
          <el-button :loading="balanceRef?.loading" @click="balanceRef.open()">渠道余额</el-button>
          <el-button v-if="hiddenCount > 0" type="warning" plain @click="revealAll">
            开放 {{ hiddenCount }} 个隐藏模型
          </el-button>
          <el-button type="primary" :icon="Plus" @click="modelFormRef.openCreate()">添加模型</el-button>
        </div>

        <!-- 空态：直接给可点的预设卡片。
             原来只有一行「暂无模型，点击右上角添加」，而"添加模型"弹窗里有 11 个字段要填
             （上游地址 / 模型标识 / API 协议 / 三档价格…）—— 多数站长在这里就放弃了，
             这也是「AI 开了但啥也没有」最常见的原因。 -->
        <div v-if="!loading && models.length === 0" class="pool-empty">
          <p class="pool-empty-tip">
            还没有模型。选一个预设<strong>一键创建</strong>，创建后到「密钥池」补上游密钥即可使用：
          </p>
          <div class="pool-preset-grid">
            <button
              v-for="p in quickPresets"
              :key="p.key"
              type="button"
              class="pool-preset"
              :disabled="quickAdding === p.key"
              @click="quickAdd(p)"
            >
              <span class="pool-preset-name">{{ p.name }}</span>
              <span class="pool-preset-meta">
                <el-tag size="small" :type="kindTag(p.kind)">{{ kindLabel(p.kind) }}</el-tag>
                <span v-if="p.vendor" class="pool-preset-vendor">{{ p.vendor }}</span>
              </span>
              <span class="pool-preset-price">
                {{ p.kind === 'chat' ? '按 tokens 计费' : `${p.price_call || 0} 代币 / 次` }}
              </span>
              <span v-if="!p.base_url" class="pool-preset-warn">需填中转地址</span>
              <span v-else class="pool-preset-ready">✓ 可一键创建</span>
            </button>
          </div>
          <div class="pool-empty-foot">
            <el-button text type="primary" @click="modelFormRef.openCreate()">手工添加（自定义上游）</el-button>
          </div>
        </div>

        <el-table v-else :data="models" v-loading="loading" style="width:100%">
          <el-table-column prop="name" label="展示名" min-width="110" show-overflow-tooltip />
          <el-table-column label="类型" width="80">
            <template #default="{ row }">
              <el-tag size="small" :type="kindTag(row.kind)">{{ kindLabel(row.kind) }}</el-tag>
            </template>
          </el-table-column>
          <el-table-column prop="model_id" label="上游模型 ID" min-width="140" show-overflow-tooltip />
          <el-table-column prop="base_url" label="上游地址" min-width="180" show-overflow-tooltip />
          <el-table-column label="密钥" width="90">
            <template #default="{ row }">
              <el-tag size="small" :type="row.has_api_key ? 'success' : 'info'">
                {{ row.has_api_key ? '已配置' : '未配置' }}
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column label="价格" min-width="150">
            <template #default="{ row }">
              <span v-if="row.kind === 'chat'" class="mono">{{ row.price_in || 0 }} / {{ row.price_out || 0 }}</span>
              <span v-else class="mono">{{ row.price_call || 0 }}</span>
              <span class="muted small">{{ row.kind === 'chat' ? '每 1K tokens 入/出' : '每次调用' }}</span>
            </template>
          </el-table-column>
          <el-table-column prop="max_tokens" label="默认输出上限" width="120" />
          <el-table-column label="启用" width="80">
            <template #default="{ row }">
              <el-switch v-model="row.enabled" size="small" @change="toggleEnabled(row)" />
            </template>
          </el-table-column>
          <!-- 前台可见：不管这个开关，用户在模型选择里就看不到 —— 拉取导入默认是隐藏的 -->
          <el-table-column label="前台可见" width="96">
            <template #default="{ row }">
              <el-switch
                :model-value="row.user_visible !== false"
                size="small"
                @change="(v: any) => toggleUserVisible(row, v)"
              />
            </template>
          </el-table-column>
          <el-table-column prop="priority" label="优先级" width="80" />
          <el-table-column label="操作" width="268" fixed="right">
            <template #default="{ row }">
              <el-tooltip content="按模型的旧密钥池（兼容保留）。新配置请到「按渠道 → 卡密池」，同一渠道下的模型共用。" placement="top">
                <el-button size="small" text @click="apiKeysRef.open(row)">旧密钥池</el-button>
              </el-tooltip>
              <el-button size="small" text type="warning" @click="reconcileRef.open(row)">对账</el-button>
              <el-button size="small" text type="primary" @click="modelFormRef.openEdit(row)">编辑</el-button>
              <el-button size="small" text type="danger" @click="removeModel(row)">删除</el-button>
            </template>
          </el-table-column>
          <template #empty><EmptyState icon="🤖" text="暂无模型，点击右上角添加" /></template>
        </el-table>
      </div>
    </div>

    <PoolVendors :visible="at('config', 'vendor')" @count-change="vendorCount = $event" />

      <PoolPricing ref="pricingRef" v-show="at('policy', 'pricing')" style="margin-top:16px" @count="(n: number) => (pricingCount = n)" />

      <!-- 弹窗与抽屉按职责拆分到 parts/，此处仅装配与调度 -->
      <PoolPull ref="pullRef" @changed="loadModels" />
      <PoolCardKeys ref="cardKeysRef" @changed="loadModels" @open-monitor="(u: string) => monitorRef.open(u)" />
      <PoolMonitor ref="monitorRef" />
      <PoolBalance ref="balanceRef" @open-monitor="(u: string) => monitorRef.open(u)" />
      <PoolReconcile ref="reconcileRef" />
      <PoolModelForm ref="modelFormRef" @changed="loadModels" />
      <PoolApiKeys ref="apiKeysRef" />
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, computed, onMounted, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { ElMessage, ElMessageBox } from 'element-plus';
import { MagicStick, Plus } from '@element-plus/icons-vue';
import AdminHeader from '@/components/admin/AdminHeader.vue';
import SectionHeader from '@/components/common/SectionHeader.vue';
import EmptyState from '@/components/common/EmptyState.vue';
import { aiApi, channelAccountApi, channelBatchApi, type AdminAiModel, type AiModelPreset, type AiVendor, type AiCategoryPrice, type AiVendorMatrixEntry, type ProviderModelSuggestion, type AdminChannelReport, type CostRateSetting, type AiChannelAccount } from '@/api/ai';
import { adminApi } from '@/api/admin';
import StateBlock from '@/components/common/StateBlock.vue';
import PoolChannelSpend from './parts/PoolChannelSpend.vue';
import PoolRoutePolicy from './parts/PoolRoutePolicy.vue';
import PoolUsageStats from './parts/PoolUsageStats.vue';
import PoolVendors from './parts/PoolVendors.vue';

// ==================== 两级导航（URL query 参数） ====================
// 一级决定"做什么"，二级决定"从哪个角度看"。两层都用 query 参数表达：
import PoolPricing from './parts/PoolPricing.vue';
import PoolPull from './parts/PoolPull.vue';
import PoolCardKeys from './parts/PoolCardKeys.vue';
import PoolMonitor from './parts/PoolMonitor.vue';
import PoolBalance from './parts/PoolBalance.vue';
import PoolReconcile from './parts/PoolReconcile.vue';
import PoolModelForm from './parts/PoolModelForm.vue';
import PoolApiKeys from './parts/PoolApiKeys.vue';
import { kindLabel, kindTag } from './parts/poolHelpers';

//   /admin/ai-pool?tab=config&view=channel   —— 模型配置 · 按渠道
//   /admin/ai-pool?tab=stats&view=model      —— 模型统计 · 按模型
// 用 query 而不是 #hash：参数能随路由一起被 vue-router 管理，
// 浏览器前进/后退、直接粘贴链接、外部跳转都能正确复位；
// 也与后台已有的 ?item= 深链约定一致，不会出现两套地址风格。
type L1 = 'config' | 'stats' | 'policy';
type L2 = 'free' | 'channel' | 'model' | 'vendor' | 'route' | 'pricing';

// 一级 → 可用二级（顺序即按钮顺序）
const LEVEL2_MAP: Record<L1, { key: L2; label: string }[]> = {
  config: [
    { key: 'free', label: '自由添加' },
    { key: 'channel', label: '按渠道' },
    { key: 'model', label: '按模型' },
    { key: 'vendor', label: '按厂商' },
  ],
  stats: [
    { key: 'channel', label: '按渠道' },
    { key: 'model', label: '按模型' },
    { key: 'vendor', label: '按厂商' },
  ],
  policy: [
    { key: 'route', label: '路由策略' },
    { key: 'pricing', label: '分类定价' },
  ],
};

// 注意：本页另有一个 route = reactive({...}) 表示「模型路由策略」，
// 所以路由对象改名为 navRoute/navRouter，避免标识符冲突（构建期直接报重复声明）。
const navRoute = useRoute();
const navRouter = useRouter();

function parseQuery(): { l1: L1; l2: L2 } {
  const a = String(navRoute.query.tab || '');
  const b = String(navRoute.query.view || '');
  if (a === 'config' || a === 'stats' || a === 'policy') {
    const list = LEVEL2_MAP[a as L1];
    const hit = list.find((x) => x.key === b);
    // 二级缺失或不匹配时取该项的第一个，避免"一级选中但下面空白"
    return { l1: a as L1, l2: (hit ? hit.key : list[0].key) };
  }
  return { l1: 'config', l2: 'model' };
}

const initialRoute = parseQuery();
const level1 = ref<L1>(initialRoute.l1);
const level2 = ref<L2>(initialRoute.l2);

const level1Tabs = [
  { key: 'config' as L1, label: '模型配置', icon: '⚙️' },
  { key: 'stats' as L1, label: '模型统计', icon: '📊' },
  { key: 'policy' as L1, label: '路由与定价', icon: '🧭' },
];

// 二级按钮带计数，省得逐个点开确认
const vendorCount = ref(0);
const pricingCount = ref(0);

const level2Tabs = computed(() => {
  const base = LEVEL2_MAP[level1.value];
  const counts: Partial<Record<L2, number | null>> = {
    free: null,
    channel: channelGroups.value.length,
    model: models.value.length,
    vendor: vendorCount.value,
    route: null,
    pricing: pricingCount.value,
  };
  return base.map((t) => ({ ...t, count: counts[t.key] ?? null }));
});

/** 当前显示的是否为「一级/二级」这一格 */
function at(l1: L1, l2: L2) {
  return level1.value === l1 && level2.value === l2;
}

function syncQuery() {
  // 保留其它 query（如侧栏深链用的 ?item=），只覆盖本页这两个参数；
  // replace 而非 push：切 tab 不该在浏览历史里堆一串中间态
  navRouter.replace({ query: { ...navRoute.query, tab: level1.value, view: level2.value } });
}

function switchLevel1(k: L1) {
  level1.value = k;
  // 切一级时回到它的第一个二级，避免停留在上一级的二级项上（比如 policy/route）
  const list = LEVEL2_MAP[k];
  if (!list.some((x) => x.key === level2.value)) level2.value = list[0].key;
  syncQuery();
}

function switchLevel2(k: L2) {
  level2.value = k;
  syncQuery();
}

// 地址栏被外部改动（粘贴链接、前进/后退）时同步视图
watch(
  () => [navRoute.query.tab, navRoute.query.view],
  () => {
    const { l1, l2 } = parseQuery();
    if (l1 === level1.value && l2 === level2.value) return;
    level1.value = l1;
    level2.value = l2;
  },
);
// ---------- 按渠道视图（从已有模型聚合出渠道列表，不额外请求） ----------
const channelGroups = computed(() => {
  type ChannelGroup = {
    base_url: string;
    /** 该组下所有原始地址，传给后端批量接口时一起带上，避免只命中其中一条 */
    aliases: string[];
    models: number;
    enabledModels: number;
    hasKey: boolean;
    /** 该渠道下所有模型都停用才算停用；只要有一个启用，渠道就还能用 */
    enabled: boolean;
  };
  const map = new Map<string, ChannelGroup>();
  for (const m of models.value) {
    const raw = (m.base_url || '').trim() || '(未配置上游)';
    // 同一个上游常被存成多条（带不带 /v1、带不带尾斜杠），
    // 例如 https://api.deepseek.com/ 与 https://api.deepseek.com/v1 实为一条渠道。
    // 按小写去尾斜杠 + 剥 /v1 合并展示，否则后台列表凭空多出重复渠道。
    const k = raw.replace(/\/+$/, '').replace(/\/v1$/i, '').toLowerCase();
    if (!map.has(k)) {
      map.set(k, { base_url: raw, aliases: [], models: 0, enabledModels: 0, hasKey: false, enabled: false });
    }
    const g = map.get(k)!;
    if (!g.aliases.includes(raw)) g.aliases.push(raw);
    g.models += 1;
    if (m.enabled) g.enabledModels += 1;
    if ((m as any).has_api_key) g.hasKey = true;
  }
  const list = [...map.values()];
  for (const g of list) g.enabled = g.enabledModels > 0;
  return list.sort((a, b) => b.models - a.models);
});

// ---------- 渠道批量操作 ----------
const channelTableRef = ref<any>(null);
const selectedChannels = ref<{ base_url: string }[]>([]);
function onChannelSelection(rows: { base_url: string }[]) {
  selectedChannels.value = rows || [];
}
function clearChannelSelection() {
  channelTableRef.value?.clearSelection();
  selectedChannels.value = [];
}

async function batchToggleChannels(enabled: boolean, explicitUrls?: string[]) {
  // 不传地址就用当前勾选；传了地址就是表格行内的单条启停（不必先勾选）
  // aliases 包含同一渠道的所有原始写法（/v1、尾斜杠等），否则只处理其中一条
  const urls = (explicitUrls ?? selectedChannels.value.flatMap((r: any) => (r.aliases?.length ? r.aliases : [r.base_url]))).filter(Boolean);
  if (!urls.length) {
    ElMessage.warning('请先勾选要操作的渠道');
    return;
  }
  try {
    const res = await channelBatchApi.toggle(urls, enabled);
    if (res.data.code === 0) {
      ElMessage.success(res.data.data?.message || `已${enabled ? '启用' : '停用'} ${urls.length} 条渠道`);
      if (!explicitUrls) clearChannelSelection();
      await loadModels();
    } else {
      ElMessage.error(res.data?.message || '操作失败，请重试');
    }
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '操作失败，请重试');
  }
}

async function batchDeleteChannels() {
  const urls = selectedChannels.value.flatMap((r: any) => (r.aliases?.length ? r.aliases : [r.base_url])).filter(Boolean);
  if (!urls.length) {
    ElMessage.warning('请先勾选要删除的渠道');
    return;
  }
  try {
    // 硬删不可恢复，且会连带删掉模型、账号与卡密 —— 必须二次确认并把后果说清
    await ElMessageBox.confirm(
      `将删除选中的 ${urls.length} 条渠道，以及这些地址下的全部模型、保存的凭据和卡密池。此操作不可恢复。`,
      '确认批量删除渠道',
      { type: 'warning', confirmButtonText: '确认删除', cancelButtonText: '取消' },
    );
  } catch {
    return;
  }
  try {
    const res = await channelBatchApi.remove(urls);
    if (res.data.code === 0) {
      ElMessage.success(res.data.data?.message || `已删除 ${urls.length} 条渠道`);
      clearChannelSelection();
      await loadModels();
    } else {
      ElMessage.error(res.data?.message || '删除失败，请重试');
    }
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '删除失败，请重试');
  }
}


// ---------- 总开关 ----------
const config = reactive<{ enabled: boolean }>({ enabled: false });

async function loadConfig() {
  try {
    const res = await aiApi.getConfig();
    if (res.data.code === 0) config.enabled = res.data.data.enabled;
  } catch { /* ignore */ }
}

async function saveConfig(v: boolean) {
  try {
    const res = await aiApi.setConfig({ enabled: v });
    if (res.data.code === 0) ElMessage.success(v ? 'AI 已开启' : 'AI 已关闭');
    else config.enabled = !v; // 失败回滚开关
  } catch {
    config.enabled = !v;
    ElMessage.error('保存失败');
  }
}

// ---------- 模型列表 ----------
const models = ref<AdminAiModel[]>([]);
const loading = ref(false);
const enabledCount = computed(() => models.value.filter((m) => m.enabled).length);

async function loadModels() {
  loading.value = true;
  try {
    const res = await aiApi.listModels();
    if (res.data.code === 0) models.value = res.data.data.list || [];
  } catch { /* ignore */ }
  loading.value = false;
}

// 前台可见（user_visible）：拉取导入的模型默认 false，用户在选择器里看不到
const hiddenCount = computed(() => models.value.filter((m: any) => m.user_visible === false).length);

async function toggleUserVisible(row: any, v: any) {
  const want = !!v;
  const prev = row.user_visible;
  row.user_visible = want;
  try {
    const res = await aiApi.updateModel(row.id, { user_visible: want } as any);
    if (res.data?.code !== 0) {
      row.user_visible = prev;
      ElMessage.error('保存失败');
      return;
    }
    ElMessage.success(want ? `「${row.name}」已对用户开放` : `「${row.name}」已从前台隐藏`);
  } catch (e: any) {
    row.user_visible = prev;
    ElMessage.error(e?.response?.data?.message || '保存失败');
  }
}

/** 一次性把所有隐藏模型开放给用户（拉取渠道后最常见的一步） */
async function revealAll() {
  const hidden = models.value.filter((m: any) => m.user_visible === false);
  if (!hidden.length) {
    ElMessage.info('所有模型都已对用户可见');
    return;
  }
  try {
    await ElMessageBox.confirm(
      `这会把 ${hidden.length} 个模型设为「对用户可见」，用户随即能在模型选择与价目表里看到它们。继续？`,
      '开放给用户',
      { type: 'warning', confirmButtonText: '全部开放' },
    );
  } catch {
    return;
  }
  let ok = 0;
  for (const m of hidden) {
    try {
      const res = await aiApi.updateModel(m.id, { user_visible: true } as any);
      if (res.data?.code === 0) {
        m.user_visible = true;
        ok++;
      }
    } catch {
      /* 单个失败不影响其它 */
    }
  }
  ElMessage.success(`已开放 ${ok} / ${hidden.length} 个模型`);
}

async function toggleEnabled(row: AdminAiModel) {
  try {
    const res = await aiApi.updateModel(row.id, { enabled: row.enabled } as any);
    if (res.data.code !== 0) row.enabled = !row.enabled;
  } catch {
    row.enabled = !row.enabled;
    ElMessage.error('操作失败');
  }
}

// ---------- 创建 / 编辑 ----------
// 厂商预设列表用于空态「一键创建」；表单内部的预设选择与预填由 PoolModelForm 自管
const presets = ref<AiModelPreset[]>([]);
async function loadPresets() {
  try {
    const res = await aiApi.aiModelPresets();
    if (res.data.code === 0) presets.value = res.data.data.list || [];
  } catch { /* ignore */ }
}

const quickPresets = computed(() => {
  const kindOrder = ['chat', 'image', 'video'];
  return [...presets.value]
    .sort((a, b) => {
      const ua = a.base_url ? 0 : 1;
      const ub = b.base_url ? 0 : 1;
      if (ua !== ub) return ua - ub;
      return kindOrder.indexOf(a.kind) - kindOrder.indexOf(b.kind);
    })
    .slice(0, 8);
});
const quickAdding = ref('');

async function quickAdd(p: AiModelPreset) {
  // base_url 空 → 不能直接落地，改为打开弹窗并预填，让站长补自己的中转地址
  if (!p.base_url) {
    modelFormRef.value?.openCreateWithPreset(p.key);
    ElMessage.info('该厂商没有统一公共端点，请填写你自己的中转地址');
    return;
  }
  quickAdding.value = p.key;
  try {
    const res = await aiApi.createModel({
      name: p.name,
      kind: p.kind,
      model_id: p.model_id,
      base_url: p.base_url,
      price_in: 0,
      price_out: 0,
      price_call: p.price_call || 0,
      max_tokens: 2048,
      temperature: 0.7,
      priority: 0,
      enabled: true,
      api_kind: p.api_kind,
      provider_hint: p.provider_hint || '',
      vendor: p.vendor || '',
      note: p.note || '',
    });
    if (res.data.code === 0) {
      // 明确说清"还没完"：少了密钥，用户侧仍然调不通，是最容易卡住的一步
      ElMessage.success(`已添加「${p.name}」，下一步：点该行「密钥池」填入上游密钥`);
      await loadModels();
    }
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '添加失败');
  }
  quickAdding.value = '';
}
async function removeModel(row: AdminAiModel) {
  try {
    await ElMessageBox.confirm(`确定删除模型「${row.name}」？`, '删除确认', { type: 'warning' });
  } catch { return; }
  try {
    const res = await aiApi.deleteModel(row.id);
    if (res.data.code === 0) {
      ElMessage.success('已删除');
      await loadModels();
    }
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '删除失败');
  }
}

// ---------- 从渠道拉取模型（L5） ----------
// ---------- 子组件引用（弹窗按职责自管状态，父级只调度打开） ----------
const pricingRef = ref<any>(null);
const pullRef = ref<any>(null);
const cardKeysRef = ref<any>(null);
const monitorRef = ref<any>(null);
const balanceRef = ref<any>(null);
const reconcileRef = ref<any>(null);
const modelFormRef = ref<any>(null);
const apiKeysRef = ref<any>(null);

onMounted(() => {
  loadConfig();
  loadModels();
  loadPresets();
});
</script>

<style scoped src="./parts/pool.css"></style>
