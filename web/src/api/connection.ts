import { getHealth, syncPull } from "./generated";
import { isUnauthorized } from "./mutator";
import { hasSession } from "../lib/session";

export type ConnectionResult =
  | { ok: true; message: string }
  | { ok: false; message: string };

export async function testConnection(): Promise<ConnectionResult> {
  if (!hasSession()) {
    return { ok: false, message: "Log in first." };
  }

  try {
    await getHealth();
  } catch {
    return { ok: false, message: "The server did not answer GET /api/health." };
  }

  try {
    await syncPull({ since: 0, limit: 1 });
  } catch (error) {
    if (isUnauthorized(error)) {
      return { ok: false, message: "The session was rejected." };
    }
    return { ok: false, message: "Authenticated request failed." };
  }

  return { ok: true, message: "Connected." };
}
