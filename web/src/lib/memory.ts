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

const tagColors = ["#6b4c3b", "#3f5d4c", "#3d5368", "#6a4554", "#5a5340", "#3f5c63", "#54486a"];

export function tagColor(tag: string): string {
  let hash = 0;
  for (const char of tag) {
    hash = (hash * 31 + char.charCodeAt(0)) >>> 0;
  }

  return tagColors[hash % tagColors.length];
}

export function linkedFromMemory(
  memoryId: string,
  link: { from_id: string; to_id: string; relation: string; content: string },
): string {
  if (link.from_id === memoryId) {
    return `${link.relation} → ${link.content}`;
  }

  return `← ${link.relation} ${link.content}`;
}
