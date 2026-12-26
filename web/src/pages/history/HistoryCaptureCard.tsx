import { Link } from "@tanstack/react-router";
import { Button } from "flowbite-react";
import type { Capture, ToolCall } from "../../api/generated";
import { isFinalStatus } from "../../lib/inbox";
import { formatCaptureDateTime, historyEvents } from "../../lib/history";
import { HistoryEvent } from "./HistoryEvent";

export function HistoryCaptureCard({
  capture,
  busy,
  onUndo,
}: {
  capture: Capture;
  busy: boolean;
  onUndo: (call: ToolCall) => void;
}) {
  const events = historyEvents(capture);

  return (
    <article className="border border-[#d7d0c4] bg-[#fffdf8] px-4 py-3">
      <div className="mb-3 flex items-start justify-between gap-3">
        <div>
          <p className="mt-0 mb-2 text-sm text-[#5c5348]">
            {formatCaptureDateTime(capture.captured_at, capture.captured_tz)}
          </p>
          <p className="m-0 whitespace-pre-wrap">{capture.body || "(no text)"}</p>
        </div>
        <Button
          {...({
            as: Link,
            to: "/captures/$captureId",
            params: { captureId: capture.id },
          } as unknown as { href: string })}
          color="alternative"
          className="h-auto shrink-0 px-2 py-0.5 text-sm"
        >
          Open capture
        </Button>
      </div>
      {events.length > 0 ? (
        <ul className="m-0 grid list-none gap-2 p-0">
          {events.map((event) => (
            <li key={event.id}>
              <HistoryEvent
                event={event}
                busy={busy}
                onUndo={
                  event.kind === "approval" &&
                  event.call.status === "done" &&
                  isFinalStatus(capture.status)
                    ? () => onUndo(event.call)
                    : undefined
                }
              />
            </li>
          ))}
        </ul>
      ) : null}
    </article>
  );
}
