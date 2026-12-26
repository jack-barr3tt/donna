import { useQueryClient } from "@tanstack/react-query";
import { useParams } from "@tanstack/react-router";
import { Alert, Button, Label, Textarea } from "flowbite-react";
import { useState, type SubmitEvent } from "react";
import {
  getGetCaptureQueryKey,
  getListCapturesQueryKey,
  getListPlansQueryKey,
  useGetCapture,
  useSyncPush,
  type ToolCall,
} from "../../api/generated";
import { requestError } from "../../api/errors";
import { HistoryCaptureCard } from "../../components/HistoryCaptureCard";
import { useAuth } from "../../components/useAuth";
import { Page } from "../../components/Page";
import { rejectionMessage } from "../../lib/approvals";
import { isFinalStatus } from "../../lib/inbox";

export function CaptureDetail() {
  const { captureId } = useParams({ from: "/captures/$captureId" });
  const queryClient = useQueryClient();
  const push = useSyncPush();
  const { loggedIn } = useAuth();
  const captureQuery = useGetCapture(captureId, {
    query: {
      enabled: loggedIn,
      refetchInterval: 5000,
      refetchOnWindowFocus: true,
    },
  });
  const [note, setNote] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  const capture = captureQuery.data;

  async function refresh() {
    await Promise.all([
      queryClient.invalidateQueries({ queryKey: getListCapturesQueryKey() }),
      queryClient.invalidateQueries({ queryKey: getListPlansQueryKey() }),
      queryClient.invalidateQueries({ queryKey: getGetCaptureQueryKey(captureId) }),
      captureQuery.refetch(),
    ]);
  }

  async function runOps(
    ops: {
      type: "capture.dismiss" | "capture.requeue" | "call.undo";
      payload: { id: string; note?: string };
    }[],
  ) {
    setBusy(true);
    setError("");
    try {
      const response = await push.mutateAsync({
        data: {
          ops: ops.map((op) => ({
            op_id: crypto.randomUUID(),
            type: op.type,
            client_time: new Date().toISOString(),
            payload: op.payload,
          })),
        },
      });
      const rejected = response.results.find((result) => result.status === "rejected");
      if (rejected) {
        throw new Error(rejectionMessage(rejected.reason));
      }
      if (ops.some((op) => op.type === "capture.requeue")) {
        setNote("");
      }
      await refresh();
    } catch (err) {
      setError(requestError(err, "Could not update the capture."));
    } finally {
      setBusy(false);
    }
  }

  async function onRequeue(event: SubmitEvent) {
    event.preventDefault();
    await runOps([{ type: "capture.requeue", payload: { id: captureId, note: note.trim() || undefined } }]);
  }

  async function undo(call: ToolCall) {
    await runOps([{ type: "call.undo", payload: { id: call.id } }]);
  }

  return (
    <Page>
      <main className="max-w-xl">
        <h1 className="mb-2 text-[1.6rem]">Capture</h1>
        {captureQuery.isPending ? <p>Loading…</p> : null}
        {captureQuery.isError ? (
          <Alert color="failure" role="status">
            {requestError(captureQuery.error, "Could not load the capture.")}
          </Alert>
        ) : null}
        {capture ? (
          <>
            <HistoryCaptureCard
              capture={capture}
              busy={busy}
              onUndo={(call) => void undo(call)}
              showOpenCapture={false}
            />
            {!isFinalStatus(capture.status) && capture.status !== "executing" ? (
              <p className="mt-4">
                <Button
                  color="light"
                  type="button"
                  disabled={busy}
                  onClick={() => void runOps([{ type: "capture.dismiss", payload: { id: captureId } }])}
                >
                  Dismiss
                </Button>
              </p>
            ) : null}
            <form className="mt-4 grid gap-3.5" onSubmit={(event) => void onRequeue(event)}>
              <div className="grid gap-1.5">
                <Label htmlFor="requeueNote">
                  {capture.status === "paused" ? "Continue note" : "Requeue note"}
                </Label>
                <Textarea
                  id="requeueNote"
                  rows={3}
                  value={note}
                  onChange={(event) => setNote(event.target.value)}
                />
              </div>
              <div>
                <Button type="submit" disabled={busy}>
                  {capture.status === "paused" ? "Continue" : "Requeue"}
                </Button>
              </div>
            </form>
          </>
        ) : null}
        {error ? (
          <Alert className="mt-4" color="failure" role="status">
            {error}
          </Alert>
        ) : null}
      </main>
    </Page>
  );
}
