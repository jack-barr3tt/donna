import { useListPlans } from "../../api/generated";
import { loadSettings } from "../../lib/settings";

export function ApprovalsNavLabel() {
  const hasKey = Boolean(loadSettings().apiKey);
  const plans = useListPlans({
    query: {
      enabled: hasKey,
      refetchInterval: 5000,
      refetchOnWindowFocus: true,
    },
  });
  const count = plans.data?.length ?? 0;

  return count > 0 ? `Approvals (${count})` : "Approvals";
}
