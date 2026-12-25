import type { AwaitingPlan, Capture } from "../api/generated";

export type ReviewItem =
  | { kind: "clarification"; id: string; at: string; capture: Capture }
  | { kind: "approval"; id: string; at: string; plan: AwaitingPlan };

export function reviewItems(captures: Capture[], plans: AwaitingPlan[]): ReviewItem[] {
  const items: ReviewItem[] = [
    ...captures
      .filter((capture) => capture.status === "clarifying")
      .map((capture) => ({
        kind: "clarification" as const,
        id: `clarification:${capture.id}`,
        at: capture.captured_at,
        capture,
      })),
    ...plans.map((plan) => ({
      kind: "approval" as const,
      id: `approval:${plan.id}`,
      at: plan.created_at,
      plan,
    })),
  ];
  items.sort((left, right) => {
    const byTime = left.at.localeCompare(right.at);
    if (byTime !== 0) {
      return byTime;
    }
    return left.id.localeCompare(right.id);
  });
  return items;
}
