import type { ThreadListItem } from "../api/generated";

const fallbackChars = 80;

export function threadListLabel(thread: ThreadListItem): string {
  const summary = thread.summary?.trim();
  if (summary) {
    return summary;
  }

  const body = thread.opening.trim();
  if (!body) {
    return "(no text)";
  }

  if (body.length <= fallbackChars) {
    return body;
  }

  return `${body.slice(0, fallbackChars)}…`;
}

export function sidebarOpenByDefault(): boolean {
  if (typeof window === "undefined") {
    return true;
  }

  return window.matchMedia("(min-width: 768px)").matches;
}

const storageKey = "donna.chatsSidebar";

export function readSidebarOpen(): boolean {
  if (typeof window === "undefined") {
    return true;
  }

  const stored = window.localStorage.getItem(storageKey);
  if (stored === "open") {
    return true;
  }
  if (stored === "closed") {
    return false;
  }

  return sidebarOpenByDefault();
}

export function writeSidebarOpen(open: boolean) {
  window.localStorage.setItem(storageKey, open ? "open" : "closed");
}
