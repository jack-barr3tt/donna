import type { ToolCall } from "../api/generated";
import { callStatusLabel } from "../lib/callStatus";
import { CallDecision } from "./CallDecision";

export function ToolCallCard({
  call,
  busy,
  onApprove,
  onReject,
}: {
  call: ToolCall;
  busy?: boolean;
  onApprove?: () => void;
  onReject?: (reason: string) => void;
}) {
  const args = JSON.stringify(call.arguments ?? {}, null, 2);
  const canDecide = call.status === "proposed" && onApprove && onReject;
  const canRejectRule = call.status === "approved" && call.decided_by === "rule" && onReject;

  return (
    <article className="min-w-0 border border-[#d7d0c4] bg-[#fffdf8] px-4 py-3">
      <p className="m-0 wrap-break-word">{call.summary || `${call.server}.${call.tool}`}</p>
      <p className="mt-1 mb-0 wrap-break-word text-sm text-[#5c5348]">
        {call.server}.{call.tool} · {callStatusLabel(call.status)}
        {call.decided_by === "rule" ? " · approved by rule" : ""}
      </p>
      <pre className="mt-2 mb-0 min-w-0 max-w-full overflow-x-auto text-sm wrap-break-word whitespace-pre-wrap">{args}</pre>
      {call.result ? <p className="mt-2 mb-0 wrap-break-word whitespace-pre-wrap">{call.result}</p> : null}
      {call.error ? <p className="mt-2 mb-0 wrap-break-word text-[#5c5348]">{call.error}</p> : null}
      {call.reject_reason ? (
        <p className="mt-2 mb-0 wrap-break-word text-[#5c5348]">Rejected: {call.reject_reason}</p>
      ) : null}
      {canDecide ? (
        <CallDecision id={call.id} busy={Boolean(busy)} onApprove={onApprove} onReject={onReject} />
      ) : null}
      {canRejectRule ? (
        <CallDecision id={call.id} busy={Boolean(busy)} onReject={onReject} />
      ) : null}
    </article>
  );
}
