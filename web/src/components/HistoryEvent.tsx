import { Accordion, AccordionContent, AccordionPanel, AccordionTitle } from "flowbite-react";
import { HiOutlineQuestionMarkCircle, HiOutlineWrenchScrewdriver } from "react-icons/hi2";
import { ToolCallCard } from "./ToolCallCard";
import { formatAnswer } from "../lib/clarifications";
import type { HistoryEvent as HistoryEventItem } from "../lib/history";

export function HistoryEvent({ event }: { event: HistoryEventItem }) {
  const clarification = event.kind === "clarification";
  const Icon = clarification ? HiOutlineQuestionMarkCircle : HiOutlineWrenchScrewdriver;

  return (
    <Accordion collapseAll>
      <AccordionPanel>
        <AccordionTitle as="h3">
          <span className="flex min-w-0 items-start gap-2 pr-2">
            <Icon className="mt-0.5 h-4 w-4 shrink-0 text-[#5c5348]" aria-hidden />
            <span className="sr-only">{clarification ? "Clarification: " : "Tool call: "}</span>
            <span>{event.title}</span>
          </span>
        </AccordionTitle>
        <AccordionContent>
          {event.kind === "clarification" ? (
            <p className="m-0">
              {event.question.status === "open" ? "Needs answer" : formatAnswer(event.question)}
            </p>
          ) : (
            <ToolCallCard call={event.call} />
          )}
        </AccordionContent>
      </AccordionPanel>
    </Accordion>
  );
}
