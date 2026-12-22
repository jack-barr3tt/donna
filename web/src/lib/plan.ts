import type { TriageRoundPlan } from "../api/generated";

const actionStatusLabels: Record<string, string> = {
  proposed: "Proposed",
  approved: "Approved",
  rejected: "Rejected",
  cancelled: "Cancelled",
  executing: "Executing",
  done: "Done",
  failed: "Failed",
  undone: "Undone",
};

const outcomeLabels: Record<string, string> = {
  executed: "Executed",
  awaiting_approval: "Needs approval",
  clarifying: "Needs answer",
  invalid: "Invalid",
  no_action: "No action",
};

export function planField(plan: TriageRoundPlan | undefined, key: string): string {
  if (!plan) {
    return "";
  }
  const value = plan[key];
  return typeof value === "string" ? value.trim() : "";
}

export function actionStatusLabel(status: string): string {
  return actionStatusLabels[status] ?? status;
}

export function outcomeLabel(outcome: string): string {
  return outcomeLabels[outcome] ?? outcome;
}

export function safeHttpUrl(value: string | undefined): string {
  if (!value) {
    return "";
  }
  try {
    const url = new URL(value, window.location.origin);
    if (url.protocol === "http:" || url.protocol === "https:") {
      return url.href;
    }
  } catch {
    return "";
  }
  return "";
}
