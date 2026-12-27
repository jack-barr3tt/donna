import { ClipboardWithIconText } from "flowbite-react";
import { useGetOAuthClientMetadata } from "../../api/generated";

export function OAuthCallbackUrl({
  hint = "Add this redirect URI to the OAuth client used to connect a tool server.",
}: {
  hint?: string;
}) {
  const metadata = useGetOAuthClientMetadata();
  const url = metadata.data?.redirect_uris[0] ?? "";

  return (
    <div className="grid gap-1.5">
      <p className="m-0">OAuth callback URL</p>
      <p className="m-0 text-[#5c5348]">{hint}</p>
      {metadata.isError ? (
        <p className="m-0" role="status">
          Could not load the callback URL.
        </p>
      ) : (
        <p className="m-0 flex flex-wrap items-center gap-2">
          <code className="min-w-0 break-all">{url || "Loading…"}</code>
          <ClipboardWithIconText
            type="button"
            valueToCopy={url}
            disabled={!url}
            aria-label="Copy callback URL"
          />
        </p>
      )}
    </div>
  );
}
