import { Alert } from "flowbite-react";
import { useGetInferenceUsageInfinite } from "../../api/generated";
import { requestError } from "../../api/errors";
import { LoadMore } from "../../components/LoadMore";
import { UsageChart } from "./UsageChart";
import { UsageGroupTable } from "./UsageGroupTable";

function purposeLabel(purpose: string): string {
  return purpose.replaceAll("_", " ");
}

function formatCount(value: number): string {
  return value.toLocaleString();
}

export function TokenUsage() {
  const usage = useGetInferenceUsageInfinite(undefined, {
    query: {
      refetchOnMount: "always",
      refetchOnWindowFocus: true,
      initialPageParam: undefined,
      getNextPageParam: (lastPage) => lastPage.recent_cursor,
    },
  });
  const data = usage.data?.pages[0];
  const recent = usage.data?.pages.flatMap((page) => page.recent) ?? [];
  const empty = (data?.totals.calls ?? 0) === 0;

  return (
    <section>
      <p className="mb-4">
        Token counts from every chat and embedding call Donna makes. The default
        range is the last seven days.
      </p>
      {usage.isError ? (
        <Alert className="mb-4" color="failure" role="status">
          {requestError(usage.error, "Could not load inference usage.")}
        </Alert>
      ) : null}
      {usage.isPending ? <p className="text-[#5c5348]">Loading usage…</p> : null}
      {data ? (
        <>
          <dl className="mb-6 grid gap-3 sm:grid-cols-3">
            <div>
              <dt className="text-[#5c5348]">Calls</dt>
              <dd className="text-2xl">{formatCount(data.totals.calls)}</dd>
            </div>
            <div>
              <dt className="text-[#5c5348]">Prompt tokens</dt>
              <dd className="text-2xl">{formatCount(data.totals.prompt_tokens)}</dd>
            </div>
            <div>
              <dt className="text-[#5c5348]">Total tokens</dt>
              <dd className="text-2xl">{formatCount(data.totals.total_tokens)}</dd>
            </div>
          </dl>
          {empty ? (
            <p className="mb-3 text-[#5c5348]">No inference calls in this range yet.</p>
          ) : null}
          <UsageChart
            series={data.series.map((point) => ({
              start: point.start,
              group: point.purpose,
              value: point.total_tokens,
            }))}
            bucket={data.bucket}
            valueName="tokens"
            ariaLabel="Token usage over time by purpose"
          />
          <UsageGroupTable title="By purpose" rows={data.by_purpose} />
          <UsageGroupTable title="By model" rows={data.by_model} />
          <section className="mt-8">
            <h2 className="mb-3 text-lg">Recent calls</h2>
            {recent.length === 0 ? (
              <p className="text-[#5c5348]">No calls in this range.</p>
            ) : (
              <ul className="grid gap-2">
                {recent.map((call) => (
                  <li key={call.id} className="border-b border-[#e6dfd2] py-2">
                    <p>
                      {purposeLabel(call.purpose)} · {call.model || "unknown model"} ·{" "}
                      {formatCount(call.total_tokens)} tokens
                    </p>
                    <p className="text-sm text-[#5c5348]">
                      {new Date(call.created_at).toLocaleString()}
                      {call.ok ? "" : ` · ${call.error || "failed"}`}
                    </p>
                  </li>
                ))}
              </ul>
            )}
            <LoadMore
              hasMore={Boolean(usage.hasNextPage)}
              loading={usage.isFetchingNextPage}
              onLoadMore={() => void usage.fetchNextPage()}
            />
          </section>
        </>
      ) : null}
    </section>
  );
}
