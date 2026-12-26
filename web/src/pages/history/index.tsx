import { useQueryClient } from "@tanstack/react-query";
import { Alert } from "flowbite-react";
import { useState } from "react";
import {
  getGetCaptureQueryKey,
  getListCapturesQueryKey,
  useListCaptures,
  useSyncPush,
  type Capture,
  type ToolCall,
} from "../../api/generated";
import { requestError } from "../../api/errors";
import { useAuth } from "../../components/useAuth";
import { HistoryCaptureCard } from "../../components/HistoryCaptureCard";
import { Page } from "../../components/Page";
import { rejectionMessage } from "../../lib/approvals";
import { isFinalStatus } from "../../lib/inbox";
import { captureDayKey, formatCaptureDay } from "../../lib/history";
import { DayRule } from "./DayRule";

type HistoryDay = {
  day: string;
  label: string;
  captures: Capture[];
};

function groupByDay(captures: Capture[]): HistoryDay[] {
  const groups: HistoryDay[] = [];
  for (const capture of captures) {
    const day = captureDayKey(capture.captured_at, capture.captured_tz);
    const last = groups[groups.length - 1];
    if (!last || last.day !== day) {
      groups.push({
        day,
        label: formatCaptureDay(capture.captured_at, capture.captured_tz),
        captures: [capture],
      });
      continue;
    }
    last.captures.push(capture);
  }
  return groups;
}

export function History() {
  const { loggedIn } = useAuth();
  const queryClient = useQueryClient();
  const push = useSyncPush();
  const capturesQuery = useListCaptures(undefined, {
    query: {
      enabled: loggedIn,
      refetchInterval: 5000,
      refetchOnWindowFocus: true,
    },
  });
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const captures = [...(capturesQuery.data ?? [])].filter((capture) => isFinalStatus(capture.status)).reverse();
  const days = groupByDay(captures);

  async function undo(call: ToolCall) {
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
        queryClient.invalidateQueries({ queryKey: getListCapturesQueryKey() }),
        queryClient.invalidateQueries({ queryKey: getGetCaptureQueryKey(call.capture_id) }),
        capturesQuery.refetch(),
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
        <h1 className="mb-2 text-[1.6rem]">History</h1>
        {capturesQuery.isPending ? <p>Loading…</p> : null}
        {capturesQuery.isError ? (
          <Alert color="failure" role="status">
            {requestError(capturesQuery.error, "Could not load history.")}
          </Alert>
        ) : null}
        {loggedIn && capturesQuery.isSuccess && captures.length === 0 ? <p>No resolved captures yet.</p> : null}
        {days.map((group) => (
          <section key={group.day} className="mb-6">
            <DayRule label={group.label} />
            <ul className="m-0 grid list-none gap-4 p-0">
              {group.captures.map((capture) => (
                <li key={capture.id}>
                  <HistoryCaptureCard capture={capture} busy={busy} onUndo={(call) => void undo(call)} />
                </li>
              ))}
            </ul>
          </section>
        ))}
        {error ? (
          <Alert className="mt-4" color="failure" role="status">
            {error}
          </Alert>
        ) : null}
      </main>
    </Page>
  );
}
