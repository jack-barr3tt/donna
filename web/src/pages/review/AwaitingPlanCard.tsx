import { Link } from "@tanstack/react-router";
import { Button } from "flowbite-react";
import type { AwaitingPlan } from "../../api/generated";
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
        <p className="m-0 whitespace-pre-wrap">{plan.capture_body || "(no text)"}</p>
        <Button
          {...({
            as: Link,
            to: "/captures/$captureId",
            params: { captureId: plan.capture_id },
          } as unknown as { href: string })}
          color="alternative"
          className="h-auto shrink-0 px-2 py-0.5 text-sm"
        >
          Open capture
        </Button>
      </div>
      <h2 className="mb-2 text-[1.2rem]">{plan.summary}</h2>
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
