import { Alert, ToggleSwitch } from "flowbite-react";
import { useMemo, useState } from "react";
import { useGetToolUsage } from "../../api/generated";
import { requestError } from "../../api/errors";
import { ToolUsageGroupTable } from "./ToolUsageGroupTable";
import { UsageChart } from "./UsageChart";

type ToolUsageGroupBy = "server" | "tool";

function formatCount(value: number): string {
  return value.toLocaleString();
}

export function ToolUsage() {
  const [groupBy, setGroupBy] = useState<ToolUsageGroupBy>("server");
  const tools = useGetToolUsage(undefined, {
    query: {
      refetchOnMount: "always",
      refetchOnWindowFocus: true,
    },
  });
  const toolData = tools.data;
  const toolsEmpty = (toolData?.totals.calls ?? 0) === 0;
  const rows = useMemo(() => {
    if (!toolData) {
      return [];
    }

    if (groupBy === "server") {
      return toolData.by_server;
    }

    return toolData.by_tool.map((row) => ({
      name: `${row.server}.${row.tool}`,
      calls: row.calls,
      failed: row.failed,
    }));
  }, [groupBy, toolData]);
  const series = useMemo(() => {
    if (!toolData) {
      return [];
    }

    if (groupBy === "tool") {
      return toolData.series.map((point) => ({
        start: point.start,
        group: `${point.server}.${point.tool}`,
        value: point.calls,
      }));
    }

    const totals = new Map<string, number>();
    for (const point of toolData.series) {
      const key = `${point.start}\0${point.server}`;
      totals.set(key, (totals.get(key) ?? 0) + point.calls);
    }

    return toolData.by_server
      .filter((server) => server.calls > 0)
      .flatMap((server) => {
        const starts = [...new Set(toolData.series.map((point) => point.start))];
        return starts.map((start) => ({
          start,
          group: server.name,
          value: totals.get(`${start}\0${server.name}`) ?? 0,
        }));
      });
  }, [groupBy, toolData]);

  return (
    <section>
      <div className="mb-4 flex items-center gap-3" role="group" aria-label="Group tool usage">
        <span>By server</span>
        <ToggleSwitch
          checked={groupBy === "tool"}
          label="By tool"
          onChange={(checked) => setGroupBy(checked ? "tool" : "server")}
        />
      </div>
      <p className="mb-4">
        Call counts from every MCP tool Donna runs. The default range is the
        last seven days.
      </p>
      {tools.isError ? (
        <Alert className="mb-4" color="failure" role="status">
          {requestError(tools.error, "Could not load tool usage.")}
        </Alert>
      ) : null}
      {tools.isPending ? <p className="text-[#5c5348]">Loading tool usage…</p> : null}
      {toolData ? (
        <>
          <dl className="mb-6 grid gap-3 sm:grid-cols-2">
            <div>
              <dt className="text-[#5c5348]">Calls</dt>
              <dd className="text-2xl">{formatCount(toolData.totals.calls)}</dd>
            </div>
            <div>
              <dt className="text-[#5c5348]">Failed</dt>
              <dd className="text-2xl">{formatCount(toolData.totals.failed)}</dd>
            </div>
          </dl>
          {toolsEmpty ? (
            <p className="mb-3 text-[#5c5348]">No tool calls in this range yet.</p>
          ) : null}
          <UsageChart
            series={series}
            bucket={toolData.bucket}
            valueName="calls"
            ariaLabel={
              groupBy === "server"
                ? "Tool usage over time by server"
                : "Tool usage over time by tool"
            }
          />
          <ToolUsageGroupTable
            title={groupBy === "server" ? "By server" : "By tool"}
            rows={rows}
          />
        </>
      ) : null}
    </section>
  );
}
