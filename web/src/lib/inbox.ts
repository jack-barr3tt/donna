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
