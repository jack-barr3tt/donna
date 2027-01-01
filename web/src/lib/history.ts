import type { Thread, Question, ToolCall } from "../api/generated";

export type HistoryEvent =
  | { kind: "question"; id: string; title: string; question: Question }
  | { kind: "call"; id: string; title: string; call: ToolCall };

export function historyEvents(thread: Thread): HistoryEvent[] {
  const events: HistoryEvent[] = [];
  for (const message of thread.messages) {
    for (const question of message.questions ?? []) {
      events.push({
        kind: "question",
        id: question.id,
        title: question.prompt,
        question,
      });
    }
    for (const call of message.calls ?? []) {
      events.push({
        kind: "call",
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

function shiftDayKey(key: string, days: number): string {
  const [year, month, day] = key.split("-").map(Number);
  const date = new Date(Date.UTC(year, month - 1, day + days));
  const y = date.getUTCFullYear();
  const m = String(date.getUTCMonth() + 1).padStart(2, "0");
  const d = String(date.getUTCDate()).padStart(2, "0");
  return `${y}-${m}-${d}`;
}

function mondayOfWeek(key: string): string {
  const [year, month, day] = key.split("-").map(Number);
  const weekday = new Date(Date.UTC(year, month - 1, day)).getUTCDay();
  const offset = weekday === 0 ? 6 : weekday - 1;
  return shiftDayKey(key, -offset);
}

export function formatCaptureDay(capturedAt: string, timeZone: string, now = new Date()): string {
  const date = new Date(capturedAt);
  if (Number.isNaN(date.getTime())) {
    return capturedAt;
  }

  const key = captureDayKey(capturedAt, timeZone);
  const today = captureDayKey(now.toISOString(), timeZone);
  if (key === today) {
    return "Today";
  }
  if (key === shiftDayKey(today, -1)) {
    return "Yesterday";
  }
  if (key >= mondayOfWeek(today) && key < today) {
    return new Intl.DateTimeFormat("en-GB", {
      timeZone,
      weekday: "long",
    }).format(date);
  }

  const [year, month, day] = key.split("-");
  return `${day}/${month}/${year}`;
}

