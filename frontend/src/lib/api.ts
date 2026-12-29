export interface ApiSuccessEnvelope<T> {
  data: T;
  meta?: Record<string, unknown>;
}

export interface ApiErrorDetail {
  field?: string;
  message: string;
}

export interface ApiErrorEnvelope {
  error: {
    code: string;
    message: string;
    details: ApiErrorDetail[];
  };
}

export class ApiError extends Error {
  readonly status: number;
  readonly code: string;
  readonly details: ApiErrorDetail[];

  constructor(status: number, code: string, message: string, details: ApiErrorDetail[] = []) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
    this.code = code;
    this.details = details;
  }
}

interface RequestOptions extends Omit<RequestInit, 'body'> {
  timeoutMs?: number;
  body?: unknown;
  csrfToken?: string;
  csrfCookieName?: string;
}

const DEFAULT_STAFF_CSRF_COOKIE = 'tabletap_csrf';
const CUSTOMER_CSRF_COOKIE = 'tabletap_customer_csrf';
const MUTATING_METHODS = new Set(['POST', 'PUT', 'PATCH', 'DELETE']);

function readCookie(name: string): string | null {
  if (typeof document === 'undefined' || !document.cookie) {
    return null;
  }
  const prefix = `${name}=`;
  for (const part of document.cookie.split(';')) {
    const trimmed = part.trim();
    if (trimmed.startsWith(prefix)) {
      return decodeURIComponent(trimmed.slice(prefix.length));
    }
  }
  return null;
}

/**
 * Lightweight API helper aligned with TableTap's JSON envelope contract.
 * Uses HttpOnly cookie credentials + session-bound CSRF header (never localStorage).
 */
export async function apiRequest<T>(path: string, options: RequestOptions = {}): Promise<T> {
  const {
    timeoutMs = 8000,
    body,
    headers,
    signal,
    csrfToken,
    csrfCookieName = DEFAULT_STAFF_CSRF_COOKIE,
    method = 'GET',
    ...rest
  } = options;
  const controller = new AbortController();
  const timeout = window.setTimeout(() => controller.abort(), timeoutMs);

  const forwardAbort = () => controller.abort();
  signal?.addEventListener('abort', forwardAbort);

  const upperMethod = method.toUpperCase();
  const resolvedCSRF = MUTATING_METHODS.has(upperMethod)
    ? (csrfToken ?? readCookie(csrfCookieName))
    : null;

  try {
    const response = await fetch(path, {
      ...rest,
      method: upperMethod,
      credentials: 'include',
      signal: controller.signal,
      headers: {
        Accept: 'application/json',
        ...(body !== undefined ? { 'Content-Type': 'application/json' } : {}),
        ...(resolvedCSRF ? { 'X-CSRF-Token': resolvedCSRF } : {}),
        ...headers,
      },
      body: body !== undefined ? JSON.stringify(body) : undefined,
    });

    const payload = (await response.json().catch(() => null)) as
      ApiSuccessEnvelope<T> | ApiErrorEnvelope | null;

    if (!response.ok) {
      if (payload && 'error' in payload) {
        throw new ApiError(
          response.status,
          payload.error.code,
          payload.error.message,
          payload.error.details ?? [],
        );
      }
      throw new ApiError(response.status, 'REQUEST_FAILED', 'The request could not be completed.');
    }

    if (!payload || !('data' in payload)) {
      throw new ApiError(response.status, 'INVALID_RESPONSE', 'Received an unexpected response.');
    }

    return payload.data;
  } finally {
    window.clearTimeout(timeout);
    signal?.removeEventListener('abort', forwardAbort);
  }
}

export interface HealthReadyResponse {
  status: string;
}

export function fetchBackendReadiness(signal?: AbortSignal): Promise<HealthReadyResponse> {
  return apiRequest<HealthReadyResponse>('/health/ready', { signal });
}

export type StaffRole = 'ADMIN' | 'WAITER' | 'KITCHEN';

export interface StaffIdentity {
  id: string;
  restaurant_id: string;
  restaurant_slug: string;
  name: string;
  role: StaffRole;
}

export interface LoginResponse {
  staff: StaffIdentity;
  csrf_token: string;
}

export function staffLogin(input: {
  restaurant_slug: string;
  phone_number: string;
  password: string;
}): Promise<LoginResponse> {
  return apiRequest<LoginResponse>('/api/v1/staff/auth/login', {
    method: 'POST',
    body: input,
  });
}

export function staffLogout(csrfToken?: string): Promise<{ logged_out: boolean }> {
  return apiRequest<{ logged_out: boolean }>('/api/v1/staff/auth/logout', {
    method: 'POST',
    csrfToken,
  });
}

export function fetchStaffMe(signal?: AbortSignal): Promise<StaffIdentity> {
  return apiRequest<StaffIdentity>('/api/v1/staff/auth/me', { signal });
}

export interface StaffListItem {
  id: string;
  restaurant_id: string;
  name: string;
  masked_phone: string;
  role: StaffRole;
  is_active: boolean;
  created_at: string;
}

export function fetchStaffUsers(signal?: AbortSignal): Promise<StaffListItem[]> {
  return apiRequest<StaffListItem[]>('/api/v1/admin/staff', { signal });
}

export function createStaffUser(
  input: {
    name: string;
    phone_number: string;
    role: StaffRole;
    password: string;
  },
  csrfToken?: string,
): Promise<StaffListItem> {
  return apiRequest<StaffListItem>('/api/v1/admin/staff', {
    method: 'POST',
    body: input,
    csrfToken,
  });
}

export interface DiningTable {
  id: string;
  restaurant_id: string;
  table_number: string;
  display_name: string;
  is_active: boolean;
  created_at: string;
  updated_at: string;
}

export interface QRGeneratedResult {
  table: DiningTable;
  qr_token: string;
}

export function fetchTables(signal?: AbortSignal): Promise<DiningTable[]> {
  return apiRequest<DiningTable[]>('/api/v1/staff/tables', { signal });
}

export function createTable(
  input: { table_number: string; display_name?: string },
  csrfToken?: string,
): Promise<QRGeneratedResult> {
  return apiRequest<QRGeneratedResult>('/api/v1/staff/tables', {
    method: 'POST',
    body: input,
    csrfToken,
  });
}

export function updateTable(
  id: string,
  input: { table_number?: string; display_name?: string; is_active?: boolean },
  csrfToken?: string,
): Promise<DiningTable> {
  return apiRequest<DiningTable>(`/api/v1/staff/tables/${encodeURIComponent(id)}`, {
    method: 'PATCH',
    body: input,
    csrfToken,
  });
}

export function regenerateTableQR(id: string, csrfToken?: string): Promise<QRGeneratedResult> {
  return apiRequest<QRGeneratedResult>(
    `/api/v1/staff/tables/${encodeURIComponent(id)}/qr/regenerate`,
    {
      method: 'POST',
      csrfToken,
    },
  );
}

export interface PublicQRContext {
  restaurant: {
    id: string;
    name: string;
  };
  table: {
    id: string;
    display_name: string;
  };
  ordering_available: boolean;
}

export function lookupPublicQR(qrToken: string, signal?: AbortSignal): Promise<PublicQRContext> {
  return apiRequest<PublicQRContext>(`/api/v1/public/qr/${encodeURIComponent(qrToken)}`, {
    signal,
  });
}

// --- Phase 2: Staff table session controls ---

export interface StaffActivateResult {
  table_session_id: string;
  activation_key: string;
  expires_at: string;
}

export function staffActivateTable(
  tableId: string,
  csrfToken?: string,
): Promise<StaffActivateResult> {
  return apiRequest<StaffActivateResult>(
    `/api/v1/staff/tables/${encodeURIComponent(tableId)}/activate`,
    {
      method: 'POST',
      body: {},
      csrfToken,
    },
  );
}

export function staffCloseTableSession(
  sessionId: string,
  csrfToken?: string,
): Promise<{ status: string }> {
  return apiRequest<{ status: string }>(
    `/api/v1/staff/table-sessions/${encodeURIComponent(sessionId)}/close`,
    {
      method: 'POST',
      csrfToken,
    },
  );
}

// --- Phase 2: Customer identity & guest table admission ---

export interface CustomerProfile {
  id: string;
  name: string;
  masked_phone: string;
  profile_complete: boolean;
}

export interface OTPInitiatedResult {
  verification_id: string;
  masked_phone_number: string;
  otp_expires_at: string;
  resend_available_at: string;
}

export interface VerifyOTPResponse {
  customer: CustomerProfile;
  authenticated: boolean;
  csrf_token: string;
}

export interface GuestSessionView {
  table_session_id: string;
  restaurant_id: string;
  restaurant_name: string;
  table: {
    id: string;
    display_name: string;
  };
  status: string;
  membership_id: string;
}

export function customerRegister(input: {
  name: string;
  phone_number: string;
  date_of_birth: string;
}): Promise<OTPInitiatedResult> {
  return apiRequest<OTPInitiatedResult>('/api/v1/auth/register', {
    method: 'POST',
    body: input,
    csrfCookieName: CUSTOMER_CSRF_COOKIE,
  });
}

export function customerSendOTP(input: {
  phone_number: string;
  purpose: 'LOGIN';
}): Promise<OTPInitiatedResult> {
  return apiRequest<OTPInitiatedResult>('/api/v1/auth/send-otp', {
    method: 'POST',
    body: input,
    csrfCookieName: CUSTOMER_CSRF_COOKIE,
  });
}

export function customerVerifyOTP(input: {
  verification_id: string;
  otp: string;
}): Promise<VerifyOTPResponse> {
  return apiRequest<VerifyOTPResponse>('/api/v1/auth/verify-otp', {
    method: 'POST',
    body: input,
    csrfCookieName: CUSTOMER_CSRF_COOKIE,
  });
}

export function customerLogout(csrfToken?: string): Promise<{ logged_out: boolean }> {
  return apiRequest<{ logged_out: boolean }>('/api/v1/auth/logout', {
    method: 'POST',
    csrfToken,
    csrfCookieName: CUSTOMER_CSRF_COOKIE,
  });
}

export function fetchCustomerMe(signal?: AbortSignal): Promise<CustomerProfile> {
  return apiRequest<CustomerProfile>('/api/v1/customers/me', {
    signal,
    csrfCookieName: CUSTOMER_CSRF_COOKIE,
  });
}

export function fetchCurrentTableSession(signal?: AbortSignal): Promise<GuestSessionView | null> {
  return apiRequest<GuestSessionView | null>('/api/v1/table-sessions/current', {
    signal,
    csrfCookieName: CUSTOMER_CSRF_COOKIE,
  });
}

export function guestActivateTable(
  input: { qr_token: string; activation_key: string },
  csrfToken?: string,
): Promise<GuestSessionView> {
  return apiRequest<GuestSessionView>('/api/v1/table-sessions/activate', {
    method: 'POST',
    body: input,
    csrfToken,
    csrfCookieName: CUSTOMER_CSRF_COOKIE,
  });
}

// --- Phase 3: Menu & customization ---

export interface MenuCategory {
  id: string;
  restaurant_id: string;
  name: string;
  display_order: number;
  is_active: boolean;
  created_at: string;
  updated_at: string;
}

export interface CustomizationOption {
  id: string;
  group_id: string;
  name: string;
  price_delta_minor: number;
  is_available: boolean;
  display_order: number;
}

export interface CustomizationGroup {
  id: string;
  menu_item_id: string;
  name: string;
  selection_type: 'SINGLE' | 'MULTIPLE';
  min_select: number;
  max_select: number;
  required: boolean;
  display_order: number;
  options: CustomizationOption[];
}

export interface MenuItem {
  id: string;
  restaurant_id: string;
  category_id: string;
  name: string;
  description: string;
  price_minor: number;
  currency: string;
  image_url?: string;
  is_available: boolean;
  display_order: number;
  customization_groups?: CustomizationGroup[];
}

export interface GuestMenuCategory {
  id: string;
  name: string;
  display_order: number;
  items: MenuItem[];
}

export interface GuestMenuView {
  restaurant_id: string;
  categories: GuestMenuCategory[];
}

export function adminListCategories(signal?: AbortSignal): Promise<MenuCategory[]> {
  return apiRequest<MenuCategory[]>('/api/v1/admin/menu/categories', { signal });
}

export function adminCreateCategory(
  input: { name: string; display_order: number },
  csrfToken?: string,
): Promise<MenuCategory> {
  return apiRequest<MenuCategory>('/api/v1/admin/menu/categories', {
    method: 'POST',
    body: input,
    csrfToken,
  });
}

export function adminUpdateCategory(
  id: string,
  input: { name?: string; display_order?: number; is_active?: boolean },
  csrfToken?: string,
): Promise<MenuCategory> {
  return apiRequest<MenuCategory>(`/api/v1/admin/menu/categories/${encodeURIComponent(id)}`, {
    method: 'PATCH',
    body: input,
    csrfToken,
  });
}

export function adminListMenuItems(signal?: AbortSignal): Promise<MenuItem[]> {
  return apiRequest<MenuItem[]>('/api/v1/admin/menu/items', { signal });
}

export function adminCreateMenuItem(
  input: {
    category_id: string;
    name: string;
    description: string;
    price_minor: number;
    image_url?: string;
    display_order: number;
  },
  csrfToken?: string,
): Promise<MenuItem> {
  return apiRequest<MenuItem>('/api/v1/admin/menu/items', {
    method: 'POST',
    body: input,
    csrfToken,
  });
}

export function adminToggleItemAvailability(
  id: string,
  is_available: boolean,
  csrfToken?: string,
): Promise<MenuItem> {
  return apiRequest<MenuItem>(`/api/v1/admin/menu/items/${encodeURIComponent(id)}/availability`, {
    method: 'PATCH',
    body: { is_available },
    csrfToken,
  });
}

export function adminCreateCustomizationGroup(
  itemId: string,
  input: {
    name: string;
    selection_type: 'SINGLE' | 'MULTIPLE';
    min_select: number;
    max_select: number;
    required: boolean;
    display_order: number;
  },
  csrfToken?: string,
): Promise<CustomizationGroup> {
  return apiRequest<CustomizationGroup>(
    `/api/v1/admin/menu/items/${encodeURIComponent(itemId)}/customization-groups`,
    {
      method: 'POST',
      body: input,
      csrfToken,
    },
  );
}

export function adminCreateCustomizationOption(
  groupId: string,
  input: {
    name: string;
    price_delta_minor: number;
    is_available: boolean;
    display_order: number;
  },
  csrfToken?: string,
): Promise<CustomizationOption> {
  return apiRequest<CustomizationOption>(
    `/api/v1/admin/customization-groups/${encodeURIComponent(groupId)}/options`,
    {
      method: 'POST',
      body: input,
      csrfToken,
    },
  );
}

export function fetchGuestMenu(
  restaurantId: string,
  params?: { search?: string; categoryId?: string },
  signal?: AbortSignal,
): Promise<GuestMenuView> {
  const qs = new URLSearchParams();
  if (params?.search) {
    qs.set('search', params.search);
  }
  if (params?.categoryId) {
    qs.set('category_id', params.categoryId);
  }
  const suffix = qs.toString() ? `?${qs.toString()}` : '';
  return apiRequest<GuestMenuView>(
    `/api/v1/restaurants/${encodeURIComponent(restaurantId)}/menu${suffix}`,
    { signal, csrfCookieName: CUSTOMER_CSRF_COOKIE },
  );
}

export function fetchMenuItemDetail(itemId: string, signal?: AbortSignal): Promise<MenuItem> {
  return apiRequest<MenuItem>(`/api/v1/menu/items/${encodeURIComponent(itemId)}`, {
    signal,
    csrfCookieName: CUSTOMER_CSRF_COOKIE,
  });
}

// --- Phase 4: Orders ---

export interface OrderItemOption {
  id: string;
  option_id?: string;
  group_name: string;
  option_name: string;
  price_delta_minor: number;
}

export interface OrderItem {
  id: string;
  menu_item_id?: string;
  item_name: string;
  quantity: number;
  base_unit_price_minor: number;
  customization_total_minor: number;
  final_unit_price_minor: number;
  line_total_minor: number;
  special_instructions?: string;
  options: OrderItemOption[];
}

export interface Order {
  order_id: string;
  restaurant_id: string;
  table_session_id: string;
  table_display_name?: string;
  order_number: number;
  status: string;
  currency: string;
  subtotal_minor: number;
  tax_minor: number;
  service_charge_minor: number;
  discount_minor: number;
  total_minor: number;
  special_instructions?: string;
  rejection_reason?: string;
  items: OrderItem[];
  created_at: string;
  updated_at: string;
}

export function placeOrder(
  input: {
    table_session_id: string;
    special_instructions?: string;
    items: Array<{
      menu_item_id: string;
      quantity: number;
      selected_option_ids: string[];
      special_instructions?: string;
    }>;
  },
  idempotencyKey: string,
  csrfToken?: string,
): Promise<Order> {
  return apiRequest<Order>('/api/v1/orders', {
    method: 'POST',
    body: input,
    headers: { 'Idempotency-Key': idempotencyKey },
    csrfToken,
    csrfCookieName: CUSTOMER_CSRF_COOKIE,
  });
}

export function fetchMyOrders(signal?: AbortSignal): Promise<Order[]> {
  return apiRequest<Order[]>('/api/v1/customers/me/orders', {
    signal,
    csrfCookieName: CUSTOMER_CSRF_COOKIE,
  });
}

// --- Phase 5: Waiter & Kitchen staff order operations ---

export function fetchStaffOrders(
  params?: { status?: string; tableSessionId?: string },
  signal?: AbortSignal,
): Promise<Order[]> {
  const qs = new URLSearchParams();
  if (params?.status) {
    qs.set('status', params.status);
  }
  if (params?.tableSessionId) {
    qs.set('table_session_id', params.tableSessionId);
  }
  const suffix = qs.toString() ? `?${qs.toString()}` : '';
  return apiRequest<Order[]>(`/api/v1/staff/orders${suffix}`, { signal });
}

export function updateStaffOrderStatus(
  orderId: string,
  status: string,
  reason?: string,
  csrfToken?: string,
): Promise<Order> {
  return apiRequest<Order>(`/api/v1/staff/orders/${encodeURIComponent(orderId)}/status`, {
    method: 'PATCH',
    body: { status, ...(reason ? { reason } : {}) },
    csrfToken,
  });
}

export function markOrderServed(orderId: string, csrfToken?: string): Promise<Order> {
  return apiRequest<Order>(`/api/v1/staff/orders/${encodeURIComponent(orderId)}/served`, {
    method: 'PATCH',
    csrfToken,
  });
}
