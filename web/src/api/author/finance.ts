import api from '@/api/index';

export interface EarningsRecord {
  id: number;
  user_id: number;
  novel_id?: number | null;
  amount: number;
  type: string;
  created_at: string;
}

export interface WithdrawalRequest {
  id: number;
  user_id: number;
  amount: number;
  method: string;
  account: string;
  status: 'pending' | 'approved' | 'paid' | 'rejected';
  created_at: string;
}

export interface EarningsSummary {
  total_earnings: number;
  held_amount: number;
  available: number;
  records: EarningsRecord[];
  withdrawals: WithdrawalRequest[];
}

/** 作者收益与提现、VIP 作者申请（与代币两套账目） */
export const authorFinanceApi = {
  getEarnings() {
    return api.get<{ code: number; data: EarningsSummary }>('/author/earnings');
  },
  requestWithdraw(data: { amount: number; method: string; account: string }) {
    return api.post('/author/withdraw', data);
  },
  applyVip(reason: string) {
    return api.post('/author/apply-vip', { reason });
  },
  myVipApplication() {
    return api.get<{ code: number; data: { status: string; vip_enabled: boolean; application: any } }>('/author/vip-application');
  },
};
