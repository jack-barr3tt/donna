import { Link, useNavigate, useSearch } from "@tanstack/react-router";
import { useQueryClient } from "@tanstack/react-query";
import { Alert, Button, HRText } from "flowbite-react";
import { useState } from "react";
import type { SaveToolClassification, ToolServer } from "../../api/generated";
import {
  getListToolsQueryKey,
  startToolOAuth,
  useDeleteToolServer,
  useListTools,
  useSetToolRule,
  useUpdateToolServer,
} from "../../api/generated";
import { requestError } from "../../api/errors";
import {
  classificationsFromListed,
  isExternalServer,
  updateFromServer,
} from "../../lib/tools";
import { ConfirmModal } from "../../components/ConfirmModal";
import { ToolServerCard } from "./ToolServerCard";
import { ToolWizard } from "./ToolWizard";

export function SettingsTools() {
  const search = useSearch({ from: "/settings/tools" });
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const tools = useListTools();
  const remove = useDeleteToolServer();
  const setRule = useSetToolRule();
  const update = useUpdateToolServer();
  const [wizard, setWizard] = useState(false);
  const [removing, setRemoving] = useState("");
  const [pendingRemove, setPendingRemove] = useState("");
  const [error, setError] = useState("");
  const busy = setRule.isPending || update.isPending;
  const oauth = search.oauth;

  async function refresh() {
    await queryClient.invalidateQueries({ queryKey: getListToolsQueryKey() });
  }

  async function onRule(server: string, tool: string, mode: "auto" | "manual") {
    setError("");
    try {
      await setRule.mutateAsync({ server, tool, data: { mode } });
      await refresh();
    } catch (err) {
      setError(requestError(err, "Could not save the approval rule."));
    }
  }

  async function onUpdate(
    server: ToolServer,
    patch: {
      url?: string;
      trust?: "trusted" | "untrusted";
      tools?: SaveToolClassification[];
      auth?: "none" | "bearer" | "oauth";
      token?: string;
      client_id?: string;
      client_secret?: string;
    },
    fallback: string,
  ) {
    setError("");
    try {
      await update.mutateAsync({ name: server.name, data: updateFromServer(server, patch) });
      await refresh();
    } catch (err) {
      setError(requestError(err, fallback));
    }
  }

  async function onTool(
    server: ToolServer,
    name: string,
    patch: Partial<SaveToolClassification>,
    fallback: string,
  ) {
    const tools = classificationsFromListed(server.tools).map((tool) =>
      tool.name === name ? { ...tool, ...patch } : tool,
    );
    await onUpdate(server, { tools }, fallback);
  }

  async function onConnect(name: string) {
    setError("");
    try {
      const started = await startToolOAuth({ server: name });
      window.location.assign(started.authorization_url);
    } catch (err) {
      setError(requestError(err, "Could not start OAuth."));
    }
  }

  async function onRemove() {
    const name = pendingRemove;
    if (!name) {
      return;
    }
    setRemoving(name);
    setError("");
    try {
      await remove.mutateAsync({ name });
      await refresh();
      setPendingRemove("");
    } catch (err) {
      setError(requestError(err, "Could not remove the tool server."));
    } finally {
      setRemoving("");
    }
  }

  const servers = tools.data ?? [];
  const thirdPartyServers = servers.filter(isExternalServer);
  const donnaServers = servers.filter((server) => !isExternalServer(server));

  function serverCard(server: ToolServer) {
    const external = isExternalServer(server);
    return (
      <ToolServerCard
        key={server.name}
        server={server}
        busy={busy}
        removing={removing === server.name}
        onRemove={() => setPendingRemove(server.name)}
        onConnect={external ? () => void onConnect(server.name) : undefined}
        onUrl={
          external && server.transport !== "stdio"
            ? (url) => void onUpdate(server, { url }, "Could not save the MCP URL.")
            : undefined
        }
        onAuth={
          external && server.transport !== "stdio"
            ? (patch) => void onUpdate(server, patch, "Could not save the auth method.")
            : undefined
        }
        onTrust={
          external
            ? (trust) => void onUpdate(server, { trust }, "Could not save the trust setting.")
            : undefined
        }
        onEnabled={
          external
            ? (tool, enabled) =>
                void onTool(server, tool, { enabled }, "Could not save whether the tool is enabled.")
            : undefined
        }
        onAccess={
          external
            ? (tool, access) =>
                void onTool(
                  server,
                  tool,
                  { access, approval: toolApproval(server, tool) },
                  "Could not save the tool access.",
                )
            : undefined
        }
        onRule={(tool, mode) => void onRule(server.name, tool, mode)}
      />
    );
  }

  return (
    <section>
      <p className="mb-4">
        Add an external MCP server with the setup wizard, or browse the{" "}
        <Link to="/settings/registry" className="underline">
          MCP Registry
        </Link>
        .
      </p>
      {oauth === "ok" ? (
        <Alert className="mb-4" color="success" role="status">
          OAuth connected. Newly discovered tools appear disabled until you enable them.
        </Alert>
      ) : null}
      {oauth === "error" ? (
        <Alert className="mb-4" color="failure" role="status">
          OAuth did not finish. Use Connect on the server and try again.
        </Alert>
      ) : null}
      {tools.isError ? (
        <Alert className="mb-4" color="failure" role="status">
          {requestError(tools.error, "Could not load tools.")}
        </Alert>
      ) : null}
      {error ? (
        <Alert className="mb-4" color="failure" role="status">
          {error}
        </Alert>
      ) : null}
      {wizard ? (
        <ToolWizard
          onClose={() => {
            setWizard(false);
            void refresh();
          }}
        />
      ) : (
        <div className="mb-4 flex flex-wrap gap-2.5">
          <Button type="button" onClick={() => setWizard(true)}>
            Add server
          </Button>
          <Button color="light" type="button" onClick={() => void navigate({ to: "/settings/registry" })}>
            Browse registry
          </Button>
        </div>
      )}
      {tools.isLoading ? <p>Loading tools…</p> : null}
      {tools.data && tools.data.length === 0 && !wizard ? (
        <p>No tool servers are configured.</p>
      ) : null}
      {thirdPartyServers.length > 0 ? (
        <HRText className="my-6" text="Third-Party Servers" />
      ) : null}
      {thirdPartyServers.map(serverCard)}
      {donnaServers.length > 0 ? <HRText className="my-6" text="Donna Servers" /> : null}
      {donnaServers.map(serverCard)}
      <ConfirmModal
        show={pendingRemove !== ""}
        title="Remove server"
        message={`Remove ${pendingRemove}? Its tools will leave the catalogue.`}
        confirmLabel="Remove"
        busy={removing !== ""}
        onConfirm={() => void onRemove()}
        onClose={() => {
          if (removing === "") {
            setPendingRemove("");
          }
        }}
      />
    </section>
  );
}

function toolApproval(server: ToolServer, name: string): "auto" | "manual" {
  const tool = server.tools.find((item) => item.name === name);
  return tool?.approval === "auto" ? "auto" : "manual";
}
