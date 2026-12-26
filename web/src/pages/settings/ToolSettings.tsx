import { useQueryClient } from "@tanstack/react-query";
import { Alert, Button } from "flowbite-react";
import { useState } from "react";
import { getListToolsQueryKey, useDeleteToolServer, useListTools, useSetToolRule } from "../../api/generated";
import { requestError } from "../../api/errors";
import { ConfirmModal } from "../../components/ConfirmModal";
import { ToolServerCard } from "./ToolServerCard";
import { ToolWizard } from "./ToolWizard";

export function ToolSettings({
  enabled,
  oauth,
}: {
  enabled: boolean;
  oauth?: "ok" | "error";
}) {
  const queryClient = useQueryClient();
  const tools = useListTools({ query: { enabled } });
  const remove = useDeleteToolServer();
  const setRule = useSetToolRule();
  const [wizard, setWizard] = useState<{ mode: "add" } | { mode: "edit"; name: string } | null>(null);
  const [removing, setRemoving] = useState("");
  const [pendingRemove, setPendingRemove] = useState("");
  const [error, setError] = useState("");

  async function onRule(server: string, tool: string, mode: "auto" | "manual") {
    setError("");
    try {
      await setRule.mutateAsync({ server, tool, data: { mode } });
      await queryClient.invalidateQueries({ queryKey: getListToolsQueryKey() });
    } catch (err) {
      setError(requestError(err, "Could not save the approval rule."));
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
      await queryClient.invalidateQueries({ queryKey: getListToolsQueryKey() });
      if (wizard?.mode === "edit" && wizard.name === name) {
        setWizard(null);
      }
      setPendingRemove("");
    } catch (err) {
      setError(requestError(err, "Could not remove the tool server."));
    } finally {
      setRemoving("");
    }
  }

  if (!enabled) {
    return (
      <section className="mt-10">
        <h2 className="mb-2 text-[1.25rem]">Tools</h2>
        <p>Log in to see tool servers.</p>
      </section>
    );
  }

  return (
    <section className="mt-10">
      <h2 className="mb-2 text-[1.25rem]">Tools</h2>
      <p className="mb-4">
        Add an external MCP server with the setup wizard. Donna's own servers appear here and skip
        the wizard.
      </p>
      {oauth === "ok" ? (
        <Alert className="mb-4" color="success" role="status">
          OAuth connected. Re-open the server to classify any newly discovered tools.
        </Alert>
      ) : null}
      {oauth === "error" ? (
        <Alert className="mb-4" color="failure" role="status">
          OAuth did not finish. Re-open the server and try connecting again.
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
          mode={wizard.mode}
          serverName={wizard.mode === "edit" ? wizard.name : undefined}
          onClose={() => {
            setWizard(null);
            void queryClient.invalidateQueries({ queryKey: getListToolsQueryKey() });
          }}
        />
      ) : (
        <div className="mb-4">
          <Button type="button" onClick={() => setWizard({ mode: "add" })}>
            Add server
          </Button>
        </div>
      )}
      {tools.isLoading ? <p>Loading tools…</p> : null}
      {tools.data && tools.data.length === 0 && !wizard ? (
        <p>No tool servers are configured.</p>
      ) : null}
      {tools.data?.map((server) => (
        <ToolServerCard
          key={server.name}
          server={server}
          removing={removing === server.name}
          onEdit={() => setWizard({ mode: "edit", name: server.name })}
          onRemove={() => setPendingRemove(server.name)}
          ruleBusy={setRule.isPending}
          onRule={(tool, mode) => void onRule(server.name, tool, mode)}
        />
      ))}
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
