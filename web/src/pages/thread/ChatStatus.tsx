import { threadStatusLabel } from "../../lib/thread";

export function ChatStatus({ status, connected }: { status?: string; connected: boolean }) {
  if (!status) {
    return <p className="mt-0 mb-3 text-sm text-[#5c5348]">{connected ? "Live" : "Connecting…"}</p>;
  }

  return (
    <p className="mt-0 mb-3 text-sm text-[#5c5348]">
      {threadStatusLabel(status)}
      {connected ? "" : " · reconnecting"}
    </p>
  );
}
