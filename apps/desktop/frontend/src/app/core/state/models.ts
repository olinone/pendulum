import type { Theme } from 'ngx-strata';
import type { Entry as HistoryEntry } from '../../../bindings/github.com/olinone/pendulum/internal/history/models';
import type {
  AuthConfig,
  OpenAPISource,
} from '../../../bindings/github.com/olinone/pendulum/internal/vault/models';

export type AuthType = 'none' | 'bearer' | 'basic';

export interface AuthState {
  type: AuthType;
  bearerToken: string;
  basicUsername: string;
  basicPassword: string;
}

export function emptyAuthState(): AuthState {
  return {
    type: 'none',
    bearerToken: '',
    basicUsername: '',
    basicPassword: '',
  };
}

export function authLabel(type: AuthType): string {
  switch (type) {
    case 'bearer':
      return 'Bearer Token';
    case 'basic':
      return 'Basic Auth';
    default:
      return 'None';
  }
}

export function authConfigToState(auth?: Partial<AuthConfig> | null): AuthState {
  const state = emptyAuthState();
  if (!auth) {
    return state;
  }
  const t = (auth.type || '').toLowerCase();
  if (t === 'bearer' || t === 'basic') {
    state.type = t;
  } else if (!t && auth.bearerToken?.trim()) {
    state.type = 'bearer';
  } else {
    state.type = 'none';
  }
  state.bearerToken = auth.bearerToken || '';
  state.basicUsername = auth.basicUsername || '';
  state.basicPassword = auth.basicPassword || '';
  return state;
}

export function authStateToConfig(auth: AuthState): Partial<AuthConfig> {
  return {
    type: auth.type,
    bearerToken: auth.bearerToken,
    basicUsername: auth.basicUsername,
    basicPassword: auth.basicPassword,
  };
}

export type HttpMethod = 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE' | 'HEAD' | 'OPTIONS';
export type RequestTab = 'params' | 'headers' | 'auth' | 'body' | 'options';
export type ResponseTab = 'body' | 'headers' | 'cookies' | 'request';
export type DrawerMode = 'env' | 'preset' | 'collection' | null;
export type CollectionDrawerTab = 'variables' | 'headers' | 'auth' | 'options';

export interface VarRow {
  id: number;
  key: string;
  value: string;
  secret: boolean;
  revealed: boolean;
}

export interface KeyValueRow {
  id: number;
  enabled: boolean;
  key: string;
  value: string;
}

export interface EnvironmentItem {
  id: string;
  name: string;
  color: string;
  variables: VarRow[];
}

export interface PresetItem {
  id: string;
  name: string;
  description: string;
  envOverride: string;
  variables: VarRow[];
}

export interface CollectionItem {
  id: string;
  name: string;
  variables: VarRow[];
  headers: KeyValueRow[];
  auth: AuthState;
  timeoutMs: string;
  insecureSkipVerify: boolean;
  customCaPath: string;
  source?: OpenAPISource | null;
}

export interface InheritedHeaderRow {
  key: string;
  value: string;
  overridden: boolean;
}

export type ConsoleFilter = 'all' | 'requests' | 'events';
export type ConsoleEventCategory = 'Workspace' | 'Request' | 'Collection' | 'Env' | 'Preset' | 'App';

export interface ConsoleEvent {
  id: string;
  timestampMs: number;
  timeLabel: string;
  category: ConsoleEventCategory;
  level: 'info' | 'error';
  message: string;
}

export interface ConsoleItem {
  id: string;
  kind: 'request' | 'event';
  timestampMs: number;
  timeLabel: string;
  entry?: HistoryEntry;
  event?: ConsoleEvent;
}

export interface EnvColorOption {
  value: string;
  label: string;
  cssVar: string;
  swatchVar: string;
}

export const HTTP_METHODS: readonly HttpMethod[] = [
  'GET',
  'POST',
  'PUT',
  'PATCH',
  'DELETE',
  'HEAD',
  'OPTIONS',
];

export const ENV_COLORS: readonly EnvColorOption[] = [
  { value: 'red', label: 'Red', cssVar: '#ef4444', swatchVar: '#ef4444' },
  { value: 'crimson', label: 'Crimson', cssVar: '#dc2626', swatchVar: '#dc2626' },
  { value: 'rose', label: 'Rose', cssVar: '#f43f5e', swatchVar: '#f43f5e' },
  { value: 'pink', label: 'Pink', cssVar: '#ec4899', swatchVar: '#ec4899' },
  { value: 'fuchsia', label: 'Fuchsia', cssVar: '#d946ef', swatchVar: '#d946ef' },
  { value: 'purple', label: 'Purple', cssVar: '#a855f7', swatchVar: '#a855f7' },

  { value: 'violet', label: 'Violet', cssVar: '#8b5cf6', swatchVar: '#8b5cf6' },
  { value: 'indigo', label: 'Indigo', cssVar: '#6366f1', swatchVar: '#6366f1' },
  { value: 'blue', label: 'Blue', cssVar: '#3b82f6', swatchVar: '#3b82f6' },
  { value: 'cobalt', label: 'Cobalt', cssVar: '#2563eb', swatchVar: '#2563eb' },
  { value: 'sky', label: 'Sky', cssVar: '#0ea5e9', swatchVar: '#0ea5e9' },
  { value: 'cyan', label: 'Cyan', cssVar: '#06b6d4', swatchVar: '#06b6d4' },

  { value: 'teal', label: 'Teal', cssVar: '#14b8a6', swatchVar: '#14b8a6' },
  { value: 'emerald', label: 'Emerald', cssVar: '#10b981', swatchVar: '#10b981' },
  { value: 'green', label: 'Green', cssVar: '#22c55e', swatchVar: '#22c55e' },
  { value: 'lime', label: 'Lime', cssVar: '#84cc16', swatchVar: '#84cc16' },
  { value: 'chartreuse', label: 'Chartreuse', cssVar: '#a3e635', swatchVar: '#a3e635' },
  { value: 'yellow', label: 'Yellow', cssVar: '#eab308', swatchVar: '#eab308' },

  { value: 'amber', label: 'Amber', cssVar: '#f59e0b', swatchVar: '#f59e0b' },
  { value: 'orange', label: 'Orange', cssVar: '#f97316', swatchVar: '#f97316' },
  { value: 'tangerine', label: 'Tangerine', cssVar: '#ea580c', swatchVar: '#ea580c' },
  { value: 'bronze', label: 'Bronze', cssVar: '#b45309', swatchVar: '#b45309' },
  { value: 'slate', label: 'Slate', cssVar: '#64748b', swatchVar: '#64748b' },
  {
    value: 'neutral',
    label: 'Neutral',
    cssVar: 'var(--st-color-text-primary)',
    swatchVar: 'var(--st-color-neutral-500)',
  },
];

export function envTextColor(color: string): string {
  return ENV_COLORS.find((c) => c.value === color)?.cssVar ?? 'var(--st-color-text-primary)';
}

export function envSwatchColor(color: string): string {
  return ENV_COLORS.find((c) => c.value === color)?.swatchVar ?? 'var(--st-color-neutral-500)';
}

export function methodColor(method: string): string {
  switch (method.toUpperCase()) {
    case 'GET':
      return '#22c55e';
    case 'POST':
      return '#eab308';
    case 'PUT':
      return '#3b82f6';
    case 'PATCH':
      return '#a855f7';
    case 'DELETE':
      return '#ef4444';
    case 'HEAD':
      return '#06b6d4';
    case 'OPTIONS':
      return '#ec4899';
    default:
      return 'var(--st-color-text-primary)';
  }
}

export function formatBytes(bytes: number): string {
  if (bytes < 1024) {
    return `${bytes} B`;
  }
  if (bytes < 1024 * 1024) {
    return `${(bytes / 1024).toFixed(1)} KB`;
  }
  return `${(bytes / (1024 * 1024)).toFixed(2)} MB`;
}

export function formatTime(ms: number): string {
  if (!ms || Number.isNaN(ms)) {
    return '--:--:--';
  }
  const d = new Date(ms);
  return d.toLocaleTimeString([], {
    hour12: false,
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
  });
}

export function formatDateTime(raw: unknown): string {
  const ms = raw ? Date.parse(String(raw)) : 0;
  if (!ms || Number.isNaN(ms)) {
    return '—';
  }
  const d = new Date(ms);
  const datePart = d.toLocaleDateString([], { month: 'short', day: 'numeric' });
  const timePart = d.toLocaleTimeString([], {
    hour12: false,
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
  });
  return `${datePart}, ${timePart}`;
}

export function statusThemeForCode(code: number, hasError: boolean): Theme | undefined {
  if (hasError) {
    return 'danger';
  }
  if (code >= 200 && code < 300) {
    return 'success';
  }
  if (code >= 300 && code < 400) {
    return 'info';
  }
  if (code >= 400 && code < 500) {
    return 'warning';
  }
  if (code >= 500) {
    return 'danger';
  }
  return undefined;
}

export function objectEntries(
  obj: Record<string, string | undefined> | undefined,
): { key: string; value: string }[] {
  if (!obj) {
    return [];
  }
  return Object.entries(obj)
    .sort(([a], [b]) => a.localeCompare(b))
    .map(([key, value]) => ({ key, value: value ?? '' }));
}
