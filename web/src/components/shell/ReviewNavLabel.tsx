import { useListThreads, useListPlans, useListTools } from "../../api/generated";
import { reviewItems } from "../../lib/review";
import { useAuth } from "../useAuth";

export function ReviewNavLabel() {
  const { loggedIn } = useAuth();
  const threads = useListThreads(undefined, {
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
  const tools = useListTools({
    query: {
      enabled: loggedIn,
      refetchInterval: 5000,
      refetchOnWindowFocus: true,
    },
  });
  const count = reviewItems(threads.data ?? [], plans.data ?? [], tools.data ?? []).length;

  return count > 0 ? `Review (${count})` : "Review";
}
