export function rejectionMessage(reason: string | undefined): string {
  switch (reason) {
    case "invalid_state":
      return "This call can no longer be decided.";
    case "unknown_reference":
      return "This call was not found.";
    case "validation":
      return "The request was invalid.";
    default:
      return reason ? `The server rejected the change (${reason}).` : "The server rejected the change.";
  }
}

export function proposedCalls<T extends { status: string }>(calls: T[]): T[] {
  return calls.filter((call) => call.status === "proposed");
}
