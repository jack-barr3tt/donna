import { useQueryClient } from "@tanstack/react-query";
import { Alert } from "flowbite-react";
import { useEffect, useState, type SubmitEvent } from "react";
import {
  getGetThreadQueryKey,
  getListThreadsInfiniteQueryKey,
  getListThreadsQueryKey,
  useGetThread,
  useSyncPush,
} from "../../api/generated";
import { requestError } from "../../api/errors";
import { ChatMessage } from "../../components/ChatMessage";
import { ChatRound } from "../../components/ChatRound";
import { OpenThreadButton } from "../../components/OpenThreadButton";
import { useAuth } from "../../components/useAuth";
import { QuestionCard } from "../../components/QuestionCard";
import {
  answerPayload,
  questionRejection,
  draftHasContent,
  emptyDraft,
  isAnythingElse,
  openQuestions,
  skipPayload,
  type AnswerDraft,
} from "../../lib/questions";

export function QuestionReview({
  threadId,
  formId,
  onSubmitState,
}: {
  threadId: string;
  formId: string;
  onSubmitState: (state: { canSubmit: boolean; busy: boolean }) => void;
}) {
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
  const [drafts, setDrafts] = useState<Record<string, AnswerDraft>>({});
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  const thread = threadQuery.data;
  const messages = thread?.messages ?? [];
  const openMessage = [...messages].reverse().find((message) => openQuestions(message.questions ?? []).length > 0);
  const open = openMessage ? openQuestions(openMessage.questions ?? []) : [];

  const draftsForOpen: Record<string, AnswerDraft> = {};
  for (const question of open) {
    draftsForOpen[question.id] = drafts[question.id] ?? emptyDraft();
  }

  const canSubmit = thread?.status === "clarifying" && open.length > 0;
  useEffect(() => {
    onSubmitState({ canSubmit, busy });
    return () => onSubmitState({ canSubmit: false, busy: false });
  }, [busy, canSubmit, onSubmitState]);

  async function pushAnswers(
    ops: {
      id: string;
      question_id: string;
      option_ids?: string[];
      value?: string;
      text?: string;
      skipped?: boolean;
      answered_at: string;
    }[],
  ) {
    if (ops.length === 0) {
      return;
    }
    setBusy(true);
    setError("");
    try {
      const response = await push.mutateAsync({
        data: {
          ops: ops.map((payload) => ({
            op_id: crypto.randomUUID(),
            type: "question.answer",
            client_time: new Date().toISOString(),
            payload,
          })),
        },
      });
      const rejected = response.results.find((result) => result.status === "rejected");
      if (rejected) {
        throw new Error(questionRejection(rejected.reason));
      }
      setDrafts({});
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: getListThreadsQueryKey() }),
        queryClient.invalidateQueries({ queryKey: getListThreadsInfiniteQueryKey() }),
        queryClient.invalidateQueries({ queryKey: getGetThreadQueryKey(threadId) }),
        threadQuery.refetch(),
      ]);
    } catch (err) {
      setError(requestError(err, "Could not save the answers."));
    } finally {
      setBusy(false);
    }
  }

  async function onSubmit(event: SubmitEvent) {
    event.preventDefault();
    const ops = [];
    for (const question of open) {
      const draft = draftsForOpen[question.id] ?? emptyDraft();
      if (draftHasContent(draft)) {
        ops.push(answerPayload(question, draft));
        continue;
      }
      if (isAnythingElse(question)) {
        ops.push(skipPayload(question));
      }
    }
    await pushAnswers(ops);
  }

  return (
    <>
      {threadQuery.isPending ? <p>Loading…</p> : null}
      {threadQuery.isError ? (
        <Alert color="failure" role="status">
          {requestError(threadQuery.error, "Could not load the thread.")}
        </Alert>
      ) : null}
      {thread ? (
        <form id={formId} onSubmit={(event) => void onSubmit(event)}>
          <article className="min-w-0 border border-[#d7d0c4] bg-[#fffdf8] px-4 py-3">
            <div className="mb-3 flex min-w-0 items-start justify-end">
              <OpenThreadButton threadId={threadId} />
            </div>
            {messages.length > 0 ? (
              <section className="mb-4 grid gap-3">
                {messages.map((message) =>
                  message.role === "user" ? (
                    <ChatMessage key={message.id} message={message} framed={false} />
                  ) : (
                    <ChatRound
                      key={message.id}
                      message={{
                        ...message,
                        questions: (message.questions ?? []).filter((question) => question.status !== "open"),
                      }}
                    />
                  ),
                )}
              </section>
            ) : null}
            {open.length > 0 ? (
              <ul className="m-0 grid list-none gap-3 p-0">
                {open.map((question) => (
                  <li key={question.id}>
                    <QuestionCard
                      question={question}
                      editable={thread.status === "clarifying"}
                      draft={draftsForOpen[question.id]}
                      onChange={
                        thread.status === "clarifying"
                          ? (draft) => setDrafts((current) => ({ ...current, [question.id]: draft }))
                          : undefined
                      }
                    />
                  </li>
                ))}
              </ul>
            ) : null}
          </article>
        </form>
      ) : null}
      {error ? (
        <Alert className="mt-4" color="failure" role="status">
          {error}
        </Alert>
      ) : null}
    </>
  );
}
