<template>
  <nav class="navbar">
    <div class="navbar-inner">
      <!-- 移动端汉堡菜单按钮 -->
      <button class="mobile-menu-btn" @click="mobileMenuOpen = true" aria-label="打开菜单">
        <el-icon :size="22"><Menu /></el-icon>
      </button>

      <!-- Logo -->
      <div class="navbar-brand" @click="$router.push('/')">
        <span class="brand-text">{{ siteName }}</span>
      </div>

      <!-- ===== 主导航（高频入口）=====
           低频入口收进「更多」：导航项曾多达 13+，把整条导航撑出容器宽度，
           而 overflow 又加在整个 navbar-inner 上 → 右侧头像/用户菜单被推出视野（"看不到用户"）。
           现在：高频左对齐，「更多」收纳低频，右侧用户区 flex-shrink:0 永不参与滚动。 -->
      <div class="nav-main">
        <!-- 主导航模块（超级管理员可在后台调配到「更多」） -->
        <template v-for="m in mainModules" :key="m.key">
          <!-- 分类下拉（特殊模块：下拉展示全部分类） -->
          <el-dropdown v-if="m.key === 'category'" class="category-dropdown" trigger="click">
            <span class="category-trigger">
              分类 <el-icon><ArrowDown /></el-icon>
            </span>
            <template #dropdown>
              <el-dropdown-menu>
                <el-dropdown-item
                  v-for="cat in categories"
                  :key="cat"
                  @click="$router.push(`/category/${encodeURIComponent(cat)}`)"
                >
                  {{ cat }}
                </el-dropdown-item>
              </el-dropdown-menu>
            </template>
          </el-dropdown>
          <router-link
            v-else
            :to="m.path"
            class="nav-link desktop-only"
            :class="{ 'nav-link-ai': m.key === 'ai' }"
          >{{ m.key === 'ai' ? '✨ ' : '' }}{{ m.label }}</router-link>
        </template>

        <!-- 更多：扩展/自定义/书架/直播/签到/互联/站长自定义菜单 -->
        <el-dropdown class="desktop-only nav-more" trigger="click" popper-class="nav-more-popper">
          <span class="nav-link nav-more-trigger">
            更多 <el-icon class="nav-more-arrow"><ArrowDown /></el-icon>
            <span v-if="liveStatus === 'live'" class="live-dot" />
          </span>
          <template #dropdown>
            <el-dropdown-menu>
              <!-- 超级管理员配置到「更多」的模块 -->
              <el-dropdown-item
                v-for="m in moreModules"
                :key="'mm-' + m.key"
                @click="goModule(m)"
              >
                <el-icon class="nav-mi"><component :is="navIcon(m.icon)" /></el-icon> {{ m.label }}
              </el-dropdown-item>

              <el-dropdown-item @click="$router.push('/discover')">
                <span class="nav-emoji">✨</span> 发现（图文/视频/音乐）
              </el-dropdown-item>
              <el-dropdown-item @click="$router.push('/selfhost/plaza')">
                <span class="nav-emoji">🖥️</span> 自托管广场
              </el-dropdown-item>
              <el-dropdown-item v-if="authStore.isLoggedIn" @click="$router.push('/selfhost/projects')">
                <span class="nav-emoji">📦</span> 我的自托管项目
              </el-dropdown-item>
              <el-dropdown-item v-if="authStore.isLoggedIn" @click="$router.push('/membership')">
                <span class="nav-emoji">💎</span> 会员套餐
              </el-dropdown-item>
              <el-dropdown-item v-if="authStore.isLoggedIn" @click="$router.push('/membership?redeem=1')">
                <span class="nav-emoji">🎫</span> VIP 卡密兑换
              </el-dropdown-item>
              <el-dropdown-item v-if="authStore.isLoggedIn" @click="$router.push('/bookshelf')">
                <span class="nav-emoji">📚</span> 书架
              </el-dropdown-item>
              <el-dropdown-item v-if="authStore.isLoggedIn" @click="$router.push('/frames')">
                <span class="nav-emoji">🎨</span> UI 模板管理
              </el-dropdown-item>
              <el-dropdown-item v-if="authStore.isLoggedIn" @click="$router.push('/wasm')">
                <span class="nav-emoji">⚙️</span> WASM 说明
              </el-dropdown-item>

              <el-dropdown-item v-if="liveEnabled" divided @click="$router.push('/live')">
                <span class="nav-emoji">📺</span> 直播
              </el-dropdown-item>
              <el-dropdown-item
                v-if="authStore.isLoggedIn && checkinEnabled"
                :disabled="checkinLoading"
                @click="doCheckin"
              >
                <span class="nav-emoji">📅</span> {{ checkinDone ? '今日已签到' : '每日签到' }}
              </el-dropdown-item>

              <el-dropdown-item
                v-for="site in federatedSites"
                :key="`fed-${site.id}`"
                divided
                @click="openFederated(site)"
              >
                <span class="nav-emoji">🌐</span> {{ site.name }}
              </el-dropdown-item>

              <el-dropdown-item v-if="federatedIndependentEnabled" divided @click="$router.push('/federation')">
                <span class="nav-emoji">🤝</span> 联邦互联页
              </el-dropdown-item>

              <!-- 站长自定义菜单（扁平化避免三级嵌套；带子项的先用标题行分隔） -->
              <template v-for="m in dynamicMenus" :key="`dm-${m.id}`">
                <template v-if="m.children && m.children.length">
                  <el-dropdown-item divided disabled>
                    <span class="nav-emoji">{{ m.icon }}</span>{{ m.title }}
                  </el-dropdown-item>
                  <el-dropdown-item v-for="c in m.children" :key="`dm-${m.id}-${c.id}`" @click="goMenu(c)">
                    <span class="nav-emoji">{{ c.icon }}</span>{{ c.title }}
                  </el-dropdown-item>
                </template>
                <el-dropdown-item v-else divided @click="goMenu(m)">
                  <span class="nav-emoji">{{ m.icon }}</span>{{ m.title }}
                  <span v-if="m.badge" class="nav-badge">{{ m.badge }}</span>
                </el-dropdown-item>
              </template>
            </el-dropdown-menu>
          </template>
        </el-dropdown>
      </div>

      <!-- 搜索框 -->
      <div class="search-box">
        <el-input
          v-model="searchText"
          placeholder="搜索作品..."
          size="small"
          clearable
          @keyup.enter="handleSearch"
        >
          <template #prefix>
            <el-icon><Search /></el-icon>
          </template>
        </el-input>
      </div>

      <!-- 右侧 -->
      <div class="navbar-right">
        <!-- 主题切换按钮 -->
        <el-button
          circle
          size="small"
          class="theme-toggle-btn"
          @click="themeStore.toggle()"
          :title="themeStore.isDark ? '切换到白天模式' : '切换到黑夜模式'"
        >
          <span class="theme-icon">{{ themeStore.isDark ? '🌙' : '☀️' }}</span>
        </el-button>

        <template v-if="authStore.isLoggedIn">
          <!-- 消息中心（新消息提醒：红点/红圈数字） -->
          <router-link to="/messages" class="nav-link msg-link" title="消息中心">
            <el-icon><Bell /></el-icon>
            <span class="msg-badge" v-if="unreadCount > 0">{{ unreadCount > 99 ? '99+' : unreadCount }}</span>
          </router-link>

          <!-- 创作入口（移动端隐藏，收入抽屉） -->
          <el-dropdown class="desktop-only" trigger="click">
            <span class="nav-link nav-link-create">
              <el-icon><EditPen /></el-icon> 创作
            </span>
            <template #dropdown>
              <el-dropdown-menu>
                <el-dropdown-item @click="$router.push('/author/editor')">
                  <el-icon><Plus /></el-icon> 发布作品
                </el-dropdown-item>
                <el-dropdown-item @click="$router.push('/feed/compose')">
                  <span class="nav-emoji">✨</span> 发布动态（图文 / 视频 / 音乐）
                </el-dropdown-item>
                <el-dropdown-item @click="$router.push('/author')">
                  <el-icon><HomeFilled /></el-icon> 作者工作台
                </el-dropdown-item>
              </el-dropdown-menu>
            </template>
          </el-dropdown>

          <!-- popper-class 便于测试与样式定位（下拉已瘦身为 5 项，服务入口在个人中心） -->
          <el-dropdown trigger="click" popper-class="user-menu-popper">
            <span class="user-info">
              <el-avatar :size="32" :src="authStore.user?.avatar_url">
                {{ authStore.user?.nickname?.[0] || authStore.user?.username?.[0] || 'U' }}
              </el-avatar>
              <span class="user-name desktop-only">{{ authStore.user?.nickname || authStore.user?.username }}</span>
            </span>
            <template #dropdown>
              <el-dropdown-menu>
                <!-- 下拉只留「去哪」的顶层入口；更换头像/钱包/API Key/私信/黑名单/特别关注/
                     举报/模板设置/文档/账号设置等全部收进个人中心（/me），避免菜单越挂越长 -->
                <el-dropdown-item @click="$router.push('/me')">
                  <el-icon><User /></el-icon> 个人中心
                </el-dropdown-item>
                <el-dropdown-item @click="$router.push(`/author/${authStore.user?.id}`)">
                  <el-icon><HomeFilled /></el-icon> 我的主页
                </el-dropdown-item>
                <el-dropdown-item v-if="authStore.isAdminElevated" divided @click="$router.push('/admin')">
                  <el-icon><Setting /></el-icon> {{ adminPanelLabel }}
                </el-dropdown-item>
                <el-dropdown-item
                  v-if="authStore.isAdminElevated || authStore.user?.role === 'police'"
                  :divided="!authStore.isAdminElevated"
                  @click="$router.push('/police')"
                >
                  <el-icon><Stamp /></el-icon> 警方取管台
                </el-dropdown-item>
                <el-dropdown-item divided @click="authStore.logout()">退出登录</el-dropdown-item>
              </el-dropdown-menu>
            </template>
          </el-dropdown>
        </template>
        <template v-else>
          <el-button size="small" text @click="$router.push('/login')">登录</el-button>
          <el-button size="small" type="primary" @click="$router.push('/register')">注册</el-button>
        </template>
      </div>
    </div>
  </nav>

  <!-- ====== 移动端导航抽屉 ====== -->  <MobileNavDrawer
    v-model:visible="mobileMenuOpen"
    v-model:search-text="searchText"
    :categories="categories"
    :dynamic-menus="dynamicMenus"
    :federated-sites="federatedSites"
    :federated-independent-enabled="federatedIndependentEnabled"
    :live-enabled="liveEnabled"
    :checkin-enabled="checkinEnabled"
    :checkin-done="checkinDone"
    :checkin-loading="checkinLoading"
    :unread-count="unreadCount"
    :admin-panel-label="adminPanelLabel"
    @search="handleSearch"
    @go-menu="goMenu"
    @federated="mnavFederated"
    @logout="authStore.logout()"
    @checkin="doCheckin"
  />
</template>

<script setup lang="ts">
import { ref, computed, onMounted, onUnmounted, watch } from 'vue';
import { storeToRefs } from 'pinia';
import { useRouter, useRoute } from 'vue-router';
import { useAuthStore } from '@/stores/auth';
import { useThemeStore } from '@/stores/theme';
import { useAppStore } from '@/stores/app';
import { notificationApi } from '@/api/social/notification';
import api from '@/api/index';
import { opsApi, type NavMenuItem } from '@/api/admin/ops';
import { appPrefix } from '@/utils/prefix';
import { ElMessage } from 'element-plus';
import { Setting, Document, Bell, Menu, HomeFilled, ChatDotRound, Plus, Notebook, User, SwitchButton, Stamp, MagicStick, ArrowDown, Search, EditPen, Reading, UserFilled, Avatar } from '@element-plus/icons-vue';

import MobileNavDrawer from './parts/MobileNavDrawer.vue';
import { useNavExtras } from './parts/useNavExtras';
const router = useRouter();
const route = useRoute();
const authStore = useAuthStore();
const themeStore = useThemeStore();
const appStore = useAppStore();
const { categories, siteName, federatedSites, federationModes, navModules, disabledFeatures, unreadCount } = storeToRefs(appStore);
const federatedIndependentEnabled = computed(() => !!federationModes.value.independent_enabled);

// ====== 导航模块布局（超级管理员可配：主导航 / 更多） ======
const NAV_ICON_MAP: Record<string, any> = {
  HomeFilled, Reading, Menu, ChatDotRound, UserFilled, Avatar, Document, MagicStick,
};
function navIcon(name: string) {
  return NAV_ICON_MAP[name] || Menu;
}
// 导航模块 → 功能开关键（关闭后入口跟随隐藏；后端门禁才是最终拦截）
const NAV_FEATURE_MAP: Record<string, string> = {
  novels: 'novels', category: 'novels', forums: 'forums',
  groups: 'groups', subculture: 'subculture', blogs: 'blogs', ai: 'ai',
};
function moduleEnabled(m: any): boolean {
  const key = NAV_FEATURE_MAP[m?.key];
  return !key || !disabledFeatures.value.includes(key);
}
const mainModules = computed(() =>
  (navModules.value || []).filter((m: any) => m.location === 'main' && m.visible !== false && moduleEnabled(m)),
);
const moreModules = computed(() =>
  (navModules.value || []).filter((m: any) => m.location === 'more' && m.visible !== false && moduleEnabled(m)),
);
function goModule(m: any) {
  if (m.key === 'category') {
    const first = categories.value[0];
    router.push(first ? `/category/${encodeURIComponent(first)}` : '/forums');
    return;
  }
  if (m.path) router.push(m.path);
}

// 管理面板入口名称：超级管理员 → 超级管理员面板；普通管理员 → 管理员面板
const adminPanelLabel = computed(() => (authStore.isSuperAdmin ? '超级管理员面板' : '管理员面板'));
const searchText = ref('');
const mobileMenuOpen = ref(false);

// ====== 移动端导航抽屉 ======
async function refreshUnread() {
  if (!authStore.isLoggedIn) { appStore.unreadCount = 0; return; }
  try {
    const res = await notificationApi.unreadCount();
    if (res.data.code === 0) {
      appStore.unreadCount = Number(res.data.data?.count) || 0;
    }
  } catch { /* 忽略，保持旧值 */ }
}

// 登录态变化时启停轮询
// 注：首屏不必再单独拉未读数 —— 它由应用级 bootstrap 的聚合 batch 一并带回。
// 仅在会话中真实发生"登录切换"（挂载 3 秒之后）才立即刷新，避免首屏多一次直连请求。
const navMountedAt = Date.now();
watch(
  () => authStore.isLoggedIn,
  (v) => {
    if (v) {
      if (Date.now() - navMountedAt > 3000) refreshUnread();
      if (!notifyTimer) notifyTimer = setInterval(refreshUnread, 30000);
    } else if (notifyTimer) {
      clearInterval(notifyTimer);
      notifyTimer = null;
      unreadCount.value = 0;
    }
  },
  { immediate: true }
);

// 消息中心标记已读后立即同步徽标（nvs:unread 事件）
function onUnreadEvent(e: Event) {
  const detail = (e as CustomEvent).detail;
  if (typeof detail === 'number') unreadCount.value = detail;
}

const isAuthor = computed(() => {
  const role = authStore.user?.role;
  return role === 'author' || role === 'vip_author' || role === 'admin';
});

// 头像上传已迁到「个人中心 → 装扮 → 资料卡」（下拉菜单不再挂 14 个入口）
function handleSearch() {
  const q = searchText.value.trim();
  if (q) {
    // 如果当前在首页，用 replace 避免多余历史记录；其他页面用 push
    const nav = route.path === '/' ? router.replace : router.push;
    nav({ path: '/', query: { search: q } });
  } else {
    // 空搜索：清除搜索参数
    if (route.path === '/') {
      router.replace({ path: '/', query: {} });
    }
  }
}

// 同步 URL 中的搜索参数到搜索框（例如从搜索结果页"清除搜索"后同步清空）
watch(
  () => route.query.search,
  (val) => {
    if (!val) {
      searchText.value = '';
    } else if (typeof val === 'string') {
      searchText.value = val;
    }
  },
  { immediate: true }
);

function openFederated(site: any) {
  // 通过本地代理路径访问外部站点内容: /{site-id}/...
  // 🔀 前缀挂载时需带 /go-nvs，否则代理规则不命中
  window.open(`${appPrefix}/${site.id}`, '_blank');
}
const {
  dynamicMenus, isExternal, goMenu, loadMenus,
  liveEnabled, liveStatus, loadLive,
  checkinEnabled, checkinDone, checkinLoading, loadCheckin, doCheckin,
} = useNavExtras();

function mnavFederated() {
  if (federatedSites.value.length > 0) openFederated(federatedSites.value[0]);
}

onMounted(() => {
  appStore.bootstrap(); // 幂等：与 App.vue 重复调用只会发一次 /api/batch
  window.addEventListener('nvs:unread', onUnreadEvent);
  loadMenus();
  loadLive();
  if (authStore.isLoggedIn) loadCheckin();
});

onUnmounted(() => {
  if (notifyTimer) {
    clearInterval(notifyTimer);
    notifyTimer = null;
  }
  window.removeEventListener('nvs:unread', onUnreadEvent);
});</script>

<style scoped src="./parts/navbar.css"></style>
