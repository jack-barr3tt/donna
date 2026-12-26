const finalStatuses = new Set(["actioned", "no_action", "dismissed"]);

export function isFinalStatus(status: string): boolean {
  return finalStatuses.has(status);
}

export function capturedTimeZone(): string {
  return Intl.DateTimeFormat().resolvedOptions().timeZone;
}
