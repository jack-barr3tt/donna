import { Button } from "flowbite-react";
import type { AwaitingPlan } from "../../api/generated";
import { AgentMarkdown } from "../../components/Markdown";
import { OpenThreadButton } from "../../components/OpenThreadButton";
import { ToolCallCard } from "../../components/ToolCallCard";
import { proposedCalls } from "../../lib/approvals";

export function AwaitingPlanCard({
  plan,
  busy,
  onApprove,
  onReject,
  onApproveAll,
}: {
  plan: AwaitingPlan;
  busy: boolean;
  onApprove: (callId: string) => void;
  onReject: (callId: string, reason: string) => void;
  onApproveAll: () => void;
}) {
  const pending = proposedCalls(plan.calls);

  return (
    <article className="border border-[#d7d0c4] bg-[#fffdf8] px-4 py-3">
      <div className="mb-3 flex items-start justify-between gap-3">
        <p className="m-0 whitespace-pre-wrap">{plan.thread_body || "(no text)"}</p>
        <OpenThreadButton threadId={plan.thread_id} />
      </div>
      <div className="mb-2 text-[1.2rem] font-semibold">
        <AgentMarkdown>{plan.summary}</AgentMarkdown>
      </div>
      {pending.length > 1 ? (
        <p className="mt-0 mb-3">
          <Button type="button" disabled={busy} onClick={onApproveAll}>
            Approve all
          </Button>
        </p>
      ) : null}
      <ul className="m-0 grid list-none gap-3 p-0">
        {plan.calls.map((call) => (
          <li key={call.id}>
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
