import api from '@/api/index';

// 站长功能开关（公开只读）：前端据此隐藏已关闭功能入口；
// 真正的拦截在后端 FeatureGate 中间件，绕过前端直接改 URL / 裸调 API 同样 403。
export interface FeatureToggleState {
  disabled: string[];
}

export function getDisabledFeatures() {
  return api.get<{ code: number; data: FeatureToggleState }>('/feature-toggles');
}
