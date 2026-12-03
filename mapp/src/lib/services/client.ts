import type { JsonValue, MiniAppSDK } from "@discourse-mini-app/sdk";
import manifest from "../../../manifest.json";
import { showRiskWarningToast } from "@/components/common/risk/risk-warning-toast";
import type { RiskInfo } from "@/components/common/risk/risk-info-box";

type Endpoint = keyof typeof manifest.endpoints;
type Query = Record<string, string>;
type Envelope<T> = { data: T; error_msg?: string; error_code?: string };

export class CreditRequestError extends Error {
  constructor(message: string, readonly status: number) {
    super(message);
  }
}

let session: { sdk: MiniAppSDK; username: string } | null = null;

export function setPlatformSession(sdk: MiniAppSDK | null, username = "") {
  session = sdk ? { sdk, username } : null;
}

const webPaths: Partial<Record<Endpoint, string>> = {
  userInfo: "/api/v1/oauth/user-info",
  paymentOrder: "/api/v1/merchant/payment/order",
  payOrder: "/api/v1/merchant/payment",
};

function parseRiskInfo(body: Envelope<unknown>, headers: Headers): RiskInfo | undefined {
  const level = headers.get("X-Credit-Risk-Level");
  if (!level) {
    const data = body?.data;
    if (data && typeof data === "object" && "risk_level" in data && typeof data.risk_level === "string" &&
      "risk_labels" in data && Array.isArray(data.risk_labels) && "risks" in data && Array.isArray(data.risks)) {
      return data as RiskInfo;
    }
    return;
  }

  function decode<T>(name: string): T[] {
    try {
      const encoded = headers.get(name);
      if (!encoded) return [];
      const bytes = Uint8Array.from(atob(encoded), char => char.charCodeAt(0));
      const value = JSON.parse(new TextDecoder().decode(bytes));
      return Array.isArray(value) ? value : [];
    } catch {
      return [];
    }
  }

  return {
    risk_level: level,
    risk_labels: decode("X-Credit-Risk-Labels"),
    risks: decode("X-Credit-Risks"),
  };
}

export async function creditRequest<T>(
  endpoint: Endpoint,
  options: { query?: Query; json?: JsonValue; signal?: AbortSignal } = {},
): Promise<T> {
  const { method, url } = manifest.endpoints[endpoint];
  let status: number;
  let headers: Headers;
  let body: Envelope<T>;

  if (session) {
    const response = await session.sdk.http.request(endpoint, {
      ...options,
      query: { ...options.query, username: session.username },
      timeoutMs: 15000,
    });
    status = response.status;
    headers = new Headers(response.headers);
    body = response.body as unknown as Envelope<T>;
  } else {
    const path = webPaths[endpoint] ?? new URL(url).pathname.replace("/api/v1/mapp/", "/api/v1/");
    const requestUrl = new URL(path, window.location.origin);
    requestUrl.search = new URLSearchParams(options.query).toString();
    const response = await fetch(requestUrl, {
      method,
      credentials: "same-origin",
      signal: options.signal ?? AbortSignal.timeout(15000),
      ...(method === "POST" ? {
        headers: { "Content-Type": "application/json", "X-Requested-With": "XMLHttpRequest" },
        body: JSON.stringify(options.json),
      } : {}),
    });
    status = response.status;
    headers = response.headers;
    body = await response.json().catch(() => null);
  }

  const risk = parseRiskInfo(body, headers);
  if (risk) {
    if (status === 403 && body?.error_code === "RISK_BLOCKED") {
      window.dispatchEvent(new CustomEvent("credit-risk-blocked", { detail: risk }));
    } else {
      showRiskWarningToast(risk);
    }
  }
  if (!body || status < 200 || status >= 300 || body.error_msg) {
    throw new CreditRequestError(body?.error_msg || (status === 401 ? "请先登录 Credit" : "请求失败，请重试"), status);
  }
  return body.data;
}
