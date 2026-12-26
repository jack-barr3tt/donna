import { useQueryClient } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { Alert, Button } from "flowbite-react";
import { useEffect, useState, type SubmitEvent } from "react";
import {
  getGetCaptureQueryKey,
  getListCapturesQueryKey,
  useGetCapture,
  useSyncPush,
} from "../../api/generated";
import { requestError } from "../../api/errors";
import { useAuth } from "../../components/useAuth";
import { QuestionCard } from "../../components/QuestionCard";
import {
  answerPayload,
  clarificationRejection,
  draftHasContent,
  emptyDraft,
  isAnythingElse,
  openQuestions,
  skipPayload,
  type AnswerDraft,
} from "../../lib/clarifications";

export function ClarificationReview({
  captureId,
  formId,
  onSubmitState,
}: {
  captureId: string;
  formId: string;
  onSubmitState: (state: { canSubmit: boolean; busy: boolean }) => void;
}) {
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
  const [drafts, setDrafts] = useState<Record<string, AnswerDraft>>({});
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  const capture = captureQuery.data;
  const rounds = capture?.rounds ?? [];
  const openRound = [...rounds].reverse().find((round) => openQuestions(round.questions).length > 0);
  const open = openRound ? openQuestions(openRound.questions) : [];

  const draftsForOpen: Record<string, AnswerDraft> = {};
  for (const question of open) {
    draftsForOpen[question.id] = drafts[question.id] ?? emptyDraft();
  }

  const canSubmit = capture?.status === "clarifying" && open.length > 0;
  useEffect(() => {
    onSubmitState({ canSubmit, busy });
    return () => onSubmitState({ canSubmit: false, busy: false });
  }, [busy, canSubmit, onSubmitState]);

  async function pushAnswers(
    ops: {
      id: string;
      clarification_id: string;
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
            type: "clarification.answer",
            client_time: new Date().toISOString(),
            payload,
          })),
        },
      });
      const rejected = response.results.find((result) => result.status === "rejected");
      if (rejected) {
        throw new Error(clarificationRejection(rejected.reason));
      }
      setDrafts({});
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: getListCapturesQueryKey() }),
        queryClient.invalidateQueries({ queryKey: getGetCaptureQueryKey(captureId) }),
        captureQuery.refetch(),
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
      {captureQuery.isPending ? <p>Loading…</p> : null}
      {captureQuery.isError ? (
        <Alert color="failure" role="status">
          {requestError(captureQuery.error, "Could not load the capture.")}
        </Alert>
      ) : null}
      {capture ? (
        <form id={formId} onSubmit={(event) => void onSubmit(event)}>
          <article className="border border-[#d7d0c4] bg-[#fffdf8] px-4 py-3">
            <div className="mb-3 flex items-start justify-between gap-3">
              <p className="m-0 whitespace-pre-wrap">{capture.body || "(no text)"}</p>
              <Button
                {...({
                  as: Link,
                  to: "/captures/$captureId",
                  params: { captureId },
                } as unknown as { href: string })}
                color="alternative"
                className="h-auto shrink-0 px-2 py-0.5 text-sm"
              >
                Open capture
              </Button>
            </div>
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
            {open.length > 0 ? (
              <ul className="m-0 grid list-none gap-3 p-0">
                {open.map((question) => (
                  <li key={question.id}>
                    <QuestionCard
                      question={question}
                      editable={capture.status === "clarifying"}
                      draft={draftsForOpen[question.id]}
                      onChange={
                        capture.status === "clarifying"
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
