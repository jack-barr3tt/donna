import { useQueryClient } from "@tanstack/react-query";
import { Alert } from "flowbite-react";
import { useState } from "react";
import {
  getListFollowupsInfiniteQueryKey,
  useListFollowupsInfinite,
  useSyncPush,
  type Followup,
} from "../../api/generated";
import { requestError } from "../../api/errors";
import { LoadMore } from "../../components/LoadMore";
import { useAuth } from "../../components/useAuth";
import { FollowupCard } from "../../components/FollowupCard";
import { followupRejection } from "../../lib/followups";

export function Followups() {
  const { loggedIn } = useAuth();
  const queryClient = useQueryClient();
  const push = useSyncPush();
  const followupsQuery = useListFollowupsInfinite(undefined, {
    query: {
      enabled: loggedIn,
      refetchInterval: 5000,
      refetchOnWindowFocus: true,
      initialPageParam: undefined,
      getNextPageParam: (lastPage) => lastPage.cursor,
    },
  });
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const items = followupsQuery.data?.pages.flatMap((page) => page.followups) ?? [];
  const pending = items.filter((item) => item.status === "scheduled");
  const rest = items.filter((item) => item.status !== "scheduled");

  async function cancel(followup: Followup) {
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
        queryClient.invalidateQueries({ queryKey: getListFollowupsInfiniteQueryKey() }),
        followupsQuery.refetch(),
      ]);
    } catch (err) {
      setError(requestError(err, "Could not cancel the follow-up."));
    } finally {
      setBusy(false);
    }
  }

  return (
    <main>
      {followupsQuery.isPending ? <p>Loading…</p> : null}
      {followupsQuery.isError ? (
        <Alert color="failure" role="status">
          {requestError(followupsQuery.error, "Could not load follow-ups.")}
        </Alert>
      ) : null}
      {loggedIn && followupsQuery.isSuccess && items.length === 0 ? <p>Donna has not scheduled a follow-up.</p> : null}
      {pending.length > 0 ? (
        <section className="mb-6">
          <h2 className="mb-2 text-[1.2rem]">Scheduled</h2>
          <ul className="m-0 grid list-none gap-4 p-0">
            {pending.map((followup) => (
              <li key={followup.id}>
                <FollowupCard followup={followup} busy={busy} onCancel={() => void cancel(followup)} />
              </li>
            ))}
          </ul>
        </section>
      ) : null}
      {rest.length > 0 ? (
        <section>
          <h2 className="mb-2 text-[1.2rem]">Earlier</h2>
          <ul className="m-0 grid list-none gap-4 p-0">
            {rest.map((followup) => (
              <li key={followup.id}>
                <FollowupCard followup={followup} busy={busy} />
              </li>
            ))}
          </ul>
        </section>
      ) : null}
      <LoadMore
        hasMore={Boolean(followupsQuery.hasNextPage)}
        loading={followupsQuery.isFetchingNextPage}
        onLoadMore={() => void followupsQuery.fetchNextPage()}
      />
      {error ? (
        <Alert className="mt-4" color="failure" role="status">
          {error}
        </Alert>
      ) : null}
    </main>
  );
}
