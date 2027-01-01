import type { Message } from "../api/generated";
import { ClampedMarkdown } from "./ClampedMarkdown";

export function ChatMessage({
  message,
  framed = true,
}: {
  message: Message;
  framed?: boolean;
}) {
  const body = (
    <>
      <p className="mt-0 mb-1 text-sm text-[#5c5348]">You</p>
      {message.body ? (
        <ClampedMarkdown key={message.id}>{message.body}</ClampedMarkdown>
      ) : (
        <p className="m-0">(no text)</p>
      )}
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
