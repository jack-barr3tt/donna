import { Alert, Button } from "flowbite-react";
import type { ToolServer } from "../../api/generated";
import { authLabel, isExternalServer } from "../../lib/tools";

export function ToolServerCard({
  server,
  onEdit,
  onRemove,
  removing,
}: {
  server: ToolServer;
  onEdit?: () => void;
  onRemove?: () => void;
  removing?: boolean;
}) {
  const external = isExternalServer(server);

  return (
    <article className="mb-6 border border-[#d9d0c1] p-3">
      <h3 className="mb-1 text-[1.1rem]">{server.name}</h3>
      <p className="mb-2">
        {server.healthy ? "Healthy" : "Unhealthy"}
        {server.enabled ? "" : " · disabled"}
        {server.trust ? ` · ${server.trust}` : ""}
        {` · ${authLabel(server.auth)}`}
        {server.token_set ? " · connected" : ""}
      </p>
      {server.url ? <p className="mb-2">{server.url}</p> : null}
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
              {tool.approval_source ? ` (${tool.approval_source})` : ""}
              {tool.description ? ` — ${tool.description}` : ""}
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
      ) : (
        <p className="mt-3 mb-0">Donna's own server. Classification is set in code.</p>
      )}
    </article>
  );
}
