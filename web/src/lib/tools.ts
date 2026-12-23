import type { ProbeTool, SaveToolClassification, ToolInfo } from "../api/generated";

export type ToolAuth = "none" | "bearer" | "oauth";
export type ToolTrust = "trusted" | "untrusted";
export type ToolAccess = "pure" | "impure";
export type ToolApproval = "auto" | "manual";

export type ToolDraft = {
  name: string;
  description: string;
  access: ToolAccess;
  approval: ToolApproval;
  enabled: boolean;
  inputSchema?: Record<string, unknown>;
  newlyDiscovered: boolean;
};

const namePattern = /^[a-z][a-z0-9_-]{0,63}$/;

export function isExternalServer(server: { url?: string }): boolean {
  return Boolean(server.url);
}

export function isServerName(name: string): boolean {
  return namePattern.test(name);
}

export function suggestServerName(rawURL: string): string {
  try {
    const host = new URL(rawURL).hostname.replace(/^www\./, "");
    const base = (host.split(".")[0] ?? "server")
      .toLowerCase()
      .replace(/[^a-z0-9_-]/g, "")
      .replace(/^[^a-z]+/, "");
    return isServerName(base) ? base : "server";
  } catch {
    return "";
  }
}

export function sendsFreeText(schema?: Record<string, unknown>): boolean {
  if (!schema) {
    return false;
  }
  const properties = schema.properties;
  if (!properties || typeof properties !== "object") {
    return false;
  }
  for (const value of Object.values(properties as Record<string, unknown>)) {
    if (!value || typeof value !== "object") {
      continue;
    }
    const property = value as Record<string, unknown>;
    if (property.type === "string") {
      return true;
    }
    if (Array.isArray(property.type) && property.type.includes("string")) {
      return true;
    }
  }
  return false;
}

export function leakSuggestion(trust: ToolTrust, schema?: Record<string, unknown>): string | null {
  if (trust !== "untrusted" || !sendsFreeText(schema)) {
    return null;
  }
  return "Suggested impure: this tool sends free text to an untrusted server.";
}

export function draftsFromProbe(tools: ProbeTool[]): ToolDraft[] {
  return tools.map((tool) => ({
    name: tool.name,
    description: tool.description ?? "",
    access: "impure" as const,
    approval: "manual" as const,
    enabled: true,
    inputSchema: tool.input_schema,
    newlyDiscovered: false,
  }));
}

export function draftsFromSaved(
  saved: SaveToolClassification[],
  listed: ToolInfo[],
): ToolDraft[] {
  const listedByName = new Map(listed.map((tool) => [tool.name, tool]));
  const seen = new Set<string>();
  const drafts: ToolDraft[] = [];

  for (const tool of saved) {
    seen.add(tool.name);
    const live = listedByName.get(tool.name);
    drafts.push({
      name: tool.name,
      description: live?.description ?? "",
      access: tool.access ?? "impure",
      approval: tool.approval ?? "manual",
      enabled: tool.enabled ?? false,
      newlyDiscovered: false,
    });
  }

  for (const tool of listed) {
    if (seen.has(tool.name)) {
      continue;
    }
    drafts.push({
      name: tool.name,
      description: tool.description ?? "",
      access: tool.access,
      approval: tool.approval ?? "manual",
      enabled: false,
      newlyDiscovered: true,
    });
  }

  return drafts.sort((a, b) => a.name.localeCompare(b.name));
}

export function classificationsFromDrafts(tools: ToolDraft[]): SaveToolClassification[] {
  return tools.map((tool) => ({
    name: tool.name,
    access: tool.access,
    approval: tool.access === "impure" ? tool.approval : "manual",
    enabled: tool.enabled,
  }));
}

export function authLabel(auth?: string): string {
  switch (auth) {
    case "bearer":
      return "bearer token";
    case "oauth":
      return "OAuth";
    case "none":
      return "no auth";
    default:
      return "own server";
  }
}
