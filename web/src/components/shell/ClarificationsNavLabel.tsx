import { useListCaptures } from "../../api/generated";
import { useAuth } from "../useAuth";

export function ClarificationsNavLabel() {
  const { loggedIn } = useAuth();
  const captures = useListCaptures(undefined, {
    query: {
      enabled: loggedIn,
      refetchInterval: 5000,
      refetchOnWindowFocus: true,
    },
  });
  const count = (captures.data ?? []).filter((capture) => capture.status === "clarifying").length;

  return count > 0 ? `Clarifications (${count})` : "Clarifications";
}
