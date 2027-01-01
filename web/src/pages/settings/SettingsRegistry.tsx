import { useNavigate } from "@tanstack/react-router";
import { useState } from "react";
import type { RegistryRemote, RegistryServer, ToolEnvVar } from "../../api/generated";
import { suggestRegistryServerName } from "../../lib/tools";
import { RegistryBrowse } from "./RegistryBrowse";
import { ToolWizard, type ToolWizardPrefill } from "./ToolWizard";

export function SettingsRegistry() {
  const navigate = useNavigate();
  const [prefill, setPrefill] = useState<ToolWizardPrefill | undefined>();

  if (prefill) {
    return (
      <ToolWizard
        prefill={prefill}
        onClose={() => setPrefill(undefined)}
        onSaved={() => {
          void navigate({ to: "/settings/tools" });
        }}
      />
    );
  }

  return (
    <RegistryBrowse
      onAddRemote={({ server, remote, url }) => {
        setPrefill(remotePrefill(server, remote, url));
      }}
      onAddLocal={({ server, command, args, env }) => {
        setPrefill(localPrefill(server, command, args, env));
      }}
    />
  );
}

function remotePrefill(
  server: RegistryServer,
  remote: RegistryRemote,
  url: string,
): ToolWizardPrefill {
  return {
    name: suggestRegistryServerName(server.name),
    url,
    transport: remote.type === "sse" ? "sse" : "streamable-http",
    note: server.description ?? "",
    template: server.name,
    preferBearer: remote.bearer,
    tokenHint: remote.bearer_hint,
  };
}

function localPrefill(
  server: RegistryServer,
  command: string,
  args: string[],
  env: ToolEnvVar[],
): ToolWizardPrefill {
  return {
    name: suggestRegistryServerName(server.name),
    transport: "stdio",
    command,
    args,
    env,
    note: server.description ?? "",
    template: server.name,
  };
}
