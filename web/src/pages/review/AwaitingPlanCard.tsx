import type { AwaitingPlan } from "../../api/generated";
import { ClampedMarkdown } from "../../components/ClampedMarkdown";
import { OpenThreadButton } from "../../components/OpenThreadButton";
import { ToolCallCard } from "../../components/ToolCallCard";

export function AwaitingPlanCard({
  plan,
  busy,
  onApprove,
  onReject,
}: {
  plan: AwaitingPlan;
  busy: boolean;
  onApprove: (callId: string) => void;
  onReject: (callId: string, reason: string) => void;
}) {
  return (
    <article className="min-w-0 border border-[#d7d0c4] bg-[#fffdf8] px-4 py-3">
      <div className="mb-3 flex min-w-0 items-start justify-between gap-3">
        <div className="min-w-0 flex-1">
          {plan.thread_body ? (
            <ClampedMarkdown key={plan.thread_id}>{plan.thread_body}</ClampedMarkdown>
          ) : (
            <p className="m-0">(no text)</p>
          )}
        </div>
        <OpenThreadButton threadId={plan.thread_id} />
      </div>
      <div className="mb-2 min-w-0 text-[1.2rem] font-semibold">
        <ClampedMarkdown key={plan.id}>{plan.summary}</ClampedMarkdown>
      </div>
      <ul className="m-0 grid min-w-0 list-none gap-3 p-0">
        {plan.calls.map((call) => (
          <li key={call.id} className="min-w-0">
            <ToolCallCard
              call={call}
              busy={busy}
              onApprove={() => onApprove(call.id)}
              onReject={(reason) => onReject(call.id, reason)}
            />
          </li>
        ))}
      </ul>
    </article>
  );
}
