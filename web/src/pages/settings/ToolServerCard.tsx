import { Alert, Button, Tooltip } from "flowbite-react";
import { HiOutlineCheck, HiOutlineXMark } from "react-icons/hi2";
import type { ToolServer } from "../../api/generated";
import { authLabel, isExternalServer } from "../../lib/tools";
import { ToolRuleSelect } from "./ToolRuleSelect";

export function ToolServerCard({
  server,
  onEdit,
  onRemove,
  removing,
  ruleBusy,
  onRule,
}: {
  server: ToolServer;
  onEdit?: () => void;
  onRemove?: () => void;
  removing?: boolean;
  ruleBusy?: boolean;
  onRule?: (tool: string, mode: "auto" | "manual") => void;
}) {
  const external = isExternalServer(server);
  const HealthIcon = server.healthy ? HiOutlineCheck : HiOutlineXMark;

  return (
    <article className="mb-6 border border-[#d9d0c1] p-3">
      <div className="mb-1 flex items-center gap-2">
        <Tooltip
          content={server.healthy ? "Healthy" : (server.error ?? "Unhealthy")}
          placement="top"
          style="light"
        >
          <button type="button" className="inline-flex border-0 bg-transparent p-0" aria-label={server.healthy ? "Healthy" : "Unhealthy"}>
            <HealthIcon className={`h-5 w-5 ${server.healthy ? "text-[#1c1915]" : "text-[#8b3a3a]"}`} aria-hidden />
          </button>
        </Tooltip>
        <h3 className="m-0 text-[1.1rem]">{server.name}</h3>
      </div>
      {!server.enabled || external ? (
        <p className="mb-2">
          {[
            !server.enabled ? "disabled" : "",
            external ? server.trust : "",
            external && server.auth ? authLabel(server.auth) : "",
            external && server.token_set ? "connected" : "",
          ]
            .filter(Boolean)
            .join(" · ")}
        </p>
      ) : null}
      {external && server.url ? <p className="mb-2">{server.url}</p> : null}
      {server.error ? (
        <Alert className="mb-2" color="failure" role="status">
          {server.error}
        </Alert>
      ) : null}
      {server.note ? <p className="mb-2">{server.note}</p> : null}
      {server.tools.length === 0 ? (
        <p>No tools listed.</p>
      ) : (
        <ul className="grid gap-2">
          {server.tools.map((tool) => (
            <li key={tool.name}>
              <strong>{tool.name}</strong>
              {tool.enabled ? "" : " · disabled"}
              {` · ${tool.access}`}
              {tool.approval ? ` · ${tool.approval}` : ""}
              {tool.description ? ` — ${tool.description}` : ""}
              {onRule ? (
                <ToolRuleSelect
                  server={server.name}
                  tool={tool}
                  busy={Boolean(ruleBusy)}
                  onChange={(mode) => onRule(tool.name, mode)}
                />
              ) : null}
            </li>
          ))}
        </ul>
      )}
      {external ? (
        <div className="mt-3 flex flex-wrap gap-2.5">
          <Button color="light" type="button" onClick={onEdit}>
            Edit
          </Button>
          <Button color="light" type="button" onClick={onRemove} disabled={removing}>
            Remove
          </Button>
        </div>
      ) : null}
    </article>
  );
}
