import type { AgentRound, Thread, Question } from "../api/generated";
import { openQuestions } from "./questions";

export const replyPrompt = "Reply";

export function isReplyQuestion(question: Question): boolean {
  return question.prompt === replyPrompt;
}

export function replyText(question: Question): string {
  return question.answer?.text?.trim() || "";
}

export function threadBusy(status: string): boolean {
  return (
    status === "received" ||
    status === "awaiting_transcript" ||
    status === "awaiting_attachments" ||
    status === "queued" ||
    status === "thinking" ||
    status === "executing"
  );
}

export function threadCanStop(status: string): boolean {
  return threadBusy(status) && status !== "executing";
}

export function threadStatusLabel(status: string): string {
  switch (status) {
    case "received":
    case "awaiting_transcript":
    case "awaiting_attachments":
    case "queued":
      return "Queued";
    case "thinking":
      return "Thinking";
    case "clarifying":
      return "Asking";
    case "awaiting_approval":
      return "Awaiting approval";
    case "executing":
      return "Executing";
    case "paused":
      return "Paused";
    case "failed":
      return "Failed";
    case "actioned":
      return "Done";
    case "no_action":
      return "Done";
    case "dismissed":
      return "Stopped";
    default:
      return status;
  }
}

export function latestOpenQuestions(thread: Thread): Question[] {
  const rounds = thread.rounds ?? [];
  for (let i = rounds.length - 1; i >= 0; i -= 1) {
    const open = openQuestions(rounds[i]?.questions ?? []);
    if (open.length > 0) {
      return open;
    }
  }
  return [];
}

export function latestAwaitingPlan(thread: Thread): AgentRound | undefined {
  const rounds = thread.rounds ?? [];
  for (let i = rounds.length - 1; i >= 0; i -= 1) {
    const round = rounds[i];
    if (round?.plan?.status === "awaiting_approval") {
      return round;
    }
  }
  return undefined;
}
