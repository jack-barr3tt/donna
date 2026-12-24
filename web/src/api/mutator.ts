import Axios, { AxiosError } from "axios";
import type { AxiosRequestConfig, InternalAxiosRequestConfig } from "axios";
import {
  accessExpiresAtMs,
  accessTokenValue,
  clearSession,
  loadRefreshToken,
  saveTokens,
  type SessionTokens,
} from "../lib/session";
import { apiBaseUrl } from "../lib/settings";

const refreshSkewMs = 60_000;

type RetriableConfig = InternalAxiosRequestConfig & { _retry?: boolean };

export const AXIOS_INSTANCE = Axios.create();

let refreshInFlight: Promise<void> | null = null;

function requestPath(config: AxiosRequestConfig): string {
  const url = config.url ?? "";
  try {
    return new URL(url, "http://donna.local").pathname;
  } catch {
    return url;
  }
}

function isAuthRequest(config: AxiosRequestConfig): boolean {
  return requestPath(config).startsWith("/api/auth/");
}

async function refreshAccessToken(): Promise<void> {
  const refreshToken = loadRefreshToken();
  if (!refreshToken) {
    throw new Error("No refresh token");
  }

  const { data } = await AXIOS_INSTANCE.post<SessionTokens>("/api/auth/refresh", {
    refresh_token: refreshToken,
  });
  saveTokens(data);
}

function startRefresh(): Promise<void> {
  if (!refreshInFlight) {
    refreshInFlight = refreshAccessToken()
      .catch((error: unknown) => {
        clearSession();
        throw error;
      })
      .finally(() => {
        refreshInFlight = null;
      });
  }
  return refreshInFlight;
}

export async function ensureAccessToken(): Promise<void> {
  if (accessTokenValue() && Date.now() < accessExpiresAtMs() - refreshSkewMs) {
    return;
  }
  if (!loadRefreshToken()) {
    return;
  }
  await startRefresh();
}

AXIOS_INSTANCE.interceptors.request.use(async (config) => {
  config.baseURL = apiBaseUrl();
  if (!isAuthRequest(config)) {
    await ensureAccessToken();
    const token = accessTokenValue();
    if (token) {
      config.headers.Authorization = `Bearer ${token}`;
    }
  }
  return config;
});

AXIOS_INSTANCE.interceptors.response.use(
  (response) => response,
  async (error: AxiosError<{ error?: string }>) => {
    const message = error.response?.data?.error;
    if (message) {
      error.message = message;
    }

    const config = error.config as RetriableConfig | undefined;
    if (
      error.response?.status === 401 &&
      config &&
      !config._retry &&
      !isAuthRequest(config) &&
      loadRefreshToken()
    ) {
      config._retry = true;
      try {
        await startRefresh();
        config.headers.Authorization = `Bearer ${accessTokenValue()}`;
        return AXIOS_INSTANCE.request(config);
      } catch {
        clearSession();
      }
    }

    return Promise.reject(error);
  },
);

export const customInstance = <T>(
  config: AxiosRequestConfig,
  options?: AxiosRequestConfig,
): Promise<T> => {
  return AXIOS_INSTANCE({ ...config, ...options }).then(({ data }) => data);
};

export function isUnauthorized(error: unknown): boolean {
  return Axios.isAxiosError(error) && error.response?.status === 401;
}

export type ErrorType<Error> = AxiosError<Error>;
export type BodyType<BodyData> = BodyData;
