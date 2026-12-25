import { useListCaptures, useListPlans } from "../../api/generated";
import { useAuth } from "../useAuth";

export function ReviewNavLabel() {
  const { loggedIn } = useAuth();
  const captures = useListCaptures(undefined, {
    query: {
      enabled: loggedIn,
      refetchInterval: 5000,
      refetchOnWindowFocus: true,
    },
  });
  const plans = useListPlans({
    query: {
      enabled: loggedIn,
      refetchInterval: 5000,
      refetchOnWindowFocus: true,
    },
  });
  const count =
    (captures.data ?? []).filter((capture) => capture.status === "clarifying").length + (plans.data?.length ?? 0);

  return count > 0 ? `Review (${count})` : "Review";
}
