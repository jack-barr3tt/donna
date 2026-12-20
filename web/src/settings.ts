const serverURLKey = "donna.serverUrl";
const apiKeyKey = "donna.apiKey";

export type Settings = {
  serverUrl: string;
  apiKey: string;
};

export function loadSettings(): Settings {
  return {
    serverUrl: localStorage.getItem(serverURLKey) ?? "",
    apiKey: localStorage.getItem(apiKeyKey) ?? "",
  };
}

export function saveSettings(settings: Settings): void {
  localStorage.setItem(serverURLKey, settings.serverUrl.trim());
  localStorage.setItem(apiKeyKey, settings.apiKey.trim());
}

export function apiBaseUrl(serverUrl: string): string {
  const trimmed = serverUrl.trim().replace(/\/+$/, "");
  if (trimmed) {
    return trimmed;
  }
  return window.location.origin;
}
