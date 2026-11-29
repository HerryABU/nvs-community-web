<template>
  <div class="dr-wrap">
    <el-card shadow="never">
      <template #header>
        <div class="dr-head">
          <div>
            <div class="dr-title">端口直派</div>
            <div class="dr-sub">和 gatewayhub 一样，管理员可以直接把对外路径指向本机端口，保存后立即生效，不需要项目审核。</div>
          </div>
          <el-button type="primary" @click="openEditor()">新建指派</el-button>
        </div>
      </template>
      <el-alert type="warning" :closable="false" show-icon class="dr-notice">
        仅管理员可配置。对外路径为 <code>/前缀/</code>，上游固定为 <code>127.0.0.1:端口</code>。
      </el-alert>
      <el-table :data="routes" v-loading="loading" stripe>
        <el-table-column label="对外路径" min-width="180">
          <template #default="{ row }"><code>{{ row.prefix }}/</code></template>
        </el-table-column>
        <el-table-column label="本机端口" width="110" prop="port" />
        <el-table-column v-if="!isMobile" label="目标" min-width="200" show-overflow-tooltip>
          <template #default="{ row }">{{ row.target_url || `127.0.0.1:${row.port}${row.root_path || ''}` }}</template>
        </el-table-column>
        <el-table-column v-if="!isMobile" label="说明" min-width="160" show-overflow-tooltip prop="description" />
        <el-table-column label="外人可见" width="110">
          <template #default="{ row }">
            <el-tag size="small" :type="visType(row.visibility)">{{ visLabel(row.visibility) }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="状态" width="100">
          <template #default="{ row }"><el-tag size="small" :type="row.enabled ? 'success' : 'info'">{{ row.enabled ? '生效' : '停用' }}</el-tag></template>
        </el-table-column>
        <el-table-column label="操作" width="170" fixed="right">
          <template #default="{ row }">
            <el-button link @click="openEditor(row)">编辑</el-button>
            <el-button link :type="row.enabled ? 'warning' : 'success'" @click="toggle(row)">{{ row.enabled ? '停用' : '启用' }}</el-button>
            <el-button link type="danger" @click="remove(row.id)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>
      <el-empty v-if="!loading && !routes.length" description="还没有端口直派" />
    </el-card>

    <el-dialog v-model="visible" :title="form.id ? '编辑指派' : '新建指派'" :width="isMobile ? '94%' : '560px'" destroy-on-close>
      <el-form :model="form" label-width="110px">
        <el-form-item label="对外前缀" required><el-input v-model="form.prefix" placeholder="/demo 或 /team/app" /></el-form-item>
        <el-form-item label="本机端口" required><el-input-number v-model="form.port" :min="1" :max="65535" style="width: 100%" /></el-form-item>
        <el-form-item label="后端根路径"><el-input v-model="form.root_path" placeholder="可选，如 /api/v1" /></el-form-item>
        <el-form-item label="完整目标 URL">
          <el-input v-model="form.target_url" placeholder="可选。自指/嵌套用，如 http://127.0.0.1:8000/other" />
          <div class="dr-hint">填写后优先于「端口 + 根路径」。自指由跳数守卫保护，超过 5 跳返回 508。</div>
        </el-form-item>
        <el-form-item label="Cookie 帽子">
          <el-input v-model="form.cookie_hat" placeholder="可选，如 app__（GWh 同款：请求侧脱帽 + 响应侧加帽）" />
          <div class="dr-hint">留空则只收紧 Path、不改名；填写后必须成对启用，后端才能读到自己下的 cookie。</div>
        </el-form-item>
        <el-form-item label="丢弃外来 Cookie"><el-switch v-model="form.drop_foreign_cookies" /></el-form-item>
        <el-form-item label="自签 HTTPS"><el-switch v-model="form.tls_insecure_skip_verify" /><div class="dr-hint">后端用自签证书时开启（仅网关→后端这一段）。</div></el-form-item>
        <el-form-item label="SDK 登录回原站"><el-switch v-model="form.sdk_origin_auth" /><div class="dr-hint">第三方 OAuth 回调改走原站域名，绕过开放平台域名白名单。</div></el-form-item>
        <el-form-item label="微信官方 AppID"><el-input v-model="form.wx_appid" placeholder="可选，如 wx932d4fdaf46d5611" /><div class="dr-hint">配合上一项：shim 拦截 WxLogin 并把 appid 换成官方值。</div></el-form-item>
        <el-form-item label="外人可见">
          <el-radio-group v-model="form.visibility">
            <el-radio-button value="public">所有人</el-radio-button>
            <el-radio-button value="login">仅登录用户</el-radio-button>
            <el-radio-button value="admin">仅管理端</el-radio-button>
          </el-radio-group>
          <div class="dr-hint">控制未登录访客能否访问该代理。默认「所有人」保持旧行为；收紧后访客访问返回 401/403。</div>
        </el-form-item>

        <el-collapse class="dr-advanced">
          <el-collapse-item title="高级调参（GWh 同款）" name="advanced">
            <el-form-item label="转发超时">
              <el-input-number v-model="form.timeout" :min="1" :max="120" style="width: 100%" />
              <div class="dr-hint">网关→后端的拨号、TLS 握手与响应头超时（秒），默认 10。</div>
            </el-form-item>
            <el-form-item label="OAuth 域名修正">
              <el-input v-model="form.oauth_redirect_map" placeholder='可选，如 {"chat-dev.deepseek.com":"chat.deepseek.com"}' />
              <div class="dr-hint">JSON 对象：把第三方登录 redirect_uri 里的旧域名换成新域名，只改域名不动路径/state。</div>
            </el-form-item>
            <el-form-item label="完全透传">
              <el-switch v-model="form.passthrough" />
              <div class="dr-hint">零改写零注入，响应字节原样回浏览器（仍执行下面的删除规则）。用于反爬严格站点。</div>
            </el-form-item>
            <el-form-item label="响应删除规则">
              <el-input v-model="form.response_strip" type="textarea" :rows="2" placeholder='可选，如 {"headers":["X-WAF-UUID"],"cookies":["x-waf-"]}' />
              <div class="dr-hint">JSON：按名删响应头（headers）、按前缀删 Set-Cookie（cookies）。可用来移除 X-Frame-Options 以允许 iframe 嵌入。</div>
            </el-form-item>
            <el-form-item label="iframe 透传">
              <el-input v-model="form.iframe_bridge" type="textarea" :rows="2" placeholder='可选，如 {"origin":"https://fanqienovel.com","timeout":8000}' />
              <div class="dr-hint">JSON：用官方域名 iframe 承载页面，hostname 判定天然正确。需把官方域名 DNS/Hosts 指向本网关；被 X-Frame-Options 拒时 8 秒回退。</div>
            </el-form-item>
          </el-collapse-item>
        </el-collapse>

        <el-form-item label="说明"><el-input v-model="form.description" type="textarea" :rows="2" /></el-form-item>
        <el-form-item label="立即启用"><el-switch v-model="form.enabled" /></el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="visible = false">取消</el-button>
        <el-button type="primary" @click="save()">保存并立即生效</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, onMounted } from 'vue';
import { ElMessage, ElMessageBox } from 'element-plus';
import { useIsMobile } from '@/utils/mobile';
import { selfhostApi, type DirectRoute } from '@/api/selfhost';

const isMobile = useIsMobile();
const loading = ref(false);
const visible = ref(false);
const routes = ref<DirectRoute[]>([]);
const form = reactive<Partial<DirectRoute>>({});

const VIS_LABEL: Record<string, string> = { public: '所有人', login: '仅登录', admin: '仅管理端' };
function visLabel(v?: string) { return VIS_LABEL[v || 'public'] || '所有人'; }
function visType(v?: string) { return (v || 'public') === 'public' ? 'info' : (v === 'admin' ? 'danger' : 'warning'); }

async function load() {
  loading.value = true;
  try {
    routes.value = (await selfhostApi.adminDirectRoutes()).data.data.routes || [];
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '加载失败');
  } finally {
    loading.value = false;
  }
}
function openEditor(row?: DirectRoute) {
  Object.keys(form).forEach((k) => delete (form as any)[k]);
  Object.assign(form, row ? { ...row } : {
    prefix: '', port: 8080, root_path: '', target_url: '', cookie_hat: '',
    drop_foreign_cookies: false, tls_insecure_skip_verify: false,
    sdk_origin_auth: false, wx_appid: '', oauth_redirect_map: '', passthrough: false,
    response_strip: '', iframe_bridge: '', visibility: 'public', timeout: 10,
    description: '', enabled: true,
  });
  visible.value = true;
}
async function save() {
  try {
    await selfhostApi.adminSaveDirectRoute(form);
    visible.value = false;
    ElMessage.success('已指派并生效');
    await load();
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '保存失败');
  }
}
async function toggle(row: DirectRoute) {
  try {
    await selfhostApi.adminToggleDirectRoute(row.id, !row.enabled);
    await load();
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '操作失败');
  }
}
async function remove(id: number) {
  try {
    await ElMessageBox.confirm('删除后该路径立即失效，确定继续？', '提示', { type: 'warning' });
    await selfhostApi.adminDeleteDirectRoute(id);
    await load();
  } catch (e: any) {
    if (e !== 'cancel' && e !== 'close') ElMessage.error(e?.response?.data?.message || '删除失败');
  }
}
onMounted(load);
</script>

<style scoped>
.dr-wrap { padding: 16px; }
.dr-head { display: flex; justify-content: space-between; align-items: center; gap: 16px; }
.dr-title { font-size: 18px; font-weight: 700; }
.dr-sub { font-size: 12px; color: var(--el-text-color-secondary); }
.dr-notice { margin-bottom: 12px; }
.dr-hint { font-size: 12px; color: var(--el-text-color-secondary); line-height: 1.5; }
.dr-advanced { width: 100%; margin: 4px 0; }
.dr-advanced :deep(.el-collapse-item__header) { font-size: 13px; color: var(--el-color-primary); }
@media (max-width: 767px) {
  .dr-wrap { padding: 8px; }
  .dr-head { flex-direction: column; align-items: stretch; gap: 10px; }
  .dr-head .el-button { width: 100%; }
}
</style>
