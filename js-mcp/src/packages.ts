import { readFileSync } from "node:fs";
import { join } from "node:path";

export type ScriptPackage = {
  name: string;
  version: string;
  description: string;
};

const allowed = [
  { name: "date-fns", description: "Date arithmetic and formatting." },
  { name: "@date-fns/tz", description: "Time zones. Exports TZDate and tz." },
] as const;

export const allowedPackageNames = new Set<string>(allowed.map((item) => item.name));

export function listPackages(root: string): ScriptPackage[] {
  return allowed.map((item) => ({
    name: item.name,
    version: packageVersion(root, item.name),
    description: item.description,
  }));
}

export function packageName(specifier: string): string {
  if (specifier.startsWith("@")) {
    const [scope, name] = specifier.split("/");
    return name ? `${scope}/${name}` : specifier;
  }

  return specifier.split("/")[0] ?? specifier;
}

function packageVersion(root: string, name: string): string {
  const raw = readFileSync(join(root, "node_modules", name, "package.json"), "utf8");
  const parsed = JSON.parse(raw) as { version?: unknown };
  return typeof parsed.version === "string" ? parsed.version : "";
}
