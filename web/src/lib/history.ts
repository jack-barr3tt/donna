import type { Capture, Clarification, ToolCall } from "../api/generated";

export type HistoryEvent =
  | { kind: "clarification"; id: string; title: string; question: Clarification }
  | { kind: "approval"; id: string; title: string; call: ToolCall };

export function historyEvents(capture: Capture): HistoryEvent[] {
  const events: HistoryEvent[] = [];
  for (const round of capture.rounds) {
    for (const question of round.questions) {
      events.push({
        kind: "clarification",
        id: question.id,
        title: question.prompt,
        question,
      });
    }
    for (const call of round.plan?.calls ?? []) {
      events.push({
        kind: "approval",
        id: call.id,
        title: call.summary || `${call.server}.${call.tool}`,
        call,
      });
    }
  }
  return events;
}

export function captureDayKey(capturedAt: string, timeZone: string): string {
  const date = new Date(capturedAt);
  if (Number.isNaN(date.getTime())) {
    return capturedAt;
  }
  return new Intl.DateTimeFormat("en-CA", {
    timeZone,
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
  }).format(date);
}

export function formatCaptureDay(capturedAt: string, timeZone: string): string {
  const date = new Date(capturedAt);
  if (Number.isNaN(date.getTime())) {
    return capturedAt;
  }
  return new Intl.DateTimeFormat(undefined, {
    timeZone,
    weekday: "long",
    day: "numeric",
    month: "long",
    year: "numeric",
  }).format(date);
}

export function formatCaptureDateTime(capturedAt: string, timeZone: string): string {
  const date = new Date(capturedAt);
  if (Number.isNaN(date.getTime())) {
    return capturedAt;
  }
  return new Intl.DateTimeFormat(undefined, {
    timeZone,
    dateStyle: "medium",
    timeStyle: "short",
  }).format(date);
}
