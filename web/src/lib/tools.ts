import type {
  ProbeTool,
  SaveToolClassification,
  ToolInfo,
  ToolServer,
  UpdateToolServerRequest,
} from "../api/generated";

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

export function isExternalServer(server: { own: boolean }): boolean {
  return !server.own;
}

export function isServerName(name: string): boolean {
  return namePattern.test(name);
}

export function suggestRegistryServerName(registryName: string): string {
  const last = registryName.split("/").pop() ?? registryName;
  const base = last
    .toLowerCase()
    .replace(/[^a-z0-9_-]/g, "")
    .replace(/^[^a-z]+/, "");
  return isServerName(base) ? base : "server";
}

export function fillRemoteURL(rawURL: string, values: Record<string, string>): string {
  return rawURL.replace(/\{([a-zA-Z_][a-zA-Z0-9_]*)\}/g, (match, name: string) => {
    const value = values[name];
    return value === undefined || value === "" ? match : value;
  });
}

export function remoteURLReady(rawURL: string): boolean {
  return !/\{[a-zA-Z_][a-zA-Z0-9_]*\}/.test(rawURL);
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

export function classificationsFromDrafts(tools: ToolDraft[]): SaveToolClassification[] {
  return tools.map((tool) => ({
    name: tool.name,
    access: tool.access,
    approval: tool.access === "impure" ? tool.approval : "manual",
    enabled: tool.enabled,
  }));
}

export function classificationsFromListed(tools: ToolInfo[]): SaveToolClassification[] {
  return tools.map((tool) => ({
    name: tool.name,
    access: tool.access,
    approval: tool.approval ?? "manual",
    enabled: tool.enabled,
  }));
}

export function parseToolAuth(auth?: string): ToolAuth {
  if (auth === "bearer" || auth === "oauth") {
    return auth;
  }
  return "none";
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

export function updateFromServer(
  server: ToolServer,
  patch: {
    url?: string;
    trust?: ToolTrust;
    tools?: SaveToolClassification[];
    auth?: ToolAuth;
    token?: string;
    client_id?: string;
    client_secret?: string;
  } = {},
): UpdateToolServerRequest {
  return {
    url: patch.url ?? server.url ?? "",
    transport: server.transport,
    command: server.command,
    args: server.args,
    env: server.env,
    auth: patch.auth ?? server.auth,
    trust: patch.trust ?? server.trust,
    note: server.note ?? "",
    ...(patch.token ? { token: patch.token } : {}),
    ...(patch.client_id ? { client_id: patch.client_id } : {}),
    ...(patch.client_secret ? { client_secret: patch.client_secret } : {}),
    ...(patch.tools ? { tools: patch.tools } : {}),
    ...(server.template ? { template: server.template } : {}),
  };
}
