import { useSyncExternalStore } from "react";

const installedDisplay = [
  "(display-mode: standalone)",
  "(display-mode: fullscreen)",
  "(display-mode: minimal-ui)",
  "(display-mode: window-controls-overlay)",
].join(", ");

function iosHomeScreen(): boolean {
  return "standalone" in navigator && Boolean((navigator as Navigator & { standalone?: boolean }).standalone);
}

function installedWebApp(): boolean {
  return window.matchMedia(installedDisplay).matches || iosHomeScreen();
}

function subscribeInstalledWebApp(onStoreChange: () => void): () => void {
  const media = window.matchMedia(installedDisplay);
  media.addEventListener("change", onStoreChange);
  return () => media.removeEventListener("change", onStoreChange);
}

export function useInstalledWebApp(): boolean {
  return useSyncExternalStore(subscribeInstalledWebApp, installedWebApp, () => false);
}
