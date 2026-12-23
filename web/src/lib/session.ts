const refreshKey = "donna.refreshToken";

export type SessionTokens = {
  access_token: string;
  refresh_token: string;
  expires_in: number;
};

let accessToken = "";
let accessExpiresAt = 0;
const listeners = new Set<() => void>();

export function subscribeSession(listener: () => void): () => void {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

function notify(): void {
  for (const listener of listeners) {
    listener();
  }
}

export function loadRefreshToken(): string {
  return localStorage.getItem(refreshKey) ?? "";
}

export function accessTokenValue(): string {
  return accessToken;
}

export function accessExpiresAtMs(): number {
  return accessExpiresAt;
}

export function hasSession(): boolean {
  return Boolean(accessToken || loadRefreshToken());
}

export function saveTokens(tokens: SessionTokens): void {
  accessToken = tokens.access_token;
  accessExpiresAt = Date.now() + tokens.expires_in * 1000;
  localStorage.setItem(refreshKey, tokens.refresh_token);
  notify();
}

export function clearSession(): void {
  accessToken = "";
  accessExpiresAt = 0;
  localStorage.removeItem(refreshKey);
  notify();
}
