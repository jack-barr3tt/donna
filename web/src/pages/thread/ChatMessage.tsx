import type { Message } from "../../api/generated";
import { ClampedMarkdown } from "../../components/ClampedMarkdown";

export function ChatMessage({ message }: { message: Message }) {
  return (
    <article className="min-w-0 border border-[#d7d0c4] bg-[#fffdf8] px-4 py-3">
      <p className="mt-0 mb-1 text-sm text-[#5c5348]">You</p>
      {message.body ? (
        <ClampedMarkdown key={message.id}>{message.body}</ClampedMarkdown>
      ) : (
        <p className="m-0">(no text)</p>
      )}
    </article>
  );
}
