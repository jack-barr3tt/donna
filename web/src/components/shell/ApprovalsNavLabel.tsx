import { useListPlans } from "../../api/generated";
import { useAuth } from "../useAuth";

export function ApprovalsNavLabel() {
  const { loggedIn } = useAuth();
  const plans = useListPlans({
    query: {
      enabled: loggedIn,
      refetchInterval: 5000,
      refetchOnWindowFocus: true,
    },
  });
  const count = plans.data?.length ?? 0;

  return count > 0 ? `Approvals (${count})` : "Approvals";
}
