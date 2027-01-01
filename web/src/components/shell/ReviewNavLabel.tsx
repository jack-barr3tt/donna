import { Badge } from "flowbite-react";
import { useListPlans, useListThreads, useListTools } from "../../api/generated";
import { unavailableServers } from "../../lib/review";
import { useAuth } from "../useAuth";

export function ReviewNavLabel() {
  const { loggedIn } = useAuth();
  const threads = useListThreads(
    { status: "clarifying", limit: 1 },
    {
      query: {
        enabled: loggedIn,
        refetchInterval: 5000,
        refetchOnWindowFocus: true,
      },
    },
  );
  const plans = useListPlans({
    query: {
      enabled: loggedIn,
      refetchInterval: 5000,
      refetchOnWindowFocus: true,
    },
  });
  const tools = useListTools({
    query: {
      enabled: loggedIn,
      refetchInterval: 5000,
      refetchOnWindowFocus: true,
    },
  });
  const count =
    (threads.data?.total ?? 0) +
    (plans.data?.length ?? 0) +
    (unavailableServers(tools.data ?? []).length > 0 ? 1 : 0);

  return (
    <span className="inline-flex items-center gap-1.5">
      Review
      {count > 0 ? (
        <Badge
          color="dark"
          className="min-w-[22px] justify-center rounded-none px-1 no-underline"
          aria-label={`${count} pending`}
        >
          {count}
        </Badge>
      ) : null}
    </span>
  );
}
