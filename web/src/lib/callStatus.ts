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

export function callStatusLabel(status: string): string {
  return callStatusLabels[status] ?? status;
}
