import { Accordion, AccordionContent, AccordionPanel, AccordionTitle } from "flowbite-react";
import { HiOutlineQuestionMarkCircle, HiOutlineWrenchScrewdriver } from "react-icons/hi2";
import { ToolCallCard } from "./ToolCallCard";
import { formatAnswer } from "../lib/questions";
import type { Question, ToolCall } from "../api/generated";

export type MessageEventItem =
  | { kind: "question"; id: string; title: string; question: Question }
  | { kind: "call"; id: string; title: string; call: ToolCall };

export function MessageEvent({
  event,
  busy,
  onApprove,
  onReject,
}: {
  event: MessageEventItem;
  busy?: boolean;
  onApprove?: () => void;
  onReject?: (reason: string) => void;
}) {
  const question = event.kind === "question";
  const Icon = question ? HiOutlineQuestionMarkCircle : HiOutlineWrenchScrewdriver;
  const awaitingApproval = event.kind === "call" && event.call.status === "proposed";

  return (
    <Accordion
      collapseAll={!awaitingApproval}
      className="min-w-0 **:data-[testid=flowbite-accordion-heading]:min-w-0 **:data-[testid=flowbite-accordion-heading]:flex-1"
    >
      <AccordionPanel>
        <AccordionTitle as="h3">
          <span className="flex min-w-0 items-start gap-2 pr-2">
            <Icon className="mt-0.5 h-4 w-4 shrink-0 text-[#5c5348]" aria-hidden />
            <span className="sr-only">{question ? "Question: " : "Tool call: "}</span>
            <span className="min-w-0 wrap-break-word">{event.title}</span>
          </span>
        </AccordionTitle>
        <AccordionContent className="min-w-0">
          {event.kind === "question" ? (
            <p className="m-0 wrap-break-word">
              {event.question.status === "open" ? "Needs answer" : formatAnswer(event.question)}
            </p>
          ) : (
            <ToolCallCard call={event.call} busy={busy} onApprove={onApprove} onReject={onReject} />
          )}
        </AccordionContent>
      </AccordionPanel>
    </Accordion>
  );
}
