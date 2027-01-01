import { useNavigate, useParams } from "@tanstack/react-router";
import { Alert, Button } from "flowbite-react";
import { useState, type SubmitEvent } from "react";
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
  const [answers, setAnswers] = useState<Record<string, AnswerDraft>>({});
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [sidebarOpen, setSidebarOpen] = useState(readSidebarOpen);

  function setSidebar(open: boolean) {
    setSidebarOpen(open);
    writeSidebarOpen(open);
  }

  const open = thread ? latestOpenQuestions(thread) : [];
  const awaiting = thread ? latestAwaitingPlan(thread) : undefined;
  const pending = awaiting ? proposedCalls(awaiting.calls ?? []) : [];
  const sendDisabled = busy || create.isPending || Boolean(thread && threadBusy(thread.status));
  const canStop = Boolean(thread && threadCanStop(thread.status)) && !busy;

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

  async function onSend(event: SubmitEvent) {
    event.preventDefault();
    const body = draft.trim();
    if (!body || sendDisabled) {
      return;
    }
    setError("");
    if (!threadId) {
      setBusy(true);
      try {
        const createdId = crypto.randomUUID();
        await create.mutateAsync({
          data: {
            id: createdId,
            source: "text",
            body,
            captured_at: new Date().toISOString(),
            captured_tz: capturedTimeZone(),
            metadata: { ...chatThreadMetadata },
            trust: "trusted",
          },
        });
        setDraft("");
        await navigate({ to: "/chats/$threadId", params: { threadId: createdId } });
      } catch (err) {
        setError(requestError(err, "Could not start the thread."));
      } finally {
        setBusy(false);
      }
      return;
    }
    try {
      await pushOps(
        [{ type: "message.create", payload: { thread_id: threadId, body } }],
        "Could not send the message.",
        rejectionMessage,
      );
      setDraft("");
    } catch {
      return;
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
        onChange={setDraft}
        onSend={(event) => void onSend(event)}
        onStop={canStop ? () => void onStop() : undefined}
        disabled={sendDisabled}
        stopDisabled={busy}
      />
      </div>
    </div>
  );
}
