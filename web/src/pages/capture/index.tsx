import { useQueryClient } from "@tanstack/react-query";
import { Link, useParams } from "@tanstack/react-router";
import { Alert, Button, Label, Textarea } from "flowbite-react";
import { useState, type SubmitEvent } from "react";
import {
  getListCapturesQueryKey,
  getListFollowupsQueryKey,
  getListPlansQueryKey,
  useGetCapture,
  useSyncPush,
  type Followup,
} from "../../api/generated";
import { requestError } from "../../api/errors";
import { AttachmentThumb } from "../../components/AttachmentThumb";
import { useAuth } from "../../components/useAuth";
import { Page } from "../../components/Page";
import { QuestionCard } from "../../components/QuestionCard";
import { proposedCalls, rejectionMessage } from "../../lib/approvals";
import { followupRejection } from "../../lib/followups";
import { isFinalStatus, statusLabel } from "../../lib/inbox";
import { FollowupCard } from "../../components/FollowupCard";
import { AgentRoundView } from "./AgentRoundView";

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
  const attachments = capture?.attachments ?? [];
  const notes = Array.isArray(capture?.metadata.notes)
    ? capture.metadata.notes.filter((item): item is string => typeof item === "string")
    : [];

  async function runOps(
    ops: {
      type: "capture.dismiss" | "capture.requeue" | "call.approve" | "call.reject";
      payload: { id: string; note?: string; reason?: string };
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
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: getListCapturesQueryKey() }),
        queryClient.invalidateQueries({ queryKey: getListPlansQueryKey() }),
        captureQuery.refetch(),
      ]);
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

  async function cancelFollowup(followup: Followup) {
    setBusy(true);
    setError("");
    try {
      const response = await push.mutateAsync({
        data: {
          ops: [
            {
              op_id: crypto.randomUUID(),
              type: "followup.cancel",
              client_time: new Date().toISOString(),
              payload: { id: followup.id },
            },
          ],
        },
      });
      const rejected = response.results.find((result) => result.status === "rejected");
      if (rejected) {
        throw new Error(followupRejection(rejected.reason));
      }
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: getListFollowupsQueryKey() }),
        captureQuery.refetch(),
      ]);
    } catch (err) {
      setError(requestError(err, "Could not cancel the follow-up."));
    } finally {
      setBusy(false);
    }
  }

  return (
    <Page>
    <main className="max-w-xl">
      <p className="mb-4">
        <Link to="/scratchpad" className="text-[#1c1915]">
          Scratchpad
        </Link>
      </p>
      <h1 className="mb-2 text-[1.6rem]">Capture</h1>
      {captureQuery.isPending ? <p>Loading…</p> : null}
      {captureQuery.isError ? (
        <Alert color="failure" role="status">
          {requestError(captureQuery.error, "Could not load the capture.")}
        </Alert>
      ) : null}
      {capture ? (
        <>
          <p className="whitespace-pre-wrap">{capture.body || "(no text)"}</p>
          <p className="text-[#5c5348]">
            {statusLabel(capture.status)}
            {capture.status_reason ? ` · ${capture.status_reason}` : ""}
            {capture.tainted ? " · Tainted" : ""}
          </p>
          {attachments.length > 0 ? (
            <div className="mb-4 flex flex-wrap gap-2">
              {attachments.map((attachment) => (
                <AttachmentThumb key={attachment.id} attachment={attachment} size="lg" />
              ))}
            </div>
          ) : null}
          {notes.length > 0 ? (
            <section className="mb-4">
              <h2 className="mb-2 text-[1.2rem]">Notes</h2>
              <ul className="mt-0">
                {notes.map((item, index) => (
                  <li key={`${index}-${item}`}>{item}</li>
                ))}
              </ul>
            </section>
          ) : null}
          {(capture.notes ?? []).length > 0 ? (
            <section className="mb-4">
              <h2 className="mb-2 text-[1.2rem]">Notes</h2>
              <ul className="m-0 grid list-none gap-3 p-0">
                {capture.notes.map((question) => (
                  <li key={question.id}>
                    <QuestionCard question={question} />
                  </li>
                ))}
              </ul>
            </section>
          ) : null}
          {capture.status === "clarifying" || capture.status === "awaiting_approval" ? (
            <p>
              <Link to="/review" className="text-[#1c1915]">
                {capture.status === "clarifying" ? "Answer questions" : "Review plan"}
              </Link>
            </p>
          ) : null}
          {(capture.followups ?? []).length > 0 ? (
            <section className="mb-4">
              <h2 className="mb-2 text-[1.2rem]">Follow-ups</h2>
              <ul className="m-0 grid list-none gap-3 p-0">
                {capture.followups.map((followup) => (
                  <li key={followup.id}>
                    <FollowupCard
                      followup={followup}
                      busy={busy}
                      onCancel={followup.status === "scheduled" ? () => void cancelFollowup(followup) : undefined}
                    />
                  </li>
                ))}
              </ul>
            </section>
          ) : null}
          {capture.rounds.map((round) => (
            <AgentRoundView
              key={round.id}
              round={round}
              showRound={capture.rounds.length > 1}
              busy={busy}
              onApprove={
                capture.status === "awaiting_approval"
                  ? (callId) => void runOps([{ type: "call.approve", payload: { id: callId } }])
                  : undefined
              }
              onReject={
                capture.status === "awaiting_approval"
                  ? (callId, reason) =>
                      void runOps([{ type: "call.reject", payload: { id: callId, reason: reason || undefined } }])
                  : undefined
              }
              onApproveAll={
                capture.status === "awaiting_approval" && round.plan
                  ? () =>
                      void runOps(
                        proposedCalls(round.plan?.calls ?? []).map((call) => ({
                          type: "call.approve" as const,
                          payload: { id: call.id },
                        })),
                      )
                  : undefined
              }
            />
          ))}
          {!isFinalStatus(capture.status) && capture.status !== "executing" ? (
            <p>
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
