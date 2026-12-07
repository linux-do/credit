export interface GetMerchantOrderResponse {
  /** 订单信息 */
  order: {
    /** 订单ID */
    id: string;
    /** 订单号 */
    order_no: string;
    /** 订单名称 */
    order_name: string;
    /** 付款方账户 */
    payer_username: string;
    /** 收款方账户 */
    payee_username: string;
    /** 交易金额 */
    amount: string;
    /** 订单状态 */
    status: string;
    /** 订单类型 */
    type: string;
    /** 支付类型 */
    payment_type: string;
    /** 备注 */
    remark: string;
    /** 客户端ID */
    client_id: string;
    /** 同步跳转URL */
    return_url: string;
    /** 异步通知URL */
    notify_url: string;
    /** 交易时间 */
    trade_time: string | null;
    /** 创建时间 */
    created_at: string;
    /** 更新时间 */
    updated_at: string;
  };
  fee_rate: string;
  /** 商户信息 */
  merchant: {
    /** 应用名称 */
    app_name: string;
    /** 跳转URI */
    redirect_uri: string;
  };
}

