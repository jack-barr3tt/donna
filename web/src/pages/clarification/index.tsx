import { useQueryClient } from "@tanstack/react-query";
import { Link, useParams } from "@tanstack/react-router";
import { Alert, Button } from "flowbite-react";
import { useState } from "react";
import { useGetCapture, useSyncPush } from "../../api/generated";
import { requestError } from "../../api/errors";
import { Page } from "../../components/Page";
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
import { loadSettings } from "../../lib/settings";

export function ClarificationThread() {
  const { captureId } = useParams({ from: "/clarifications/$captureId" });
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
        queryClient.invalidateQueries({ queryKey: ["/captures"] }),
        captureQuery.refetch(),
      ]);
    } catch (err) {
      setError(requestError(err, "Could not save the answers."));
    } finally {
      setBusy(false);
    }
  }

  async function onSubmit() {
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

  async function onContinue() {
    if (!window.confirm("Skip the remaining questions and continue?")) {
      return;
    }
    await pushAnswers(open.map((question) => skipPayload(question)));
  }

  return (
    <Page>
      <main className="max-w-xl">
        <p className="mb-4">
          <Link to="/clarifications" className="text-[#1c1915]">
            Clarifications
          </Link>
        </p>
        <h1 className="mb-2 text-[1.6rem]">Questions</h1>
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
            {(capture.notes ?? []).length > 0 ? (
              <section className="mb-6">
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
            {rounds.map((round) => {
              const answering = openRound?.id === round.id && capture.status === "clarifying";
              if (round.questions.length === 0) {
                return null;
              }
              return (
                <section key={round.id} className="mb-6">
                  <h2 className="mb-2 text-[1.2rem]">Round {round.round}</h2>
                  <ul className="m-0 grid list-none gap-3 p-0">
                    {round.questions.map((question) => (
                      <li key={question.id}>
                        <QuestionCard
                          question={question}
                          editable={answering}
                          draft={draftsForOpen[question.id]}
                          onChange={
                            answering
                              ? (draft) => setDrafts((current) => ({ ...current, [question.id]: draft }))
                              : undefined
                          }
                        />
                      </li>
                    ))}
                  </ul>
                </section>
              );
            })}
            {capture.status === "clarifying" && open.length > 0 ? (
              <div className="flex flex-wrap gap-2">
                <Button type="button" disabled={busy} onClick={() => void onSubmit()}>
                  Submit answers
                </Button>
                <Button color="light" type="button" disabled={busy} onClick={() => void onContinue()}>
                  Continue
                </Button>
              </div>
            ) : null}
            <p className="mt-4">
              <Link to="/inbox/$captureId" params={{ captureId }} className="text-[#1c1915]">
                Open capture
              </Link>
            </p>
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
