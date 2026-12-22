import type { TriageRound } from "../../api/generated";
import { ActionCard } from "../../components/ActionCard";
import { outcomeLabel, planField } from "../../lib/plan";

export function TriageRoundView({
  round,
  showRound,
}: {
  round: TriageRound;
  showRound: boolean;
}) {
  const summary = planField(round.plan, "summary");
  const interpretation = planField(round.plan, "interpretation");
  const errors = (round.validation_errors ?? []).filter((item): item is string => Boolean(item));

  return (
    <section className="mb-6">
      {showRound ? <h2 className="mb-2 text-[1.2rem]">Round {round.round}</h2> : null}
      {summary ? (
        <>
          <h2 className="mb-2 text-[1.2rem]">Summary</h2>
          <p className="mt-0">{summary}</p>
        </>
      ) : null}
      {interpretation ? (
        <>
          <h2 className="mb-2 text-[1.2rem]">Interpretation</h2>
          <p className="mt-0 whitespace-pre-wrap">{interpretation}</p>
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
      {round.actions.length > 0 ? (
        <>
          <h2 className="mb-2 text-[1.2rem]">Actions</h2>
          <ul className="m-0 grid list-none gap-3 p-0">
            {round.actions.map((action) => (
              <li key={action.id}>
                <ActionCard
                  display={action.display}
                  rationale={action.rationale}
                  status={action.status}
                />
              </li>
            ))}
          </ul>
        </>
      ) : null}
    </section>
  );
}
