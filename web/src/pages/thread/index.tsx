import { useNavigate, useParams } from "@tanstack/react-router";
import { Alert, Button } from "flowbite-react";
import { useRef, useState, type DragEvent, type SubmitEvent } from "react";
import { useCreateThread, useSyncPush, type SyncOp } from "../../api/generated";
import { requestError } from "../../api/errors";
import { useAuth } from "../../components/useAuth";
import { proposedCalls, rejectionMessage } from "../../lib/approvals";
import { useThreadLive } from "../../lib/threadLive";
import {
  answerPayload,
  questionRejection,
  draftHasContent,
  emptyDraft,
  isAnythingElse,
  skipPayload,
  type AnswerDraft,
} from "../../lib/questions";
import { chatThreadMetadata } from "../../lib/chatThread";
import { capturedTimeZone } from "../../lib/inbox";
import { latestAwaitingPlan, latestOpenQuestions, threadBusy, threadCanStop } from "../../lib/thread";
import { readSidebarOpen, sidebarOpenByDefault, writeSidebarOpen } from "../../lib/threadList";
import { ChatMessage } from "../../components/ChatMessage";
import {
  createAttachments,
  pendingImagesFromFiles,
  revokePendingImages,
  uploadThreadImages,
  type PendingImage,
} from "../../lib/images";
import { ChatActionBar } from "./ChatActionBar";
import { ChatComposer } from "./ChatComposer";
import { ChatSidebar } from "./ChatSidebar";
import { ChatStatus } from "./ChatStatus";
import { SidebarToggle } from "./SidebarToggle";

const answerFormId = "chat-answers";

export function Thread() {
  const params = useParams({ strict: false }) as { threadId?: string };
  const threadId = params.threadId;
  const navigate = useNavigate();
  const { loggedIn } = useAuth();
  const create = useCreateThread();
  const push = useSyncPush();
  const live = useThreadLive(loggedIn ? threadId : undefined);
  const thread = live.thread;
  const [draft, setDraft] = useState("");
  const [images, setImages] = useState<PendingImage[]>([]);
  const [answers, setAnswers] = useState<Record<string, AnswerDraft>>({});
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [sidebarOpen, setSidebarOpen] = useState(readSidebarOpen);
  const pendingCreate = useRef<{ threadId: string; images: PendingImage[] } | null>(null);
  const pendingSend = useRef<{ threadId: string; images: PendingImage[] } | null>(null);
  const [retryingUpload, setRetryingUpload] = useState(false);

  function setSidebar(open: boolean) {
    setSidebarOpen(open);
    writeSidebarOpen(open);
  }

  const open = thread ? latestOpenQuestions(thread) : [];
  const awaiting = thread ? latestAwaitingPlan(thread) : undefined;
  const pending = awaiting ? proposedCalls(awaiting.calls ?? []) : [];
  const sendDisabled =
    busy || create.isPending || (Boolean(thread && threadBusy(thread.status)) && !retryingUpload);
  const canStop = Boolean(thread && threadCanStop(thread.status)) && !busy && !retryingUpload;

  const draftsForOpen: Record<string, AnswerDraft> = {};
  for (const question of open) {
    draftsForOpen[question.id] = answers[question.id] ?? emptyDraft();
  }

  async function pushOps(
    ops: {
      type: "message.create" | "thread.dismiss" | "question.answer" | "call.approve" | "call.reject";
      payload: SyncOp["payload"];
    }[],
    fallback: string,
    reject: (reason: string | undefined) => string,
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
        throw new Error(reject(rejected.reason));
      }
    } catch (err) {
      setError(requestError(err, fallback));
      throw err;
    } finally {
      setBusy(false);
    }
  }

  function addImages(files: File[]) {
    setImages((current) => [...current, ...pendingImagesFromFiles(files)]);
  }

  function removeImage(id: string) {
    setImages((current) => {
      const removed = current.filter((image) => image.id === id);
      revokePendingImages(removed);
      return current.filter((image) => image.id !== id);
    });
  }

  function clearComposer(nextImages: PendingImage[]) {
    revokePendingImages(nextImages);
    setDraft("");
    setImages([]);
    setAnswers({});
  }

  function onDrop(event: DragEvent<HTMLElement>) {
    event.preventDefault();
    if (sendDisabled) {
      return;
    }
    addImages([...event.dataTransfer.files]);
  }

  async function onSend(event: SubmitEvent) {
    event.preventDefault();
    const body = draft.trim();
    if ((!body && images.length === 0 && !pendingCreate.current && !pendingSend.current) || sendDisabled) {
      return;
    }
    setError("");
    if (!threadId) {
      setBusy(true);
      try {
        const sending = pendingCreate.current?.images ?? images;
        let createdId = pendingCreate.current?.threadId;
        if (!createdId) {
          createdId = crypto.randomUUID();
          await create.mutateAsync({
            data: {
              id: createdId,
              source: sending.length > 0 && !body ? "photo" : "text",
              body,
              captured_at: new Date().toISOString(),
              captured_tz: capturedTimeZone(),
              metadata: { ...chatThreadMetadata },
              trust: "trusted",
              attachments: sending.length > 0 ? createAttachments(sending) : undefined,
            },
          });
          pendingCreate.current = { threadId: createdId, images: sending };
        }
        if (sending.length > 0) {
          await uploadThreadImages(createdId, sending);
        }
        pendingCreate.current = null;
        setRetryingUpload(false);
        clearComposer(sending);
        await navigate({ to: "/chats/$threadId", params: { threadId: createdId } });
      } catch (err) {
        setRetryingUpload(Boolean(pendingCreate.current));
        setError(requestError(err, "Could not start the thread."));
      } finally {
        setBusy(false);
      }
      return;
    }
    setBusy(true);
    try {
      const sending = pendingSend.current?.threadId === threadId ? pendingSend.current.images : images;
      if (!pendingSend.current || pendingSend.current.threadId !== threadId) {
        await pushOps(
          [
            {
              type: "message.create",
              payload: {
                thread_id: threadId,
                body,
                attachments: sending.length > 0 ? createAttachments(sending) : undefined,
              },
            },
          ],
          "Could not send the message.",
          rejectionMessage,
        );
        pendingSend.current = { threadId, images: sending };
      }
      setBusy(true);
      if (sending.length > 0) {
        await uploadThreadImages(threadId, sending);
      }
      pendingSend.current = null;
      setRetryingUpload(false);
      clearComposer(sending);
    } catch (err) {
      setRetryingUpload(Boolean(pendingSend.current));
      setError(requestError(err, "Could not send the message."));
    } finally {
      setBusy(false);
    }
  }

  async function onContinue() {
    if (!threadId || thread?.status !== "paused" || busy) {
      return;
    }
    try {
      await pushOps(
        [{ type: "message.create", payload: { thread_id: threadId, body: draft.trim() } }],
        "Could not continue the thread.",
        rejectionMessage,
      );
      setDraft("");
    } catch {
      return;
    }
  }

  async function onStop() {
    if (!thread || !canStop || busy) {
      return;
    }
    try {
      await pushOps(
        [{ type: "thread.dismiss", payload: { id: thread.id } }],
        "Could not stop the thread.",
        rejectionMessage,
      );
    } catch {
      return;
    }
  }

  async function onSubmitAnswers(event: SubmitEvent) {
    event.preventDefault();
    if (!thread || thread.status !== "clarifying") {
      return;
    }
    const ops = [];
    for (const question of open) {
      const current = draftsForOpen[question.id] ?? emptyDraft();
      if (draftHasContent(current)) {
        ops.push({ type: "question.answer" as const, payload: answerPayload(question, current) });
        continue;
      }
      if (isAnythingElse(question)) {
        ops.push({ type: "question.answer" as const, payload: skipPayload(question) });
      }
    }
    if (ops.length === 0) {
      return;
    }
    try {
      await pushOps(ops, "Could not save the answers.", questionRejection);
      setAnswers({});
    } catch {
      return;
    }
  }

  return (
    <div className="relative flex min-h-0 flex-1 overflow-hidden">
      <ChatSidebar
        open={sidebarOpen}
        threadId={threadId}
        onClose={() => setSidebar(false)}
        onSelect={() => {
          if (!sidebarOpenByDefault()) {
            setSidebar(false);
          }
        }}
        onNewChat={() => {
          void navigate({ to: "/chats" });
          if (!sidebarOpenByDefault()) {
            setSidebar(false);
          }
        }}
      />
      <SidebarToggle open={sidebarOpen} onToggle={() => setSidebar(!sidebarOpen)} />
      <div
        className={`flex min-h-0 min-w-0 flex-1 flex-col ${sidebarOpen ? "md:pl-72" : ""}`}
        onDragOver={(event) => event.preventDefault()}
        onDrop={onDrop}
      >
      <div
        className={`min-h-0 flex-1 overflow-y-auto overscroll-y-contain pt-6 pb-4 ${sidebarOpen ? "px-5" : "pl-10 pr-5"}`}
      >
        <div className="mx-auto min-w-0 max-w-6xl">
          <h1 className="mb-3 text-[1.6rem]">Chats</h1>
          {threadId ? <ChatStatus status={thread?.status} connected={live.connected} /> : null}
          {thread?.status === "failed" && thread.status_reason ? (
            <Alert className="mb-3" color="failure" role="status">
              {thread.status_reason}
            </Alert>
          ) : null}
          {thread?.status === "paused" ? (
            <Alert className="mb-3" color="warning" role="status">
              <div className="flex flex-wrap items-center justify-between gap-3">
                <p className="m-0">The agent has been working for a while. Do you want it to keep going?</p>
                <Button type="button" disabled={busy} onClick={() => void onContinue()}>
                  Continue
                </Button>
              </div>
            </Alert>
          ) : null}
          {live.error ? (
            <Alert className="mb-3" color="failure" role="status">
              {live.error}
            </Alert>
          ) : null}
          {threadId && !thread && !live.error ? <p>Loading…</p> : null}
          {thread ? (
            <div className="grid min-w-0 gap-4">
              {(thread.messages ?? []).map((message) => (
                <ChatMessage
                  key={message.id}
                  message={message}
                  editable={thread.status === "clarifying"}
                  drafts={draftsForOpen}
                  onDraft={(id, next) => setAnswers((current) => ({ ...current, [id]: next }))}
                  busy={busy}
                  onApprove={(callId) =>
                    void pushOps(
                      [{ type: "call.approve", payload: { id: callId } }],
                      "Could not save the decision.",
                      rejectionMessage,
                    )
                  }
                  onReject={(callId, reason) =>
                    void pushOps(
                      [{ type: "call.reject", payload: { id: callId, reason: reason || undefined } }],
                      "Could not save the decision.",
                      rejectionMessage,
                    )
                  }
                />
              ))}
              {pending.length > 1 ? (
                <Button
                  type="button"
                  disabled={busy}
                  onClick={() =>
                    void pushOps(
                      pending.map((call) => ({ type: "call.approve" as const, payload: { id: call.id } })),
                      "Could not save the decision.",
                      rejectionMessage,
                    )
                  }
                >
                  Approve all
                </Button>
              ) : null}
              {thread.status === "clarifying" && open.length > 0 ? (
                <form id={answerFormId} onSubmit={(event) => void onSubmitAnswers(event)} />
              ) : null}
            </div>
          ) : null}
          {error ? (
            <Alert className="mt-4" color="failure" role="status">
              {error}
            </Alert>
          ) : null}
        </div>
      </div>
      {thread?.status === "clarifying" && open.length > 0 ? (
        <ChatActionBar
          onNewChat={() => void navigate({ to: "/chats" })}
          submitDisabled={busy}
          formId={answerFormId}
        />
      ) : null}
      <ChatComposer
        focusKey={threadId ?? "new"}
        value={draft}
        images={images}
        onChange={setDraft}
        onPickImages={addImages}
        onRemoveImage={removeImage}
        onSend={(event) => void onSend(event)}
        onStop={canStop ? () => void onStop() : undefined}
        disabled={sendDisabled}
        stopDisabled={busy}
      />
      </div>
    </div>
  );
}
