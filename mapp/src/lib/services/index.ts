import type { JsonValue } from "@discourse-mini-app/sdk";
import { creditRequest } from "./client";
import type { DailyStatsResponse, TopCustomersResponse } from "./dashboard/types";
import type { TransactionListResponse, TransactionQueryParams } from "./transaction/types";
import type { CloseDisputeRequest, ListDisputesRequest, ListDisputesResponse, RefundReviewRequest } from "./dispute/types";
import type { PublicConfigResponse } from "./config/types";

export type * from "./dashboard/types";
export type * from "./transaction/types";
export type * from "./dispute/types";
export type * from "./config/types";
export type * from "./merchant/types";

export const DashboardService = {
  getDailyStats: (days: number) => creditRequest<DailyStatsResponse>("dailyStats", { query: { days: String(days) } }),
  getTopCustomers: (days: number, limit: number) =>
    creditRequest<TopCustomersResponse>("topCustomers", { query: { days: String(days), limit: String(limit) } }),
};

export const TransactionService = {
  getTransactions: (params: TransactionQueryParams) =>
    creditRequest<TransactionListResponse>("transactions", { json: { ...params } as JsonValue }),
};

export const DisputeService = {
  listDisputes: (params: ListDisputesRequest) =>
    creditRequest<ListDisputesResponse>("disputes", { json: { ...params } }),
  listMerchantDisputes: (params: ListDisputesRequest) =>
    creditRequest<ListDisputesResponse>("merchantDisputes", { json: { ...params } }),
  refundReview: (params: RefundReviewRequest) => creditRequest("refundReview", { json: { ...params } }),
  closeDispute: (params: CloseDisputeRequest) => creditRequest("closeDispute", { json: { ...params } }),
};

export const ConfigService = {
  getPublicConfig: () => creditRequest<PublicConfigResponse>("publicConfig"),
};

export default { transaction: TransactionService };
