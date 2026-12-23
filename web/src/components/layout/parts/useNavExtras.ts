import { ref } from 'vue';
import { useRouter } from 'vue-router';
import { ElMessage } from 'element-plus';
import { opsApi, type NavMenuItem } from '@/api/admin/ops';
import api from '@/api/index';

/** 站长自定义菜单、直播入口、每日签到：加载与操作自管。 */
export function useNavExtras() {
  const router = useRouter();

// ===== 站长自定义菜单（gap-audit #20）=====
const dynamicMenus = ref<NavMenuItem[]>([]);

function isExternal(u: string) {
  return /^https?:\/\//i.test(u || '');
}
function goMenu(m: NavMenuItem) {
  if (isExternal(m.url)) {
    window.open(m.url, '_blank', 'noopener,noreferrer');
  } else {
    router.push(m.url);
  }
}
async function loadMenus() {
  try {
    const res = await opsApi.navMenus();
    dynamicMenus.value = res.data.data?.items || [];
  } catch { /* 菜单不可用不影响导航主体 */ }
}

// ===== 直播入口（gap-audit #23）=====
const liveEnabled = ref(false);
const liveStatus = ref('');
async function loadLive() {
  try {
    const res = await api.get('/live');
    liveEnabled.value = !!res.data?.data?.enabled;
    liveStatus.value = res.data?.data?.status || '';
  } catch { /* 未开启或接口不可用，静默 */ }
}

// ===== 每日签到（gap-audit #23）=====
const checkinEnabled = ref(false);
const checkinDone = ref(false);
const checkinLoading = ref(false);
async function loadCheckin() {
  try {
    const res = await opsApi.checkInStatus();
    checkinEnabled.value = !!res.data.data?.enabled;
    checkinDone.value = !!res.data.data?.checked;
  } catch { /* 未开启或未登录，静默 */ }
}
async function doCheckin() {
  if (checkinDone.value) {
    ElMessage.info('今天已经签到过了');
    return;
  }
  checkinLoading.value = true;
  try {
    const res: any = await opsApi.checkIn();
    const d = res.data.data;
    if (d?.already) {
      ElMessage.info('今天已经签到过了');
    } else {
      ElMessage.success(`签到成功：+${d?.reward ?? 0}（连签 ${d?.streak ?? 1} 天）`);
    }
    checkinDone.value = true;
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '签到失败');
  } finally {
    checkinLoading.value = false;
  }
}
  return {
    dynamicMenus, isExternal, goMenu, loadMenus,
    liveEnabled, liveStatus, loadLive,
    checkinEnabled, checkinDone, checkinLoading, loadCheckin, doCheckin,
  };
}
