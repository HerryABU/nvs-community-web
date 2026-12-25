import { h } from 'vue';
import { ElMessageBox } from 'element-plus';
import type { Router } from 'vue-router';
import type { LoginAnomaly } from '@/api/auth/security';

/**
 * 登录成功后的异常环境提醒（不阻断登录）。
 * 使用 VNode 渲染纯文本，避免 dangerouslyUseHTMLString 带来的注入风险。
 */
export async function showLoginAnomaly(anomaly: LoginAnomaly | null | undefined, router: Router) {
  if (!anomaly?.risky) return;
  const title = anomaly.level === 'anomaly' ? '检测到异常登录' : '新登录环境提醒';
  const reasons = anomaly.reasons?.length ? anomaly.reasons.join('\n• ') : anomaly.summary;
  const text = `本次登录环境与历史记录不同：\n• ${reasons}\n\n如非本人操作，请立即修改密码并退出所有设备。`;
  try {
    await ElMessageBox.confirm(
      h('div', { style: 'white-space: pre-line; line-height: 1.7;' }, text),
      title,
      {
        confirmButtonText: '查看登录记录',
        cancelButtonText: '知道了',
        type: 'warning',
        distinguishCancelAndClose: true,
      }
    );
    router.push('/me/security');
  } catch {
    /* 关闭提醒不阻断登录 */
  }
}
