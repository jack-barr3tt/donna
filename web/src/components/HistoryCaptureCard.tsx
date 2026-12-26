import type { Capture } from "../api/generated";
import { formatCaptureDateTime, historyEvents } from "../lib/history";
import { AttachmentThumb } from "./AttachmentThumb";
import { HistoryEvent } from "./HistoryEvent";
import { OpenCaptureButton } from "./OpenCaptureButton";

export function HistoryCaptureCard({
  capture,
  showOpenCapture = true,
}: {
  capture: Capture;
  showOpenCapture?: boolean;
}) {
  const events = historyEvents(capture);
  const attachments = capture.attachments ?? [];

  return (
    <article className="border border-[#d7d0c4] bg-[#fffdf8] px-4 py-3">
      <div className="mb-3 flex items-start justify-between gap-3">
        <div>
          <p className="mt-0 mb-2 text-sm text-[#5c5348]">
            {formatCaptureDateTime(capture.captured_at, capture.captured_tz)}
          </p>
          <p className="m-0 whitespace-pre-wrap">{capture.body || "(no text)"}</p>
        </div>
        {showOpenCapture ? <OpenCaptureButton captureId={capture.id} /> : null}
      </div>
      {attachments.length > 0 ? (
        <div className="mb-3 flex flex-wrap gap-2">
          {attachments.map((attachment) => (
            <AttachmentThumb key={attachment.id} attachment={attachment} />
          ))}
        </div>
      ) : null}
      {events.length > 0 ? (
        <ul className="m-0 grid list-none gap-2 p-0">
          {events.map((event) => (
            <li key={event.id}>
              <HistoryEvent event={event} />
            </li>
          ))}
        </ul>
      ) : null}
    </article>
  );
}
