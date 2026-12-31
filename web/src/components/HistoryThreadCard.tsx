import type { Thread } from "../api/generated";
import { formatCaptureDateTime, historyEvents } from "../lib/history";
import { AgentMarkdown } from "./Markdown";
import { AttachmentThumb } from "./AttachmentThumb";
import { HistoryEvent } from "./HistoryEvent";
import { OpenThreadButton } from "./OpenThreadButton";

export function HistoryThreadCard({
  thread,
  showOpenThread = true,
}: {
  thread: Thread;
  showOpenThread?: boolean;
}) {
  const events = historyEvents(thread);
  const attachments = thread.attachments ?? [];

  return (
    <article className="min-w-0 border border-[#d7d0c4] bg-[#fffdf8] px-4 py-3">
      <div className="mb-3 flex items-start justify-between gap-3">
        <div className="min-w-0">
          <p className="mt-0 mb-2 text-sm text-[#5c5348]">
            {formatCaptureDateTime(thread.captured_at, thread.captured_tz)}
          </p>
          {thread.body ? <AgentMarkdown>{thread.body}</AgentMarkdown> : <p className="m-0">(no text)</p>}
        </div>
        {showOpenThread ? <OpenThreadButton threadId={thread.id} /> : null}
      </div>
      {attachments.length > 0 ? (
        <div className="mb-3 flex flex-wrap gap-2">
          {attachments.map((attachment) => (
            <AttachmentThumb key={attachment.id} attachment={attachment} />
          ))}
        </div>
      ) : null}
      {events.length > 0 ? (
        <ul className="m-0 grid min-w-0 list-none gap-2 p-0">
          {events.map((event) => (
            <li key={event.id} className="min-w-0">
              <HistoryEvent event={event} />
            </li>
          ))}
        </ul>
      ) : null}
    </article>
  );
}
