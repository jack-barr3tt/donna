import type { AgentRound } from "../../api/generated";
import { ToolCallCard } from "../../components/ToolCallCard";
import { outcomeLabel } from "../../lib/round";

export function AgentRoundView({
  round,
  showRound,
}: {
  round: AgentRound;
  showRound: boolean;
}) {
  const errors = (round.validation_errors ?? []).filter((item): item is string => Boolean(item));
  const calls = round.plan?.calls ?? [];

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
      {calls.length > 0 ? (
        <>
          <h2 className="mb-2 text-[1.2rem]">Calls</h2>
          <ul className="m-0 grid list-none gap-3 p-0">
            {calls.map((call) => (
              <li key={call.id}>
                <ToolCallCard call={call} />
              </li>
            ))}
          </ul>
        </>
      ) : null}
    </section>
  );
}
