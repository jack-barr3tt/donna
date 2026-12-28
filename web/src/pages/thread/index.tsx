import { useQueryClient } from "@tanstack/react-query";
import { useParams } from "@tanstack/react-router";
import { Alert, Button, Label, Textarea } from "flowbite-react";
import { useState, type SubmitEvent } from "react";
import {
  getGetThreadQueryKey,
  getListThreadsQueryKey,
  getListPlansQueryKey,
  useGetThread,
  useSyncPush,
} from "../../api/generated";
import { requestError } from "../../api/errors";
import { HistoryThreadCard } from "../../components/HistoryThreadCard";
import { useAuth } from "../../components/useAuth";
import { Page } from "../../components/Page";
import { rejectionMessage } from "../../lib/approvals";
import { isFinalStatus } from "../../lib/inbox";

export function ThreadDetail() {
  const { threadId } = useParams({ from: "/threads/$threadId" });
  const queryClient = useQueryClient();
  const push = useSyncPush();
  const { loggedIn } = useAuth();
  const threadQuery = useGetThread(threadId, {
    query: {
      enabled: loggedIn,
      refetchInterval: 5000,
      refetchOnWindowFocus: true,
    },
  });
  const [note, setNote] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  const thread = threadQuery.data;

  async function refresh() {
    await Promise.all([
      queryClient.invalidateQueries({ queryKey: getListThreadsQueryKey() }),
      queryClient.invalidateQueries({ queryKey: getListPlansQueryKey() }),
      queryClient.invalidateQueries({ queryKey: getGetThreadQueryKey(threadId) }),
      threadQuery.refetch(),
    ]);
  }

  async function runOps(
    ops: {
      type: "thread.dismiss" | "thread.requeue";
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
      if (ops.some((op) => op.type === "thread.requeue")) {
        setNote("");
      }
      await refresh();
    } catch (err) {
      setError(requestError(err, "Could not update the thread."));
    } finally {
      setBusy(false);
    }
  }

  async function onRequeue(event: SubmitEvent) {
    event.preventDefault();
    await runOps([{ type: "thread.requeue", payload: { id: threadId, note: note.trim() || undefined } }]);
  }

  return (
    <Page>
      <main className="max-w-xl">
        <h1 className="mb-2 text-[1.6rem]">Thread</h1>
        {threadQuery.isPending ? <p>Loading…</p> : null}
        {threadQuery.isError ? (
          <Alert color="failure" role="status">
            {requestError(threadQuery.error, "Could not load the thread.")}
          </Alert>
        ) : null}
        {thread ? (
          <>
            <HistoryThreadCard thread={thread} showOpenThread={false} />
            {!isFinalStatus(thread.status) && thread.status !== "executing" ? (
              <p className="mt-4">
                <Button
                  color="light"
                  type="button"
                  disabled={busy}
                  onClick={() => void runOps([{ type: "thread.dismiss", payload: { id: threadId } }])}
                >
                  Dismiss
                </Button>
              </p>
            ) : null}
            <form className="mt-4 grid gap-3.5" onSubmit={(event) => void onRequeue(event)}>
              <div className="grid gap-1.5">
                <Label htmlFor="requeueNote">
                  {thread.status === "paused" ? "Continue note" : "Requeue note"}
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
                  {thread.status === "paused" ? "Continue" : "Requeue"}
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
