export const dayMs = 24 * 60 * 60 * 1000;

export type InboxRange = "24h" | "7d" | "30d" | "all";

export const inboxRanges: { id: InboxRange; label: string; days: number | null }[] = [
  { id: "24h", label: "Last 24 hours", days: 1 },
  { id: "7d", label: "Last 7 days", days: 7 },
  { id: "30d", label: "Last 30 days", days: 30 },
  { id: "all", label: "All captures", days: null },
];

const statusLabels: Record<string, string> = {
  awaiting_attachments: "Waiting for images",
  awaiting_transcript: "Waiting for transcript",
  received: "Received",
  queued: "Queued",
  triaging: "Working",
  clarifying: "Needs answer",
  awaiting_approval: "Needs approval",
  executing: "Executing",
  paused: "Paused",
  failed: "Failed",
  actioned: "Actioned",
  no_action: "No action",
  dismissed: "Dismissed",
};

const finalStatuses = new Set(["actioned", "no_action", "dismissed"]);

export function statusLabel(status: string): string {
  return statusLabels[status] ?? status;
}

export function isFinalStatus(status: string): boolean {
  return finalStatuses.has(status);
}

export function capturedTimeZone(): string {
  return Intl.DateTimeFormat().resolvedOptions().timeZone;
}

export function fileContentType(file: File): string {
  return file.type || "application/octet-stream";
}

export function attachmentKind(file: File): "image" | "file" {
  return file.type.startsWith("image/") ? "image" : "file";
}

export function rangeStart(range: InboxRange, now = new Date()): Date | null {
  const days = inboxRanges.find((item) => item.id === range)?.days ?? 1;
  if (days == null) {
    return null;
  }
  return new Date(now.getTime() - days * dayMs);
}

export function formatCaptureTime(iso: string): string {
  return new Date(iso).toLocaleString(undefined, {
    month: "short",
    day: "numeric",
    hour: "numeric",
    minute: "2-digit",
  });
}
