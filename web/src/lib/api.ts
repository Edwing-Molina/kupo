import { shouldAutoRefreshPath } from './pwa';

export type Role = 'ADMIN' | 'RECEPTION' | 'CUSTOMER';

export interface AuthSession {
  user_id: string;
  role: Role;
  business_id?: string;
}

export interface ApiErrorPayload {
  error?: {
    code?: string;
    message?: string;
  };
}

export class ApiError extends Error {
  readonly status: number;
  readonly code: string;

  constructor(status: number, code: string, message: string) {
    super(message);
    this.status = status;
    this.code = code;
  }
}

let refreshPromise: Promise<boolean> | null = null;

async function tryRefreshSession(): Promise<boolean> {
  if (!refreshPromise) {
    refreshPromise = fetch('/api/v1/auth/refresh', {
      method: 'POST',
      credentials: 'include',
    })
      .then((res) => res.ok)
      .catch(() => false)
      .finally(() => {
        refreshPromise = null;
      });
  }
  return refreshPromise;
}

interface RequestOptions {
  method?: 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE';
  body?: unknown;
  idempotencyKey?: string;
  skipRefresh?: boolean;
}

export async function apiRequest<T>(path: string, opts: RequestOptions = {}): Promise<T> {
  const method = opts.method ?? 'GET';
  const headers: Record<string, string> = {};
  if (opts.body !== undefined) {
    headers['Content-Type'] = 'application/json';
  }
  if (opts.idempotencyKey) {
    headers['Idempotency-Key'] = opts.idempotencyKey;
  }

  const doFetch = () =>
    fetch(path, {
      method,
      credentials: 'include',
      headers,
      body: opts.body !== undefined ? JSON.stringify(opts.body) : undefined,
    });

  let res = await doFetch();

  if (res.status === 401 && !opts.skipRefresh && shouldAutoRefreshPath(path)) {
    const refreshed = await tryRefreshSession();
    if (refreshed) {
      res = await doFetch();
    }
  }

  const text = await res.text();
  const data = text ? (JSON.parse(text) as unknown) : null;

  if (!res.ok) {
    const errPayload = data as ApiErrorPayload | null;
    throw new ApiError(
      res.status,
      errPayload?.error?.code ?? 'UNKNOWN_ERROR',
      errPayload?.error?.message ?? `Error HTTP ${res.status}`,
    );
  }

  return data as T;
}

// --- Tipos de dominio / respuestas API ---

export interface StaffMember {
  id: string;
  name: string;
  email: string;
  role: Role;
  status: 'ACTIVE' | 'INACTIVE';
  created_at?: string;
}

export interface AdminCouponItem {
  id: string;
  code: string;
  is_public: boolean;
  is_personal: boolean;
  discount_type: 'PERCENTAGE' | 'FIXED_AMOUNT' | 'FREE_REWARD';
  discount_value: number;
  currency: string;
  reward_title: string;
  min_order_amount: number;
  max_discount_amount?: number | null;
  max_uses: number;
  used_count: number;
  status: 'ACTIVE' | 'REVOKED';
  starts_at: string;
  expires_at: string;
}

export interface LookedUpCustomer {
  id: string;
  name: string;
  phone: string;
}

export interface StampGrantResponse {
  stamp_id: string;
  active_stamps: number;
  stamps_goal: number;
  created_at: string;
  expires_at?: string;
  reward_coupon?: {
    id: string;
    code: string;
    discount_type: string;
    reward_title: string;
    expires_at: string;
  };
}

export interface CouponValidationResponse {
  order_amount: number;
  discount_amount: number;
  final_amount: number;
  currency: string;
  reward_title: string;
}

export interface CouponRedemptionResponse {
  redemption_id: string;
  coupon_id: string;
  customer_id: string;
  order_amount: number;
  discount_amount: number;
  final_amount: number;
  currency: string;
  redeemed_at: string;
}

export interface StampCardView {
  BusinessID: string;
  BusinessName: string;
  LogoURL?: string | null;
  BrandColor?: string;
  Address?: string;
  MapsURL?: string;
  ActiveStamps: number;
  StampsGoal: number;
  RewardType: string;
  RewardTitle: string;
}

export interface CustomerCouponView {
  ID: string;
  BusinessID: string;
  BusinessName: string;
  Code: string;
  IsPersonal: boolean;
  DiscountType: 'PERCENTAGE' | 'FIXED_AMOUNT' | 'FREE_REWARD';
  DiscountValue: number;
  Currency: string;
  RewardTitle: string;
  MinOrderAmount: number;
  MaxDiscountAmount?: number | null;
  ExpiresAt: string;
}

export interface CustomerRedemptionView {
  ID: string;
  BusinessName: string;
  CouponCode: string;
  OrderAmount: number;
  DiscountAmount: number;
  FinalAmount: number;
  Currency: string;
  RedeemedAt: string;
}

export interface CustomerPortalResponse {
  CustomerID: string;
  Name: string;
  Phone: string;
  QRToken: string;
  StampCards: StampCardView[];
  Coupons: CustomerCouponView[];
  Redemptions: CustomerRedemptionView[];
  apple_wallet_enabled?: boolean;
  google_wallet_enabled?: boolean;
}

export interface BusinessProfileResponse {
  business_id: string;
  name: string;
  currency: string;
  timezone: string;
  latitude: number | null;
  longitude: number | null;
  address: string;
  relevant_text: string;
  maps_url: string;
  brand_color: string;
  logo_url: string | null;
  hero_image_url: string | null;
  storage_enabled: boolean;
}

export interface UpdateBusinessProfilePayload {
  latitude: number | null;
  longitude: number | null;
  address: string;
  relevant_text: string;
  maps_url?: string;
  brand_color: string | null;
}

export interface ResolvedMapsURLResponse {
  latitude: number;
  longitude: number;
  maps_url: string;
  suggested_address: string;
}

export interface BusinessSummaryResponse {
  metrics: {
    total_stamps_granted: number;
    total_coupons: number;
    active_coupons: number;
    total_redemptions: number;
  };
  items: Array<{
    ID: string;
    CouponCode: string;
    CustomerName: string;
    CustomerPhone: string;
    StaffName: string;
    OrderAmount: number;
    DiscountAmount: number;
    FinalAmount: number;
    Currency: string;
    RedeemedAt: string;
  }>;
  pagination: {
    limit: number;
    offset: number;
    total: number;
  };
}

export function forgotPassword(email: string): Promise<{ message: string }> {
  return apiRequest<{ message: string }>('/api/v1/auth/forgot-password', {
    method: 'POST',
    body: { email },
    skipRefresh: true,
  });
}

export function resetPassword(token: string, newPassword: string): Promise<{ message: string }> {
  return apiRequest<{ message: string }>('/api/v1/auth/reset-password', {
    method: 'POST',
    body: { token, new_password: newPassword },
    skipRefresh: true,
  });
}

export function getBusinessProfile(): Promise<BusinessProfileResponse> {
  return apiRequest<BusinessProfileResponse>('/api/v1/admin/business/profile');
}

export function updateBusinessProfile(payload: UpdateBusinessProfilePayload): Promise<BusinessProfileResponse> {
  return apiRequest<BusinessProfileResponse>('/api/v1/admin/business/profile', {
    method: 'PUT',
    body: payload,
  });
}

export function resolveBusinessMapsURL(url: string): Promise<ResolvedMapsURLResponse> {
  return apiRequest<ResolvedMapsURLResponse>('/api/v1/admin/business/location/resolve-maps-url', {
    method: 'POST',
    body: { url },
  });
}

export async function downloadAppleWalletPass(businessId: string): Promise<void> {
  const doFetch = () =>
    fetch(`/api/v1/customer/wallet/apple/${encodeURIComponent(businessId)}`, {
      method: 'POST',
      credentials: 'include',
    });

  let res = await doFetch();
  if (res.status === 401) {
    const refreshed = await tryRefreshSession();
    if (refreshed) {
      res = await doFetch();
    }
  }

  if (!res.ok) {
    const text = await res.text();
    const parsed = text ? (JSON.parse(text) as ApiErrorPayload) : null;
    throw new ApiError(
      res.status,
      parsed?.error?.code ?? 'UNKNOWN_ERROR',
      parsed?.error?.message ?? `Error HTTP ${res.status}`,
    );
  }

  const blob = await res.blob();
  const url = URL.createObjectURL(blob);
  const link = document.createElement('a');
  link.href = url;
  link.download = `kupo-${businessId}.pkpass`;
  document.body.appendChild(link);
  link.click();
  link.remove();
  window.setTimeout(() => URL.revokeObjectURL(url), 5000);
}

export function issueGoogleWalletPass(businessId: string): Promise<{ save_url: string }> {
  return apiRequest<{ save_url: string }>(`/api/v1/customer/wallet/google/${encodeURIComponent(businessId)}`, {
    method: 'POST',
  });
}

export async function uploadBusinessAsset(
  kind: 'logo' | 'hero',
  file: File,
): Promise<BusinessProfileResponse> {
  const buildBody = () => {
    const fd = new FormData();
    fd.append('file', file);
    return fd;
  };

  const doFetch = () =>
    fetch(`/api/v1/admin/business/assets/${encodeURIComponent(kind)}`, {
      method: 'POST',
      credentials: 'include',
      body: buildBody(),
    });

  let res = await doFetch();
  if (res.status === 401) {
    const refreshed = await tryRefreshSession();
    if (refreshed) {
      res = await doFetch();
    }
  }

  const text = await res.text();
  const data = text ? (JSON.parse(text) as unknown) : null;

  if (!res.ok) {
    const errPayload = data as ApiErrorPayload | null;
    throw new ApiError(
      res.status,
      errPayload?.error?.code ?? 'UNKNOWN_ERROR',
      errPayload?.error?.message ?? `Error HTTP ${res.status}`,
    );
  }

  return data as BusinessProfileResponse;
}

export function deleteBusinessAsset(kind: 'logo' | 'hero'): Promise<BusinessProfileResponse> {
  return apiRequest<BusinessProfileResponse>(`/api/v1/admin/business/assets/${encodeURIComponent(kind)}`, {
    method: 'DELETE',
  });
}
