import type { ToolCall } from "../api/generated";
import { callStatusLabel } from "../lib/round";

export function ToolCallCard({ call }: { call: ToolCall }) {
  const args = JSON.stringify(call.arguments ?? {}, null, 2);

  return (
    <article className="border border-[#d7d0c4] bg-[#fffdf8] px-4 py-3">
      <p className="m-0">{call.summary || `${call.server}.${call.tool}`}</p>
      <p className="mt-1 mb-0 text-sm text-[#5c5348]">
        {call.server}.{call.tool} · {callStatusLabel(call.status)}
      </p>
      <pre className="mt-2 mb-0 overflow-x-auto text-sm whitespace-pre-wrap">{args}</pre>
      {call.result ? <p className="mt-2 mb-0 whitespace-pre-wrap">{call.result}</p> : null}
      {call.error ? <p className="mt-2 mb-0 text-[#5c5348]">{call.error}</p> : null}
    </article>
  );
}
