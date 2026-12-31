import { Spinner } from "flowbite-react";
import { threadBusy, threadStatusLabel } from "../../lib/thread";

export function ChatStatus({ status, connected }: { status?: string; connected: boolean }) {
  const busy = Boolean(status && threadBusy(status));
  const waiting = !status && !connected;
  const label = status ? threadStatusLabel(status) : connected ? "Live" : "Connecting…";

  return (
    <p className="mt-0 mb-3 flex items-center gap-2 text-sm text-[#5c5348]" role="status">
      {busy || waiting ? <Spinner size="sm" color="gray" aria-hidden role="presentation" /> : null}
      <span>
        {label}
        {status && !connected ? " · reconnecting" : ""}
      </span>
    </p>
  );
}
