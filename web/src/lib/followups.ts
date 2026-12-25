export function followupRejection(reason: string | undefined): string {
  switch (reason) {
    case "invalid_state":
      return "This follow-up has already fired.";
    case "unknown_reference":
      return "This follow-up was not found.";
    case "validation":
      return "The request was invalid.";
    default:
      return reason ? `The server rejected the change (${reason}).` : "The server rejected the change.";
  }
}

export function formatFollowupTime(value: string): string {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) {
    return value;
  }
  return date.toLocaleString();
}
