import { useQueryClient } from "@tanstack/react-query";
import { Link, useParams } from "@tanstack/react-router";
import { Alert, Button, Label, Textarea } from "flowbite-react";
import { useState, type SubmitEvent } from "react";
import { useGetCapture, useSyncPush } from "../../api/generated";
import { requestError } from "../../api/errors";
import { AttachmentThumb } from "../../components/AttachmentThumb";
import { Page } from "../../components/Page";
import { isFinalStatus, statusLabel } from "../../lib/inbox";
import { loadSettings } from "../../lib/settings";
import { AgentRoundView } from "./AgentRoundView";

export function CaptureDetail() {
  const { captureId } = useParams({ from: "/inbox/$captureId" });
  const queryClient = useQueryClient();
  const push = useSyncPush();
  const hasKey = Boolean(loadSettings().apiKey);
  const captureQuery = useGetCapture(captureId, {
    query: {
      enabled: hasKey,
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

  async function runOp(type: "capture.dismiss" | "capture.requeue", payload: { id: string; note?: string }) {
    setBusy(true);
    setError("");
    try {
      const response = await push.mutateAsync({
        data: {
          ops: [
            {
              op_id: crypto.randomUUID(),
              type,
              client_time: new Date().toISOString(),
              payload,
            },
          ],
        },
      });
      const result = response.results[0];
      if (!result || result.status === "rejected") {
        throw new Error(result?.reason ?? "The server rejected the change.");
      }
      if (type === "capture.requeue") {
        setNote("");
      }
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: ["/captures"] }),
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
    await runOp("capture.requeue", { id: captureId, note: note.trim() || undefined });
  }

  return (
    <Page>
    <main className="max-w-xl">
      <p className="mb-4">
        <Link to="/inbox" className="text-[#1c1915]">
          Inbox
        </Link>
      </p>
      <h1 className="mb-2 text-[1.6rem]">Capture</h1>
      {!hasKey ? (
        <Alert color="failure" role="status">
          Save a device API key on Settings first.
        </Alert>
      ) : null}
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
          {capture.rounds.map((round) => (
            <AgentRoundView
              key={round.id}
              round={round}
              showRound={capture.rounds.length > 1}
            />
          ))}
          {!isFinalStatus(capture.status) ? (
            <p>
              <Button
                color="light"
                type="button"
                disabled={busy}
                onClick={() => void runOp("capture.dismiss", { id: captureId })}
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
