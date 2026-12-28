import type { AwaitingPlan, Thread } from "../api/generated";

export type ReviewItem =
  | { kind: "clarification"; id: string; at: string; thread: Thread }
  | { kind: "approval"; id: string; at: string; plan: AwaitingPlan };

export function reviewItems(threads: Thread[], plans: AwaitingPlan[]): ReviewItem[] {
  const items: ReviewItem[] = [
    ...threads
      .filter((thread) => thread.status === "clarifying")
      .map((thread) => ({
        kind: "clarification" as const,
        id: `clarification:${thread.id}`,
        at: thread.captured_at,
        thread,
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
