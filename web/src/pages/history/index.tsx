import { Alert } from "flowbite-react";
import { useListThreads, type Thread } from "../../api/generated";
import { requestError } from "../../api/errors";
import { useAuth } from "../../components/useAuth";
import { HistoryThreadCard } from "../../components/HistoryThreadCard";
import { Page } from "../../components/Page";
import { isFinalStatus } from "../../lib/inbox";
import { captureDayKey, formatCaptureDay } from "../../lib/history";
import { DayRule } from "./DayRule";

type HistoryDay = {
  day: string;
  label: string;
  threads: Thread[];
};

function groupByDay(threads: Thread[]): HistoryDay[] {
  const groups: HistoryDay[] = [];
  for (const thread of threads) {
    const day = captureDayKey(thread.captured_at, thread.captured_tz);
    const last = groups[groups.length - 1];
    if (!last || last.day !== day) {
      groups.push({
        day,
        label: formatCaptureDay(thread.captured_at, thread.captured_tz),
        threads: [thread],
      });
      continue;
    }
    last.threads.push(thread);
  }
  return groups;
}

export function History() {
  const { loggedIn } = useAuth();
  const threadsQuery = useListThreads(undefined, {
    query: {
      enabled: loggedIn,
      refetchInterval: 5000,
      refetchOnWindowFocus: true,
    },
  });
  const threads = [...(threadsQuery.data ?? [])].filter((thread) => isFinalStatus(thread.status)).reverse();
  const days = groupByDay(threads);

  return (
    <Page>
      <main className="min-w-0">
        <h1 className="mb-2 text-[1.6rem]">History</h1>
        {threadsQuery.isPending ? <p>Loading…</p> : null}
        {threadsQuery.isError ? (
          <Alert color="failure" role="status">
            {requestError(threadsQuery.error, "Could not load history.")}
          </Alert>
        ) : null}
        {loggedIn && threadsQuery.isSuccess && threads.length === 0 ? <p>No resolved threads yet.</p> : null}
        {days.map((group) => (
          <section key={group.day} className="mb-6 min-w-0">
            <DayRule label={group.label} />
            <ul className="m-0 grid min-w-0 list-none gap-4 p-0">
              {group.threads.map((thread) => (
                <li key={thread.id} className="min-w-0">
                  <HistoryThreadCard thread={thread} />
                </li>
              ))}
            </ul>
          </section>
        ))}
      </main>
    </Page>
  );
}
