import { Button } from "flowbite-react";
import { useState } from "react";
import type { RegistryServer } from "../../api/generated";

export function RegistryResult({
  server,
  adding,
  onAdd,
}: {
  server: RegistryServer;
  adding?: boolean;
  onAdd: () => void;
}) {
  const title = server.title?.trim() || server.name;
  const [iconFailed, setIconFailed] = useState(false);
  const iconUrl = !iconFailed ? server.icon_url : undefined;
  const listingUrl = server.listing_url;

  return (
    <article className="relative flex h-full flex-col border border-[#d7d0c4] bg-white px-4 py-3">
      {server.installable ? (
        <div className="absolute top-2 right-2">
          <Button type="button" size="sm" disabled={adding} onClick={onAdd}>
            Add
          </Button>
        </div>
      ) : null}
      <div className={`mb-2 flex min-w-0 items-start gap-2.5 ${server.installable ? "pr-16" : ""}`}>
        {iconUrl ? (
          <img
            src={iconUrl}
            alt=""
            className="mt-0.5 h-10 w-10 shrink-0 object-contain"
            onError={() => setIconFailed(true)}
          />
        ) : null}
        <div className="min-w-0">
          <h4 className="mb-1 min-w-0 wrap-break-word text-[1.05rem]">
            {listingUrl ? (
              <a href={listingUrl} target="_blank" rel="noreferrer" className="underline">
                {title}
              </a>
            ) : (
              title
            )}
          </h4>
          <p className="m-0 min-w-0 wrap-break-word text-sm text-[#5c5348]">{server.name}</p>
        </div>
      </div>
      {server.description ? <p className="mb-2">{server.description}</p> : null}
      {server.installable ? null : (
        <p className="mt-auto mb-0">{server.reason ?? "Donna cannot add this server."}</p>
      )}
    </article>
  );
}
