export function capturedTimeZone(): string {
  return Intl.DateTimeFormat().resolvedOptions().timeZone;
}
