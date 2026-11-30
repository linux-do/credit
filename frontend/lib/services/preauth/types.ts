/**
 * 预授权状态
 */
export type PreAuthStatus =
  | 'pending'
  | 'frozen'
  | 'captured'
  | 'released'
  | 'expired'
  | 'cancelled';

/**
 * 预授权冻结单
 */
export interface PreAuthOrder {
  id: string;
  preauth_no: string;
  order_name: string;
  merchant_order_no?: string | null;
  client_id: string;
  payer_user_id: string;
  payee_user_id: string;
  payer_username?: string;
  payee_username?: string;
  frozen_amount: string;
  captured_amount: string;
  released_amount: string;
  freeze_minutes: number;
  status: PreAuthStatus;
  order_id?: string | null;
  remark: string;
  notify_url?: string;
  redirect_uri?: string;
  is_test_mode: boolean;
  confirm_expires_at: string;
  frozen_at?: string | null;
  freeze_expires_at?: string | null;
  captured_at?: string | null;
  released_at?: string | null;
  created_at: string;
  updated_at: string;
}

/**
 * 预授权商户信息
 */
export interface PreAuthMerchantInfo {
  app_name: string;
  redirect_uri: string;
}

/**
 * 收银台获取预授权详情响应
 */
export interface GetPreAuthDetailResponse {
  preauth: PreAuthOrder;
  merchant: PreAuthMerchantInfo;
}

/**
 * 用户确认预授权冻结请求
 */
export interface ConfirmPreAuthRequest {
  token?: string;
  preauth_no?: string;
  pay_key: string;
}

/**
 * 预授权列表查询请求
 */
export interface ListPreAuthRequest {
  role?: 'payer' | 'payee' | 'all';
  status?: PreAuthStatus | '';
  page?: number;
  page_size?: number;
}

/**
 * 预授权列表响应
 */
export interface ListPreAuthResponse {
  total: number;
  page: number;
  page_size: number;
  items: PreAuthOrder[];
}
