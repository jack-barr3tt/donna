import { Alert } from "flowbite-react";
import { useListCaptures, type Capture } from "../../api/generated";
import { requestError } from "../../api/errors";
import { useAuth } from "../../components/useAuth";
import { HistoryCaptureCard } from "../../components/HistoryCaptureCard";
import { Page } from "../../components/Page";
import { isFinalStatus } from "../../lib/inbox";
import { captureDayKey, formatCaptureDay } from "../../lib/history";
import { DayRule } from "./DayRule";

type HistoryDay = {
  day: string;
  label: string;
  captures: Capture[];
};

function groupByDay(captures: Capture[]): HistoryDay[] {
  const groups: HistoryDay[] = [];
  for (const capture of captures) {
    const day = captureDayKey(capture.captured_at, capture.captured_tz);
    const last = groups[groups.length - 1];
    if (!last || last.day !== day) {
      groups.push({
        day,
        label: formatCaptureDay(capture.captured_at, capture.captured_tz),
        captures: [capture],
      });
      continue;
    }
    last.captures.push(capture);
  }
  return groups;
}

export function History() {
  const { loggedIn } = useAuth();
  const capturesQuery = useListCaptures(undefined, {
    query: {
      enabled: loggedIn,
      refetchInterval: 5000,
      refetchOnWindowFocus: true,
    },
  });
  const captures = [...(capturesQuery.data ?? [])].filter((capture) => isFinalStatus(capture.status)).reverse();
  const days = groupByDay(captures);

  return (
    <Page>
      <main className="max-w-xl">
        <h1 className="mb-2 text-[1.6rem]">History</h1>
        {capturesQuery.isPending ? <p>Loading…</p> : null}
        {capturesQuery.isError ? (
          <Alert color="failure" role="status">
            {requestError(capturesQuery.error, "Could not load history.")}
          </Alert>
        ) : null}
        {loggedIn && capturesQuery.isSuccess && captures.length === 0 ? <p>No resolved captures yet.</p> : null}
        {days.map((group) => (
          <section key={group.day} className="mb-6">
            <DayRule label={group.label} />
            <ul className="m-0 grid list-none gap-4 p-0">
              {group.captures.map((capture) => (
                <li key={capture.id}>
                  <HistoryCaptureCard capture={capture} />
                </li>
              ))}
            </ul>
          </section>
        ))}
      </main>
    </Page>
  );
}
