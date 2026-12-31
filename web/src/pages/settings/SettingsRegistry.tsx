import { useNavigate } from "@tanstack/react-router";
import { useState } from "react";
import type { RegistryRemote, RegistryServer } from "../../api/generated";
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
      onAdd={({ server, remote, url }) => {
        setPrefill(registryPrefill(server, remote, url));
      }}
    />
  );
}

function registryPrefill(
  server: RegistryServer,
  remote: RegistryRemote,
  url: string,
): ToolWizardPrefill {
  return {
    name: suggestRegistryServerName(server.name),
    url,
    note: server.description ?? "",
    template: server.name,
    preferBearer: remote.bearer,
    tokenHint: remote.bearer_hint,
  };
}
