import { useQueryClient } from "@tanstack/react-query";
import { Alert } from "flowbite-react";
import { useCallback, useEffect, useState } from "react";
import {
  getListThreadsInfiniteQueryKey,
  getListThreadsQueryKey,
  getListPlansQueryKey,
  useListPlans,
  useListThreadsInfinite,
  useListTools,
  useSyncPush,
} from "../../api/generated";
import { requestError } from "../../api/errors";
import { useAuth } from "../../components/useAuth";
import { Page } from "../../components/Page";
import { proposedCalls, rejectionMessage } from "../../lib/approvals";
import { reviewItems, reviewKindLabel } from "../../lib/review";
import { AwaitingPlanCard } from "./AwaitingPlanCard";
import { QuestionReview } from "./QuestionReview";
import { ReviewActionBar } from "./ReviewActionBar";
import { ToolOutageReview } from "./ToolOutageReview";

const questionFormId = "question-answers";
const clarifyingThreads = { status: "clarifying" as const };

export function Review() {
  const { loggedIn } = useAuth();
  const queryClient = useQueryClient();
  const push = useSyncPush();
  const threadsQuery = useListThreadsInfinite(clarifyingThreads, {
    query: {
      enabled: loggedIn,
      refetchInterval: 5000,
      refetchOnWindowFocus: true,
      initialPageParam: undefined,
      getNextPageParam: (lastPage) => lastPage.cursor,
    },
  });
  const { fetchNextPage, hasNextPage, isFetchingNextPage } = threadsQuery;
  useEffect(() => {
    if (hasNextPage && !isFetchingNextPage) {
      void fetchNextPage();
    }
  }, [fetchNextPage, hasNextPage, isFetchingNextPage]);
  const plansQuery = useListPlans({
    query: {
      enabled: loggedIn,
      refetchInterval: 5000,
      refetchOnWindowFocus: true,
    },
  });
  const toolsQuery = useListTools({
    query: {
      enabled: loggedIn,
      refetchInterval: 5000,
      refetchOnWindowFocus: true,
    },
  });
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [pinnedId, setPinnedId] = useState<string | null>(null);
  const [atEnd, setAtEnd] = useState(false);
  const [canSubmit, setCanSubmit] = useState(false);
  const [answerBusy, setAnswerBusy] = useState(false);

  const onSubmitState = useCallback((state: { canSubmit: boolean; busy: boolean }) => {
    setCanSubmit(state.canSubmit);
    setAnswerBusy(state.busy);
  }, []);

  const threads = threadsQuery.data?.pages.flatMap((page) => page.threads) ?? [];
  const items = reviewItems(threads, plansQuery.data ?? [], toolsQuery.data ?? []);
  const listsReady =
    threadsQuery.isSuccess &&
    !threadsQuery.hasNextPage &&
    !threadsQuery.isFetchingNextPage &&
    plansQuery.isSuccess &&
    toolsQuery.isSuccess;
  const pinned = pinnedId ? items.find((item) => item.id === pinnedId) : undefined;
  if (listsReady && items.length === 0 && atEnd) {
    setAtEnd(false);
  }
  if (listsReady && !atEnd && !pinned) {
    const nextId = items[0]?.id ?? null;
    if (nextId !== pinnedId) {
      setPinnedId(nextId);
    }
  }
  const current = atEnd ? undefined : (pinned ?? items[0]);
  const position = current ? items.findIndex((item) => item.id === current.id) + 1 : 0;

  function skip() {
    if (!current) {
      return;
    }
    const index = items.findIndex((item) => item.id === current.id);
    const next = items[index + 1];
    if (next) {
      setPinnedId(next.id);
      return;
    }
    setAtEnd(true);
  }

  function backToBeginning() {
    setAtEnd(false);
    setPinnedId(items[0]?.id ?? null);
  }

  async function pushOps(ops: { type: "call.approve" | "call.reject"; payload: { id: string; reason?: string } }[]) {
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
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: getListPlansQueryKey() }),
        queryClient.invalidateQueries({ queryKey: getListThreadsQueryKey() }),
        queryClient.invalidateQueries({ queryKey: getListThreadsInfiniteQueryKey() }),
        plansQuery.refetch(),
        threadsQuery.refetch(),
      ]);
    } catch (err) {
      setError(requestError(err, "Could not save the decision."));
    } finally {
      setBusy(false);
    }
  }

  const showBar = Boolean(loggedIn && listsReady && (current || (atEnd && items.length > 0)));
  const pendingApprovals = current?.kind === "approval" ? proposedCalls(current.plan.calls) : [];
  const loading =
    threadsQuery.isPending ||
    threadsQuery.hasNextPage ||
    threadsQuery.isFetchingNextPage ||
    plansQuery.isPending ||
    toolsQuery.isPending;

  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <Page>
        <main className="min-w-0">
          <h1 className="mb-2 text-[1.6rem]">Review</h1>
          {loading ? <p>Loading…</p> : null}
          {threadsQuery.isError ? (
            <Alert color="failure" role="status">
              {requestError(threadsQuery.error, "Could not load threads.")}
            </Alert>
          ) : null}
          {plansQuery.isError ? (
            <Alert className={threadsQuery.isError ? "mt-3" : undefined} color="failure" role="status">
              {requestError(plansQuery.error, "Could not load approvals.")}
            </Alert>
          ) : null}
          {toolsQuery.isError ? (
            <Alert
              className={threadsQuery.isError || plansQuery.isError ? "mt-3" : undefined}
              color="failure"
              role="status"
            >
              {requestError(toolsQuery.error, "Could not load tool servers.")}
            </Alert>
          ) : null}
          {loggedIn && listsReady && items.length === 0 ? <p>Good job. Nothing needs your attention.</p> : null}
          {loggedIn && listsReady && atEnd && items.length > 0 ? (
            <p>You've reached the end of the reviews.</p>
          ) : null}
          {loggedIn && listsReady && current ? (
            <>
              <p className="mt-0 mb-4 text-sm text-[#5c5348]">
                {position} of {items.length}
                {" · "}
                {reviewKindLabel(current.kind)}
              </p>
              {current.kind === "tools" ? (
                <ToolOutageReview servers={current.servers} />
              ) : current.kind === "question" ? (
                <QuestionReview
                  key={current.thread.id}
                  threadId={current.thread.id}
                  formId={questionFormId}
                  onSubmitState={onSubmitState}
                />
              ) : (
                <AwaitingPlanCard
                  key={current.plan.id}
                  plan={current.plan}
                  busy={busy}
                  onApprove={(callId) => void pushOps([{ type: "call.approve", payload: { id: callId } }])}
                  onReject={(callId, reason) =>
                    void pushOps([{ type: "call.reject", payload: { id: callId, reason: reason || undefined } }])
                  }
                />
              )}
            </>
          ) : null}
          {error ? (
            <Alert className="mt-4" color="failure" role="status">
              {error}
            </Alert>
          ) : null}
        </main>
      </Page>
      {showBar ? (
        <ReviewActionBar
          leftLabel={atEnd ? "Back to beginning" : "Skip"}
          onLeft={atEnd ? backToBeginning : skip}
          leftDisabled={busy || answerBusy}
          showSubmit={current?.kind === "question"}
          submitDisabled={!canSubmit || answerBusy}
          formId={questionFormId}
          showApproveAll={pendingApprovals.length > 0}
          approveAllDisabled={busy}
          onApproveAll={() =>
            void pushOps(
              pendingApprovals.map((call) => ({
                type: "call.approve" as const,
                payload: { id: call.id },
              })),
            )
          }
        />
      ) : null}
    </div>
  );
}
