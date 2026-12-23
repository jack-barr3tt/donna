import { Link } from "@tanstack/react-router";
import { Alert } from "flowbite-react";
import { useListCaptures } from "../../api/generated";
import { requestError } from "../../api/errors";
import { Page } from "../../components/Page";
import { formatCaptureTime } from "../../lib/inbox";
import { loadSettings } from "../../lib/settings";

export function Clarifications() {
  const hasKey = Boolean(loadSettings().apiKey);
  const capturesQuery = useListCaptures(undefined, {
    query: {
      enabled: hasKey,
      refetchInterval: 5000,
      refetchOnWindowFocus: true,
    },
  });
  const captures = (capturesQuery.data ?? []).filter((capture) => capture.status === "clarifying");

  return (
    <Page>
      <main className="max-w-xl">
        <h1 className="mb-2 text-[1.6rem]">Clarifications</h1>
        {!hasKey ? (
          <Alert color="failure" role="status">
            Save a device API key on Settings first.
          </Alert>
        ) : null}
        {capturesQuery.isPending ? <p>Loading…</p> : null}
        {capturesQuery.isError ? (
          <Alert color="failure" role="status">
            {requestError(capturesQuery.error, "Could not load clarifications.")}
          </Alert>
        ) : null}
        {hasKey && capturesQuery.isSuccess && captures.length === 0 ? <p>No captures need an answer.</p> : null}
        <ul className="m-0 grid list-none gap-3 p-0">
          {captures.map((capture) => (
            <li key={capture.id}>
              <Link
                to="/clarifications/$captureId"
                params={{ captureId: capture.id }}
                className="block border border-[#d7d0c4] bg-[#fffdf8] px-4 py-3 text-inherit no-underline hover:bg-[#efeae1]"
              >
                <p className="m-0 whitespace-pre-wrap">{capture.body || "(no text)"}</p>
                <p className="mt-1 mb-0 text-sm text-[#5c5348]">{formatCaptureTime(capture.captured_at)}</p>
              </Link>
            </li>
          ))}
        </ul>
      </main>
    </Page>
  );
}
