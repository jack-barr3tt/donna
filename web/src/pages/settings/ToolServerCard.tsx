import { Alert, Button, ToggleSwitch, Tooltip } from "flowbite-react";
import { HiOutlineCheck, HiOutlineLockClosed, HiOutlineLockOpen, HiOutlineXMark } from "react-icons/hi2";
import type { ToolServer } from "../../api/generated";
import { authLabel, isExternalServer } from "../../lib/tools";
import { ToolAccordion } from "./ToolAccordion";
import { ToolServerAuth } from "./ToolServerAuth";
import { ToolServerUrl } from "./ToolServerUrl";

export function ToolServerCard({
  server,
  busy,
  removing,
  onRemove,
  onConnect,
  onUrl,
  onAuth,
  onTrust,
  onEnabled,
  onAccess,
  onRule,
}: {
  server: ToolServer;
  busy?: boolean;
  removing?: boolean;
  onRemove?: () => void;
  onConnect?: () => void;
  onUrl?: (url: string) => void;
  onAuth?: (patch: {
    auth: "none" | "bearer" | "oauth";
    token?: string;
    client_id?: string;
    client_secret?: string;
  }) => void;
  onTrust?: (trust: "trusted" | "untrusted") => void;
  onEnabled?: (tool: string, enabled: boolean) => void;
  onAccess?: (tool: string, access: "pure" | "impure") => void;
  onRule?: (tool: string, mode: "auto" | "manual") => void;
}) {
  const external = isExternalServer(server);
  const HealthIcon = server.healthy ? HiOutlineCheck : HiOutlineXMark;
  const locked = server.auth === "bearer" || server.auth === "oauth";
  const AuthIcon = locked ? HiOutlineLockClosed : HiOutlineLockOpen;
  const authText = authLabel(server.auth ?? "none");

  return (
    <article className="mb-6 border border-[#d9d0c1] p-3">
      <div className="mb-1 flex items-center gap-2">
        <Tooltip
          content={server.healthy ? "Healthy" : (server.error ?? "Unhealthy")}
          placement="top"
          style="light"
        >
          <button type="button" className="inline-flex items-center border-0 bg-transparent p-0" aria-label={server.healthy ? "Healthy" : "Unhealthy"}>
            <HealthIcon className={`h-5 w-5 ${server.healthy ? "text-[#1c1915]" : "text-[#8b3a3a]"}`} aria-hidden />
          </button>
        </Tooltip>
        <h3 className="m-0 text-[1.1rem]">{server.name}</h3>
        {external ? (
          <Tooltip content={authText} placement="top" style="light">
            <button type="button" className="inline-flex items-center border-0 bg-transparent p-0" aria-label={authText}>
              <AuthIcon className="h-5 w-5 text-[#1c1915]" aria-hidden />
            </button>
          </Tooltip>
        ) : null}
      </div>
      {external && onTrust ? (
        <div className="mb-2">
          <ToggleSwitch
            checked={server.trust === "trusted"}
            disabled={Boolean(busy)}
            label="Trusted"
            onChange={(checked) => onTrust(checked ? "trusted" : "untrusted")}
          />
        </div>
      ) : null}
      {external && server.url && onUrl ? (
        <ToolServerUrl url={server.url} busy={Boolean(busy)} onSave={onUrl} />
      ) : external && server.url ? (
        <p className="mb-2">{server.url}</p>
      ) : null}
      {external && onAuth ? (
        <ToolServerAuth
          key={`${server.name}:${server.auth ?? "none"}:${server.token_set ? "1" : "0"}`}
          server={server}
          busy={Boolean(busy)}
          onSave={onAuth}
        />
      ) : null}
      {server.error ? (
        <Alert className="mb-2" color="failure" role="status">
          {server.error}
        </Alert>
      ) : null}
      {server.note ? <p className="mb-2">{server.note}</p> : null}
      {server.tools.length === 0 ? (
        <p>No tools listed.</p>
      ) : (
        <div className="grid gap-2">
          {[...server.tools]
            .sort((left, right) => {
              if (left.access === right.access) {
                return 0;
              }
              return left.access === "pure" ? -1 : 1;
            })
            .map((tool) => (
              <ToolAccordion
                key={tool.name}
                server={server.name}
                tool={tool}
                busy={Boolean(busy)}
                editable={external}
                onEnabled={onEnabled}
                onAccess={onAccess}
                onRule={onRule}
              />
            ))}
        </div>
      )}
      {external ? (
        <div className="mt-3 flex flex-wrap gap-2.5">
          {server.auth === "oauth" && onConnect && (!server.token_set || !server.healthy) ? (
            <Button color="light" type="button" onClick={onConnect} disabled={busy}>
              Connect
            </Button>
          ) : null}
          <Button color="light" type="button" onClick={onRemove} disabled={removing}>
            Remove
          </Button>
        </div>
      ) : null}
    </article>
  );
}
