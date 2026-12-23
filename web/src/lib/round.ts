const callStatusLabels: Record<string, string> = {
  proposed: "Proposed",
  approved: "Approved",
  rejected: "Rejected",
  cancelled: "Cancelled",
  executing: "Executing",
  done: "Done",
  failed: "Failed",
  unknown: "Unknown",
};

const outcomeLabels: Record<string, string> = {
  plan: "Plan",
  questions: "Needs answer",
  done: "Done",
  invalid: "Invalid",
};

export function callStatusLabel(status: string): string {
  return callStatusLabels[status] ?? status;
}

export function outcomeLabel(outcome: string): string {
  return outcomeLabels[outcome] ?? outcome;
}
