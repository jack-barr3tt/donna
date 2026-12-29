import { Link } from "@tanstack/react-router";
import { Alert, Button } from "flowbite-react";
import { useState } from "react";
import { startToolOAuth, type ToolServer } from "../../api/generated";
import { requestError } from "../../api/errors";

export function ToolOutageReview({ servers }: { servers: ToolServer[] }) {
  const [error, setError] = useState("");
  const [connecting, setConnecting] = useState("");

  async function onConnect(name: string) {
    setConnecting(name);
    setError("");
    try {
      const started = await startToolOAuth({ server: name });
      window.location.assign(started.authorization_url);
    } catch (err) {
      setError(requestError(err, "Could not start OAuth."));
      setConnecting("");
    }
  }

  return (
    <article className="border border-[#d7d0c4] bg-[#fffdf8] px-4 py-3">
      <h2 className="mt-0 mb-2 text-[1.2rem]">Tool servers unavailable</h2>
      <p className="mt-0 mb-3">
        Donna has paused processing until every MCP server is available. Restore the servers below,
        or change them in Settings.
      </p>
      <ul className="mt-0 mb-3 grid list-none gap-3 p-0">
        {servers.map((server) => (
          <li key={server.name}>
            <p className="m-0 font-medium">{server.name}</p>
            {server.error ? (
              <Alert className="mt-2" color="failure" role="status">
                {server.error}
              </Alert>
            ) : (
              <p className="mt-1 mb-0 text-sm text-[#5c5348]">This server is not reachable.</p>
            )}
            {server.auth === "oauth" && (!server.token_set || !server.healthy) ? (
              <p className="mt-2 mb-0">
                <Button
                  color="light"
                  type="button"
                  disabled={connecting !== ""}
                  onClick={() => void onConnect(server.name)}
                >
                  Connect
                </Button>
              </p>
            ) : null}
          </li>
        ))}
      </ul>
      <p className="m-0">
        <Link to="/settings/tools" className="underline">
          Open tool settings
        </Link>
      </p>
      {error ? (
        <Alert className="mt-3" color="failure" role="status">
          {error}
        </Alert>
      ) : null}
    </article>
  );
}
