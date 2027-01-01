import { useGetThread } from "../../api/generated";
import { ChatMessage } from "../../components/ChatMessage";
import { OpenThreadButton } from "../../components/OpenThreadButton";
import { useAuth } from "../../components/useAuth";
import { latestAwaitingPlan } from "../../lib/thread";

export function AwaitingPlanCard({
  threadId,
  busy,
  onApprove,
  onReject,
}: {
  threadId: string;
  busy: boolean;
  onApprove: (callId: string) => void;
  onReject: (callId: string, reason: string) => void;
}) {
  const { loggedIn } = useAuth();
  const threadQuery = useGetThread(threadId, {
    query: {
      enabled: loggedIn,
      refetchInterval: 5000,
      refetchOnWindowFocus: true,
    },
  });
  const thread = threadQuery.data;
  const awaiting = thread ? latestAwaitingPlan(thread) : undefined;
  const pending = awaiting?.calls ?? [];
  const tainted = Boolean(thread?.tainted);

  return (
    <article className="min-w-0 border border-[#d7d0c4] bg-[#fffdf8] px-4 py-3">
      <div className="mb-3 flex min-w-0 items-start justify-end">
        <OpenThreadButton threadId={threadId} />
      </div>
      {threadQuery.isPending ? <p>Loading…</p> : null}
      {thread ? (
        <div className="grid min-w-0 gap-3">
          {(thread.messages ?? []).map((message) => (
            <ChatMessage
              key={message.id}
              message={message}
              framed={false}
              busy={busy}
              onApprove={onApprove}
              onReject={onReject}
            />
          ))}
        </div>
      ) : null}
      {tainted ? (
        <p className="mt-3 mb-0 text-sm text-[#5c5348]">
          This thread is untrusted or has seen untrusted information, so Donna asks before making changes. Tools set to
          auto-approve still wait for your decision.
        </p>
      ) : null}
      {pending.length === 0 && thread && !threadQuery.isPending ? (
        <p className="mt-3 mb-0">(no pending calls)</p>
      ) : null}
    </article>
  );
}
