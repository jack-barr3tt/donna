import { Alert } from "flowbite-react";
import { useListTools } from "../../api/generated";
import { requestError } from "../../api/errors";

export function ToolSettings({ enabled }: { enabled: boolean }) {
  const tools = useListTools({ query: { enabled } });

  if (!enabled) {
    return (
      <section className="mt-10">
        <h2 className="mb-2 text-[1.25rem]">Tools</h2>
        <p>Save a device API key to see tool servers.</p>
      </section>
    );
  }

  return (
    <section className="mt-10">
      <h2 className="mb-2 text-[1.25rem]">Tools</h2>
      <p className="mb-4">
        Servers and allow-listed tools from the catalogue. This list is
        read-only.
      </p>
      {tools.isError ? (
        <Alert className="mb-4" color="failure" role="status">
          {requestError(tools.error, "Could not load tools.")}
        </Alert>
      ) : null}
      {tools.isLoading ? <p>Loading tools…</p> : null}
      {tools.data && tools.data.length === 0 ? (
        <p>No tool servers are configured.</p>
      ) : null}
      {tools.data?.map((server) => (
        <article key={server.name} className="mb-6 border border-[#d9d0c1] p-3">
          <h3 className="mb-1 text-[1.1rem]">{server.name}</h3>
          <p className="mb-2">
            {server.healthy ? "Healthy" : "Unhealthy"}
            {server.enabled ? "" : " · disabled"}
            {server.trust ? ` · ${server.trust}` : ""}
          </p>
          {server.error ? (
            <Alert className="mb-2" color="failure" role="status">
              {server.error}
            </Alert>
          ) : null}
          {server.note ? <p className="mb-2">{server.note}</p> : null}
          {server.tools.length === 0 ? (
            <p>No allow-listed tools.</p>
          ) : (
            <ul className="grid gap-2">
              {server.tools.map((tool) => (
                <li key={tool.name}>
                  <strong>{tool.name}</strong>
                  {` · ${tool.access}`}
                  {tool.approval ? ` · ${tool.approval}` : ""}
                  {tool.approval_source ? ` (${tool.approval_source})` : ""}
                  {tool.description ? ` — ${tool.description}` : ""}
                </li>
              ))}
            </ul>
          )}
        </article>
      ))}
    </section>
  );
}
