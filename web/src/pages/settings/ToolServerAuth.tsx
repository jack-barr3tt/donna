import { Button } from "flowbite-react";
import { useState } from "react";
import type { ToolServer } from "../../api/generated";
import { parseToolAuth, type ToolAuth } from "../../lib/tools";
import { ToolAuthFields } from "./ToolAuthFields";

export function ToolServerAuth({
  server,
  busy,
  onSave,
}: {
  server: ToolServer;
  busy: boolean;
  onSave: (patch: {
    auth: ToolAuth;
    token?: string;
    client_id?: string;
    client_secret?: string;
  }) => void;
}) {
  const savedAuth = parseToolAuth(server.auth ?? "none");
  const [auth, setAuth] = useState<ToolAuth>(savedAuth);
  const [token, setToken] = useState("");
  const [clientId, setClientId] = useState("");
  const [clientSecret, setClientSecret] = useState("");
  const [error, setError] = useState("");

  const dirty =
    auth !== savedAuth || token.trim() !== "" || clientId.trim() !== "" || clientSecret.trim() !== "";

  function save() {
    if (auth === "bearer" && !token.trim() && (savedAuth !== "bearer" || !server.token_set)) {
      setError("Enter the bearer token.");
      return;
    }
    setError("");
    onSave({
      auth,
      ...(auth === "bearer" && token.trim() ? { token: token.trim() } : {}),
      ...(auth === "oauth" && clientId.trim() ? { client_id: clientId.trim() } : {}),
      ...(auth === "oauth" && clientSecret.trim() ? { client_secret: clientSecret.trim() } : {}),
    });
  }

  return (
    <div className="mb-3 grid gap-3.5">
      <ToolAuthFields
        idPrefix={`server-${server.name}-`}
        auth={auth}
        token={token}
        clientId={clientId}
        clientSecret={clientSecret}
        tokenHint={
          savedAuth === "bearer" && server.token_set
            ? "Leave the token blank to keep the stored token."
            : undefined
        }
        disabled={busy}
        onAuth={setAuth}
        onToken={setToken}
        onClientId={setClientId}
        onClientSecret={setClientSecret}
      />
      {error ? (
        <p className="m-0" role="status">
          {error}
        </p>
      ) : null}
      {dirty ? (
        <div>
          <Button type="button" onClick={save} disabled={busy}>
            Save auth
          </Button>
        </div>
      ) : null}
    </div>
  );
}
