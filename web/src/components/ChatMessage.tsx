import type { Message } from "../api/generated";
import { MessageEvent } from "./MessageEvent";
import { ClampedMarkdown } from "./ClampedMarkdown";
import { QuestionCard } from "./QuestionCard";
import { type AnswerDraft } from "../lib/questions";
import { ThreadImages } from "./ThreadImages";

export function ChatMessage({
  message,
  framed = true,
  editable = false,
  drafts = {},
  onDraft,
  busy,
  onApprove,
  onReject,
}: {
  message: Message;
  framed?: boolean;
  editable?: boolean;
  drafts?: Record<string, AnswerDraft>;
  onDraft?: (id: string, draft: AnswerDraft) => void;
  busy?: boolean;
  onApprove?: (callId: string) => void;
  onReject?: (callId: string, reason: string) => void;
}) {
  if (message.role === "user") {
    const body = (
      <>
        <p className="mt-0 mb-1 text-sm text-[#5c5348]">You</p>
        {message.body ? (
          <ClampedMarkdown key={message.id}>{message.body}</ClampedMarkdown>
        ) : (
          <p className="m-0">(no text)</p>
        )}
        <ThreadImages attachments={message.attachments} />
      </>
    );
    if (!framed) {
      return <div className="min-w-0">{body}</div>;
    }
    return (
      <article className="min-w-0 border border-[#d7d0c4] bg-[#fffdf8] px-4 py-3">
        {body}
      </article>
    );
  }

  return (
    <section className="grid min-w-0 gap-3">
      {message.body ? <ClampedMarkdown key={message.id}>{message.body}</ClampedMarkdown> : null}
      {(message.questions ?? []).map((question) =>
        editable && question.status === "open" ? (
          <QuestionCard
            key={question.id}
            question={question}
            editable
            draft={drafts[question.id]}
            onChange={(draft) => onDraft?.(question.id, draft)}
          />
        ) : (
          <MessageEvent
            key={question.id}
            event={{
              kind: "question",
              id: question.id,
              title: question.prompt,
              question,
            }}
          />
        ),
      )}
      {(message.calls ?? []).map((call) => (
        <MessageEvent
          key={call.id}
          event={{
            kind: "call",
            id: call.id,
            title: call.summary || `${call.server}.${call.tool}`,
            call,
          }}
          busy={busy}
          onApprove={onApprove ? () => onApprove(call.id) : undefined}
          onReject={onReject ? (reason) => onReject(call.id, reason) : undefined}
        />
      ))}
    </section>
  );
}
