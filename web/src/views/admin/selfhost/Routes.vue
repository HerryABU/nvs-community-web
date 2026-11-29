<template>
  <div class="aroute-wrap">
    <el-card shadow="never">
      <template #header>
        <div class="aroute-head">
          <div>
            <div class="aroute-title">反向代理管理</div>
            <div class="aroute-sub">按最长前缀匹配，并支持改写响应内容（与 gatewayhub 一致）；只有审核通过且已启用的路由才生效。</div>
          </div>
          <div class="aroute-tools">
            <el-input v-model="keyword" placeholder="搜索前缀/地址" clearable style="width: 200px" @keyup.enter="load()" />
            <el-button type="primary" @click="openEditor()">新建路由</el-button>
          </div>
        </div>
      </template>

      <el-alert type="warning" :closable="false" show-icon class="aroute-notice">
        对外路径形如 <code>{{ base }}/示例前缀/</code>（前缀挂在根路径，与 gatewayhub 一致）。平台不终止 TLS，HTTPS 请由外层网关承担。
      </el-alert>

      <el-form inline class="aroute-config">
        <el-form-item label="编译型语言必须提供源码">
          <el-switch v-model="sourceRequired" @change="saveConfig()" />
        </el-form-item>
        <el-form-item label="本机执行">
          <el-switch :model-value="false" disabled />
          <span class="aroute-hint">预留能力，当前不接受启用</span>
        </el-form-item>
      </el-form>

      <el-table :data="routes" v-loading="loading" stripe>
        <el-table-column v-if="!isMobile" label="ID" width="70" prop="id" />
        <el-table-column label="对外前缀" min-width="160">
          <template #default="{ row }"><code>{{ base }}{{ row.prefix }}/</code></template>
        </el-table-column>
        <el-table-column v-if="!isMobile" label="项目" width="100" prop="project_id" />
        <el-table-column label="上游地址" min-width="230" show-overflow-tooltip prop="target" />
        <el-table-column v-if="!isMobile" label="去前缀" width="90">
          <template #default="{ row }">{{ row.strip_prefix ? '是' : '否' }}</template>
        </el-table-column>
        <el-table-column v-if="!isMobile" label="超时" width="90">
          <template #default="{ row }">{{ row.timeout }}s</template>
        </el-table-column>
        <el-table-column label="外人可见" width="110">
          <template #default="{ row }">
            <el-tag size="small" :type="visType(row.visibility)">{{ visLabel(row.visibility) }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="状态" width="110">
          <template #default="{ row }">
            <el-tag :type="row.enabled ? 'success' : 'info'" size="small">{{ row.enabled ? '运行中' : '已停止' }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column v-if="!isMobile" label="错误" min-width="160" show-overflow-tooltip prop="last_error" />
        <el-table-column label="操作" width="240" fixed="right">
          <template #default="{ row }">
            <el-button link type="primary" @click="openEditor(row)">编辑</el-button>
            <el-button link :type="row.enabled ? 'warning' : 'success'" @click="toggle(row)">{{ row.enabled ? '停止' : '启用' }}</el-button>
            <el-button link type="danger" @click="remove(row.id)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>
      <el-empty v-if="!loading && !routes.length" description="还没有反向代理路由" />
      <div class="aroute-sum" v-if="total">共 {{ total }} 条路由，{{ active }} 条启用中</div>
    </el-card>

    <el-dialog v-model="visible" :title="form.id ? '编辑路由' : '新建路由'" :width="isMobile ? '94%' : '620px'" destroy-on-close>
      <el-form :model="form" label-width="110px">
        <el-form-item label="项目" required>
          <el-select v-model="form.project_id" filterable placeholder="仅显示已通过审核的项目" style="width: 100%" :disabled="!!form.id">
            <el-option v-for="p in approvedProjects" :key="p.id" :label="`#${p.id} ${p.name}`" :value="p.id" />
          </el-select>
          <div class="aroute-hint">编辑时项目不可改（路由按项目唯一）。如需换项目请新建后删除旧路由。</div>
        </el-form-item>
        <el-form-item label="对外前缀" required><el-input v-model="form.prefix" placeholder="/demo 或 /team/app" /><div class="aroute-hint">前缀挂在根路径，与 gatewayhub 一致；按最长前缀匹配。</div></el-form-item>
        <el-form-item label="上游地址" required><el-input v-model="form.target" placeholder="https://your-host:9000" /><div class="aroute-hint">网关→后端的目标地址；平台不终止 TLS。</div></el-form-item>
        <el-form-item label="去掉前缀"><el-switch v-model="form.strip_prefix" /><div class="aroute-hint">转发时剥掉对外前缀；多数 SPA 需开启。</div></el-form-item>
        <el-form-item label="超时（秒）"><el-input-number v-model="form.timeout" :min="1" :max="120" /><div class="aroute-hint">拨号 / TLS 握手 / 响应头超时，默认 10。</div></el-form-item>
        <el-form-item label="Cookie 帽子"><el-input v-model="form.cookie_hat" placeholder="可选，如 app__" /><div class="aroute-hint">GWh 同款：请求侧脱帽 + 响应侧加帽 + Path 收紧；留空则只收紧 Path。</div></el-form-item>
        <el-form-item label="丢弃外来 Cookie"><el-switch v-model="form.drop_foreign_cookies" /></el-form-item>
        <el-form-item label="自签 HTTPS"><el-switch v-model="form.tls_insecure_skip_verify" /><div class="aroute-hint">后端自签证书时开启（仅网关→后端这一段）。</div></el-form-item>
        <el-form-item label="SDK 登录回原站"><el-switch v-model="form.sdk_origin_auth" /><div class="aroute-hint">第三方 OAuth 回调改走原站域名，绕过开放平台域名白名单。</div></el-form-item>
        <el-form-item label="微信官方 AppID"><el-input v-model="form.wx_appid" placeholder="可选，如 wx932d4fdaf46d5611" /></el-form-item>
        <el-form-item label="外人可见">
          <el-radio-group v-model="form.visibility">
            <el-radio-button value="public">所有人</el-radio-button>
            <el-radio-button value="login">仅登录用户</el-radio-button>
            <el-radio-button value="admin">仅管理端</el-radio-button>
          </el-radio-group>
          <div class="aroute-hint">控制未登录的访客能否访问这个代理；收紧后访客会被拒绝。</div>
        </el-form-item>
        <el-collapse class="aroute-advanced">
          <el-collapse-item title="高级调参（GWh 同款）" name="advanced">
            <el-form-item label="OAuth 域名修正">
              <el-input v-model="form.oauth_redirect_map" placeholder='可选，如 {"chat-dev.deepseek.com":"chat.deepseek.com"}' />
              <div class="aroute-hint">JSON 对象：替换 redirect_uri 里的域名，只改域名不动路径/state。</div>
            </el-form-item>
            <el-form-item label="完全透传">
              <el-switch v-model="form.passthrough" />
              <div class="aroute-hint">零改写零注入，响应字节原样返回；用于反爬严格站点。</div>
            </el-form-item>
            <el-form-item label="响应删除规则">
              <el-input v-model="form.response_strip" type="textarea" :rows="2" placeholder='可选，如 {"headers":["X-WAF-UUID"],"cookies":["x-waf-"]}' />
              <div class="aroute-hint">JSON：按名删响应头、按前缀删 Set-Cookie。</div>
            </el-form-item>
            <el-form-item label="iframe 透传">
              <el-input v-model="form.iframe_bridge" type="textarea" :rows="2" placeholder='可选，如 {"origin":"https://fanqienovel.com","timeout":8000}' />
              <div class="aroute-hint">JSON：用官方域名 iframe 承载页面；被 X-Frame-Options 拒时回退。</div>
            </el-form-item>
          </el-collapse-item>
        </el-collapse>
      </el-form>
      <template #footer>
        <el-button @click="visible = false">取消</el-button>
        <el-button type="primary" @click="save()">保存并热加载</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, onMounted } from 'vue';
import { ElMessage, ElMessageBox } from 'element-plus';
import { selfhostApi, type SelfHostRoute, type SelfHostProject } from '@/api/selfhost';
import { useIsMobile } from '@/utils/mobile';

const isMobile = useIsMobile();
const loading = ref(false);
const visible = ref(false);
const keyword = ref('');
const routes = ref<SelfHostRoute[]>([]);
const approvedProjects = ref<SelfHostProject[]>([]);
const total = ref(0);
const active = ref(0);
const base = ref('/sh');
const sourceRequired = ref(true);
const form = reactive<Partial<SelfHostRoute>>({});

const VIS_LABEL: Record<string, string> = { public: '所有人', login: '仅登录', admin: '仅管理端' };
function visLabel(v?: string) { return VIS_LABEL[v || 'public'] || '所有人'; }
function visType(v?: string) { return (v || 'public') === 'public' ? 'info' : (v === 'admin' ? 'danger' : 'warning'); }

async function load() {
  loading.value = true;
  try {
    const [r, p, cfg] = await Promise.all([
      selfhostApi.adminListRoutes(keyword.value),
      selfhostApi.adminListProjects('approved'),
      selfhostApi.adminConfig(),
    ]);
    routes.value = r.data.data.routes || [];
    total.value = r.data.data.total || 0;
    active.value = r.data.data.active || 0;
    base.value = r.data.data.base || '';
    approvedProjects.value = p.data.data.projects || [];
    sourceRequired.value = cfg.data.data.source_required;
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '加载失败');
  } finally {
    loading.value = false;
  }
}

function openEditor(row?: SelfHostRoute) {
  Object.keys(form).forEach((k) => delete (form as any)[k]);
  Object.assign(form, row ? { ...row } : {
    project_id: approvedProjects.value[0]?.id || 0, prefix: '', target: '',
    strip_prefix: true, timeout: 10, cookie_hat: '', drop_foreign_cookies: false,
    tls_insecure_skip_verify: false, sdk_origin_auth: false, wx_appid: '',
    oauth_redirect_map: '', passthrough: false, response_strip: '',
    iframe_bridge: '', visibility: 'public',
  });
  visible.value = true;
}

async function save() {
  try {
    await selfhostApi.adminSaveRoute(form);
    visible.value = false;
    ElMessage.success('路由已保存并生效');
    await load();
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '保存失败');
  }
}

async function toggle(row: SelfHostRoute) {
  try {
    await selfhostApi.adminToggleRoute(row.id, !row.enabled);
    await load();
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '操作失败');
  }
}

async function remove(id: number) {
  try {
    await ElMessageBox.confirm('删除后该路径立即失效，确定继续？', '提示', { type: 'warning' });
    await selfhostApi.adminDeleteRoute(id);
    await load();
  } catch (e: any) {
    if (e !== 'cancel' && e !== 'close') ElMessage.error(e?.response?.data?.message || '删除失败');
  }
}

async function saveConfig() {
  try {
    await selfhostApi.adminSaveConfig(sourceRequired.value);
    ElMessage.success('配置已保存');
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '配置保存失败');
  }
}

onMounted(load);
</script>

<style scoped>
.aroute-wrap { padding: 16px; }
.aroute-head { display: flex; justify-content: space-between; align-items: center; gap: 16px; }
.aroute-title { font-size: 18px; font-weight: 700; }
.aroute-sub { font-size: 12px; color: var(--el-text-color-secondary); }
.aroute-tools { display: flex; gap: 8px; }
.aroute-notice { margin-bottom: 12px; }
.aroute-config { margin-bottom: 8px; }
.aroute-hint { font-size: 12px; color: var(--el-text-color-secondary); margin-left: 8px; line-height: 1.5; }
.aroute-advanced { width: 100%; margin: 4px 0; }
.aroute-advanced :deep(.el-collapse-item__header) { font-size: 13px; color: var(--el-color-primary); }
.aroute-sum { margin-top: 10px; font-size: 12px; color: var(--el-text-color-secondary); }
</style>

@media (max-width: 767px) {
  .aroute-wrap { padding: 8px; }
  .aroute-head { flex-direction: column; align-items: stretch; gap: 10px; }
  .aroute-tools { flex-wrap: wrap; }
  .aroute-tools .el-input { width: 100% !important; }
  .aroute-config { display: flex; flex-direction: column; align-items: stretch; }
  :deep(.el-form-item__label) { padding-bottom: 2px; }
}
