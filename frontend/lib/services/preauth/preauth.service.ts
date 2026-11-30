import { BaseService } from '../core/base.service';
import type {
  ConfirmPreAuthRequest,
  GetPreAuthDetailResponse,
  ListPreAuthRequest,
  ListPreAuthResponse,
  PreAuthOrder,
} from './types';

/**
 * 预授权服务
 * 处理用户端预授权详情查询、确认冻结余额及预授权记录列表
 */
export class PreAuthService extends BaseService {
  protected static readonly basePath = '/api/v1/preauth';

  static async getDetail(params: { token?: string; preauth_no?: string }): Promise<GetPreAuthDetailResponse> {
    return this.get<GetPreAuthDetailResponse>('/order', params);
  }

  static async confirm(request: ConfirmPreAuthRequest): Promise<PreAuthOrder> {
    return this.post<PreAuthOrder>('/confirm', request);
  }

  static async list(request: ListPreAuthRequest = {}): Promise<ListPreAuthResponse> {
    return this.post<ListPreAuthResponse>('/list', {
      role: request.role ?? 'all',
      status: request.status ?? '',
      page: request.page ?? 1,
      page_size: request.page_size ?? 10,
    });
  }
}
