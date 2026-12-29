import type { AwaitingPlan, Thread, ToolServer } from "../api/generated";

export type ReviewItem =
  | { kind: "tools"; id: string; at: string; servers: ToolServer[] }
  | { kind: "question"; id: string; at: string; thread: Thread }
  | { kind: "approval"; id: string; at: string; plan: AwaitingPlan };

export function unavailableServers(servers: ToolServer[]): ToolServer[] {
  return servers.filter((server) => !server.healthy);
}

export function reviewItems(threads: Thread[], plans: AwaitingPlan[], servers: ToolServer[] = []): ReviewItem[] {
  const down = unavailableServers(servers);
  const items: ReviewItem[] = [
    ...threads
      .filter((thread) => thread.status === "clarifying")
      .map((thread) => ({
        kind: "question" as const,
        id: `question:${thread.id}`,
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
  if (down.length > 0) {
    items.unshift({
      kind: "tools",
      id: "tools",
      at: "",
      servers: down,
    });
  }
  return items;
}

export function reviewKindLabel(kind: ReviewItem["kind"]): string {
  switch (kind) {
    case "tools":
      return "Needs tools";
    case "question":
      return "Needs answer";
    case "approval":
      return "Needs approval";
  }
}
