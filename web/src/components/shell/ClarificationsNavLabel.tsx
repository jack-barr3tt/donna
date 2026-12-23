import { useListCaptures } from "../../api/generated";
import { loadSettings } from "../../lib/settings";

export function ClarificationsNavLabel() {
  const hasKey = Boolean(loadSettings().apiKey);
  const captures = useListCaptures(undefined, {
    query: {
      enabled: hasKey,
      refetchInterval: 5000,
      refetchOnWindowFocus: true,
    },
  });
  const count = (captures.data ?? []).filter((capture) => capture.status === "clarifying").length;

  return count > 0 ? `Clarifications (${count})` : "Clarifications";
}
