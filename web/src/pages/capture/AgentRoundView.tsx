import { Button } from "flowbite-react";
import type { AgentRound } from "../../api/generated";
import { QuestionCard } from "../../components/QuestionCard";
import { ToolCallCard } from "../../components/ToolCallCard";
import { outcomeLabel } from "../../lib/round";

export function AgentRoundView({
  round,
  showRound,
  busy,
  onApprove,
  onReject,
  onApproveAll,
}: {
  round: AgentRound;
  showRound: boolean;
  busy?: boolean;
  onApprove?: (callId: string) => void;
  onReject?: (callId: string, reason: string) => void;
  onApproveAll?: () => void;
}) {
  const errors = (round.validation_errors ?? []).filter((item): item is string => Boolean(item));
  const calls = round.calls ?? [];
  const questions = round.questions ?? [];

  return (
    <section className="mb-6">
      {showRound ? <h2 className="mb-2 text-[1.2rem]">Round {round.round}</h2> : null}
      {round.summary ? (
        <>
          <h2 className="mb-2 text-[1.2rem]">Summary</h2>
          <p className="mt-0">{round.summary}</p>
        </>
      ) : null}
      {round.plan?.summary && round.plan.summary !== round.summary ? (
        <>
          <h2 className="mb-2 text-[1.2rem]">Plan</h2>
          <p className="mt-0">{round.plan.summary}</p>
        </>
      ) : null}
      {round.outcome ? (
        <p className="text-[#5c5348]">
          Outcome · {outcomeLabel(round.outcome)}
        </p>
      ) : null}
      {errors.length > 0 ? (
        <ul className="mt-0">
          {errors.map((item) => (
            <li key={item}>{item}</li>
          ))}
        </ul>
      ) : null}
      {questions.length > 0 ? (
        <>
          <h2 className="mb-2 text-[1.2rem]">Questions</h2>
          <ul className="m-0 mb-3 grid list-none gap-3 p-0">
            {questions.map((question) => (
              <li key={question.id}>
                <QuestionCard question={question} />
              </li>
            ))}
          </ul>
        </>
      ) : null}
      {calls.length > 0 ? (
        <>
          <h2 className="mb-2 text-[1.2rem]">Calls</h2>
          {onApproveAll && calls.filter((call) => call.status === "proposed").length > 1 ? (
            <p className="mt-0 mb-3">
              <Button type="button" disabled={busy} onClick={onApproveAll}>
                Approve all
              </Button>
            </p>
          ) : null}
          <ul className="m-0 grid list-none gap-3 p-0">
            {calls.map((call) => (
              <li key={call.id}>
                <ToolCallCard
                  call={call}
                  busy={busy}
                  onApprove={onApprove ? () => onApprove(call.id) : undefined}
                  onReject={onReject ? (reason) => onReject(call.id, reason) : undefined}
                />
              </li>
            ))}
          </ul>
        </>
      ) : null}
    </section>
  );
}
