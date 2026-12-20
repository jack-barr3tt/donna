import Axios, { AxiosError } from "axios";
import type { AxiosRequestConfig } from "axios";
import { apiBaseUrl, loadSettings } from "../lib/settings";

export const AXIOS_INSTANCE = Axios.create();

AXIOS_INSTANCE.interceptors.request.use((config) => {
  const settings = loadSettings();
  config.baseURL = apiBaseUrl(settings.serverUrl);
  if (settings.apiKey) {
    config.headers.Authorization = `Bearer ${settings.apiKey}`;
  }
  return config;
});

AXIOS_INSTANCE.interceptors.response.use(
  (response) => response,
  (error: AxiosError<{ error?: string }>) => {
    const message = error.response?.data?.error;
    if (message) {
      error.message = message;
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
