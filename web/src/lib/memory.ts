export function memoryRejection(reason: string | undefined): string {
  switch (reason) {
    case "unknown_reference":
      return "This memory was not found.";
    case "validation":
      return "The request was invalid.";
    default:
      return reason ? `The server rejected the change (${reason}).` : "The server rejected the change.";
  }
}

export function parseTags(raw: string): string[] {
  return raw
    .split(",")
    .map((tag) => tag.trim())
    .filter((tag) => tag !== "");
}
