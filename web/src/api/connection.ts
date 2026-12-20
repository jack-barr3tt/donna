import { getHealth, syncPull } from "./generated";
import { isUnauthorized } from "./mutator";
import { loadSettings } from "../lib/settings";

export type ConnectionResult =
  | { ok: true; message: string }
  | { ok: false; message: string };

export async function testConnection(): Promise<ConnectionResult> {
  const settings = loadSettings();
  if (!settings.apiKey) {
    return { ok: false, message: "Save an API key first." };
  }

  try {
    await getHealth();
  } catch {
    return { ok: false, message: "The server did not answer GET /health." };
  }

  try {
    await syncPull({ since: 0, limit: 1 });
  } catch (error) {
    if (isUnauthorized(error)) {
      return { ok: false, message: "The API key was rejected." };
    }
    return { ok: false, message: "Authenticated request failed." };
  }

  return { ok: true, message: "Connected. The API key works." };
}
