import type { ToolUsageGroup } from "../../api/generated";

function formatCount(value: number): string {
  return value.toLocaleString();
}

export function ToolUsageGroupTable({ title, rows }: { title: string; rows: ToolUsageGroup[] }) {
  return (
    <section className="mt-8">
      <h2 className="mb-3 text-lg">{title}</h2>
      {rows.length === 0 ? (
        <p className="text-[#5c5348]">No calls in this range.</p>
      ) : (
        <table className="w-full border-collapse text-left">
          <thead>
            <tr className="border-b border-[#c4bbae]">
              <th className="py-2 pr-3 font-normal">Name</th>
              <th className="py-2 pr-3 font-normal">Calls</th>
              <th className="py-2 font-normal">Failed</th>
            </tr>
          </thead>
          <tbody>
            {rows.map((row) => (
              <tr key={row.name} className="border-b border-[#e6dfd2]">
                <td className="py-2 pr-3">{row.name}</td>
                <td className="py-2 pr-3">{formatCount(row.calls)}</td>
                <td className="py-2">{formatCount(row.failed)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </section>
  );
}
