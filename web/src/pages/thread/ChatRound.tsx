import type { AgentRound } from "../../api/generated";
import { HistoryEvent } from "../../components/HistoryEvent";
import { ClampedMarkdown } from "../../components/ClampedMarkdown";
import { QuestionCard } from "../../components/QuestionCard";
import { type AnswerDraft } from "../../lib/questions";
import { isReplyQuestion, replyText } from "../../lib/thread";

export function ChatRound({
  round,
  editable,
  drafts,
  onDraft,
  busy,
  onApprove,
  onReject,
}: {
  round: AgentRound;
  editable: boolean;
  drafts: Record<string, AnswerDraft>;
  onDraft: (id: string, draft: AnswerDraft) => void;
  busy: boolean;
  onApprove: (callId: string) => void;
  onReject: (callId: string, reason: string) => void;
}) {
  const replies = round.questions.filter(isReplyQuestion);
  const questions = round.questions.filter((question) => !isReplyQuestion(question));

  return (
    <section className="grid min-w-0 gap-3">
      {round.summary ? <ClampedMarkdown key={round.id}>{round.summary}</ClampedMarkdown> : null}
      {questions.map((question) =>
        editable && question.status === "open" ? (
          <QuestionCard
            key={question.id}
            question={question}
            editable
            draft={drafts[question.id]}
            onChange={(draft) => onDraft(question.id, draft)}
          />
        ) : (
          <HistoryEvent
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
      {(round.calls ?? []).map((call) => (
        <HistoryEvent
          key={call.id}
          event={{
            kind: "call",
            id: call.id,
            title: call.summary || `${call.server}.${call.tool}`,
            call,
          }}
          busy={busy}
          onApprove={() => onApprove(call.id)}
          onReject={(reason) => onReject(call.id, reason)}
        />
      ))}
      {replies.map((question) => (
        <article key={question.id} className="min-w-0 border border-[#d7d0c4] bg-[#fffdf8] px-4 py-3">
          <p className="mt-0 mb-1 text-sm text-[#5c5348]">You</p>
          {replyText(question) ? (
            <ClampedMarkdown key={question.id}>{replyText(question)}</ClampedMarkdown>
          ) : (
            <p className="m-0">(no text)</p>
          )}
        </article>
      ))}
    </section>
  );
}
