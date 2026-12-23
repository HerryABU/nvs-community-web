<template>
  <el-drawer
    v-model="drawerVisible"
    direction="rtl"
    size="min(78vw, 360px)"
    :with-header="false"
    class="mobile-nav-drawer"
  >
    <div class="mnav">
      <!-- 搜索 -->
      <div class="mnav-search">
        <el-input
          v-model="searchModel"
          placeholder="搜索作品、作者、博客..."
          clearable
          size="large"
          @keyup.enter="emit('search')"
        >
          <template #prefix>
            <el-icon><Search /></el-icon>
          </template>
        </el-input>
      </div>

      <!-- 浏览（与桌面导航对齐：桌面收进「更多」的入口，移动端必须在这里补齐） -->
      <div class="mnav-group-title">浏览</div>
      <div class="mnav-item" @click="mnavGo('/')"><el-icon><HomeFilled /></el-icon> 首页</div>
      <div class="mnav-item" @click="mnavGo('/novels')"><span class="mnav-emoji">📖</span> 小说</div>
      <div class="mnav-item" @click="mnavGo('/forums')"><el-icon><ChatDotRound /></el-icon> 论坛</div>
      <div class="mnav-item" @click="mnavGo('/groups')"><span class="mnav-emoji">👥</span> 群组</div>
      <div class="mnav-item" @click="mnavGo('/subculture')"><span class="mnav-emoji">🎭</span> 亚文化创作区</div>
      <div class="mnav-item" @click="mnavGo('/blogs')"><el-icon><Document /></el-icon> 博客</div>
      <div class="mnav-item" @click="mnavGo('/discover')"><span class="mnav-emoji">✨</span> 发现（图文/视频/音乐）</div>
      <div class="mnav-item" @click="mnavGo('/selfhost/plaza')"><span class="mnav-emoji">🖥️</span> 自托管广场</div>
      <div v-if="authStore.isLoggedIn" class="mnav-item" @click="mnavGo('/selfhost/projects')"><span class="mnav-emoji">📦</span> 我的自托管项目</div>
      <div class="mnav-item" v-if="liveEnabled" @click="mnavGo('/live')"><span class="mnav-emoji">📺</span> 直播</div>
      <div class="mnav-item" v-if="federatedSites.length" @click="emit('federated')"><span class="mnav-emoji">🌐</span> 互联站点</div>
      <div class="mnav-item" v-if="federatedIndependentEnabled" @click="mnavGo('/federation')"><span class="mnav-emoji">🤝</span> 联邦互联页</div>

      <!-- 站长自定义菜单（外链交给 goMenu，抽屉里不能直接 router.push） -->
      <template v-for="m in dynamicMenus" :key="`mnav-${m.id}`">
        <div v-if="!m.children || !m.children.length" class="mnav-item" @click="emit('go-menu', m)">
          <span class="mnav-emoji">{{ m.icon }}</span> {{ m.title }}
          <span v-if="m.badge" class="mnav-badge">{{ m.badge }}</span>
        </div>
        <template v-else>
          <div class="mnav-group-title">{{ m.title }}</div>
          <div v-for="c in m.children" :key="`mnav-${m.id}-${c.id}`" class="mnav-item" @click="emit('go-menu', c)">
            <span class="mnav-emoji">{{ c.icon }}</span> {{ c.title }}
          </div>
        </template>
      </template>

      <!-- 分类 -->
      <div class="mnav-group-title">分类</div>
      <div class="mnav-cats">
        <div v-for="cat in categories" :key="cat" class="mnav-cat" @click="mnavGo(`/category/${encodeURIComponent(cat)}`)">
          {{ cat }}
        </div>
      </div>

      <template v-if="authStore.isLoggedIn">
        <div class="mnav-group-title">我的</div>
        <div class="mnav-item" @click="mnavGo('/bookshelf')"><span class="mnav-emoji">📚</span> 书架</div>
        <div class="mnav-item" @click="mnavGo('/messages')"><el-icon><Bell /></el-icon> 消息中心
          <span v-if="unreadCount > 0" class="mnav-badge">{{ unreadCount > 99 ? '99+' : unreadCount }}</span>
        </div>
        <div class="mnav-item" @click="mnavGo('/author/editor')"><el-icon><Plus /></el-icon> 发布作品</div>
        <div class="mnav-item" @click="mnavGo('/feed/compose')"><span class="mnav-emoji">✨</span> 发布动态</div>
        <div class="mnav-item" @click="mnavGo('/author')"><el-icon><HomeFilled /></el-icon> 作者工作台</div>
        <div class="mnav-item" @click="mnavGo('/ai')"><el-icon><MagicStick /></el-icon> AI 工作台</div>
        <div class="mnav-item" @click="mnavGo('/reading')"><el-icon><Notebook /></el-icon> 阅读笔记</div>
        <div v-if="checkinEnabled" class="mnav-item" @click="emit('checkin')">
          <span class="mnav-emoji">📅</span> {{ checkinDone ? '今日已签到' : '每日签到' }}
        </div>

        <div class="mnav-group-title">账号</div>
        <div class="mnav-item" @click="mnavGo('/me')"><el-icon><User /></el-icon> 个人中心</div>
        <div class="mnav-item" @click="mnavGo(`/author/${authStore.user?.id}`)"><el-icon><HomeFilled /></el-icon> 我的主页</div>
        <div class="mnav-item" v-if="authStore.isAdminElevated" @click="mnavGo('/admin')"><el-icon><Setting /></el-icon> {{ adminPanelLabel }}</div>
        <div class="mnav-item" v-if="authStore.isAdminElevated || authStore.user?.role === 'police'" @click="mnavGo('/police')"><el-icon><Stamp /></el-icon> 警方取管台</div>
        <div class="mnav-item mnav-logout" @click="emit('logout')"><el-icon><SwitchButton /></el-icon> 退出登录</div>
      </template>
      <template v-else>
        <div class="mnav-group-title">账号</div>
        <div class="mnav-auth-row">
          <el-button type="primary" size="large" style="flex:1" @click="mnavGo('/login')">登录</el-button>
          <el-button size="large" style="flex:1" @click="mnavGo('/register')">注册</el-button>
        </div>
      </template>
    </div>
  </el-drawer>
</template>

<script setup lang="ts">
import { computed } from 'vue';
import { useRouter } from 'vue-router';
import { useAuthStore } from '@/stores/auth';
import { Setting, Document, Bell, HomeFilled, ChatDotRound, Plus, Notebook, User, SwitchButton, Stamp, MagicStick, Search, EditPen, Reading, UserFilled, Avatar } from '@element-plus/icons-vue';
import type { NavMenuItem } from '@/api/admin/ops';

const props = defineProps<{
  visible: boolean;
  searchText: string;
  categories: string[];
  dynamicMenus: NavMenuItem[];
  federatedSites: any[];
  federatedIndependentEnabled: boolean;
  liveEnabled: boolean;
  checkinEnabled: boolean;
  checkinDone: boolean;
  checkinLoading: boolean;
  unreadCount: number;
  adminPanelLabel: string;
}>();
const emit = defineEmits<{
  'update:visible': [v: boolean];
  'update:searchText': [v: string];
  search: [];
  'go-menu': [m: NavMenuItem];
  federated: [];
  logout: [];
  checkin: [];
}>();
const router = useRouter();
const authStore = useAuthStore();
const drawerVisible = computed({
  get: () => props.visible,
  set: (v: boolean) => emit('update:visible', v),
});
const searchModel = computed({
  get: () => props.searchText,
  set: (v: string) => emit('update:searchText', v),
});
function mnavGo(path: string) {
  drawerVisible.value = false;
  router.push(path);
}
</script>

<style scoped src="./navbar.css"></style>
