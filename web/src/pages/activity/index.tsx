import { useQueryClient } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { Alert, Button } from "flowbite-react";
import { useState } from "react";
import {
  getListActivityQueryKey,
  getListCapturesQueryKey,
  useListActivity,
  useSyncPush,
  type ActivityCall,
} from "../../api/generated";
import { requestError } from "../../api/errors";
import { useAuth } from "../../components/useAuth";
import { Page } from "../../components/Page";
import { ToolCallCard } from "../../components/ToolCallCard";
import { rejectionMessage } from "../../lib/approvals";
import { isFinalStatus } from "../../lib/inbox";

export function Activity() {
  const { loggedIn } = useAuth();
  const queryClient = useQueryClient();
  const push = useSyncPush();
  const activityQuery = useListActivity({
    query: {
      enabled: loggedIn,
      refetchInterval: 5000,
      refetchOnWindowFocus: true,
    },
  });
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const calls = activityQuery.data ?? [];

  async function undo(call: ActivityCall) {
    setBusy(true);
    setError("");
    try {
      const response = await push.mutateAsync({
        data: {
          ops: [
            {
              op_id: crypto.randomUUID(),
              type: "call.undo",
              client_time: new Date().toISOString(),
              payload: { id: call.id },
            },
          ],
        },
      });
      const rejected = response.results.find((result) => result.status === "rejected");
      if (rejected) {
        throw new Error(rejectionMessage(rejected.reason));
      }
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: getListActivityQueryKey() }),
        queryClient.invalidateQueries({ queryKey: getListCapturesQueryKey() }),
        activityQuery.refetch(),
      ]);
    } catch (err) {
      setError(requestError(err, "Could not start the undo."));
    } finally {
      setBusy(false);
    }
  }

  return (
    <Page>
      <main className="max-w-xl">
        <h1 className="mb-2 text-[1.6rem]">Activity</h1>
        {activityQuery.isPending ? <p>Loading…</p> : null}
        {activityQuery.isError ? (
          <Alert color="failure" role="status">
            {requestError(activityQuery.error, "Could not load activity.")}
          </Alert>
        ) : null}
        {loggedIn && activityQuery.isSuccess && calls.length === 0 ? <p>Donna has not done anything yet.</p> : null}
        <ul className="m-0 grid list-none gap-4 p-0">
          {calls.map((call) => (
            <li key={call.id}>
              <article className="border border-[#d7d0c4] bg-[#fffdf8] px-4 py-3">
                <p className="mt-0 mb-2 whitespace-pre-wrap">{call.capture_body || "(no text)"}</p>
                <p className="mt-0 mb-3 text-sm">
                  <Link to="/captures/$captureId" params={{ captureId: call.capture_id }} className="text-[#1c1915]">
                    Open capture
                  </Link>
                </p>
                <ToolCallCard call={call} />
                {call.status === "done" && isFinalStatus(call.capture_status) ? (
                  <p className="mt-3 mb-0">
                    <Button color="light" type="button" disabled={busy} onClick={() => void undo(call)}>
                      Undo
                    </Button>
                  </p>
                ) : null}
              </article>
            </li>
          ))}
        </ul>
        {error ? (
          <Alert className="mt-4" color="failure" role="status">
            {error}
          </Alert>
        ) : null}
      </main>
    </Page>
  );
}
