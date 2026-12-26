import { Accordion, AccordionContent, AccordionPanel, AccordionTitle, Button } from "flowbite-react";
import { HiOutlineQuestionMarkCircle, HiOutlineWrenchScrewdriver } from "react-icons/hi2";
import { ToolCallCard } from "./ToolCallCard";
import { formatAnswer } from "../lib/clarifications";
import type { HistoryEvent as HistoryEventItem } from "../lib/history";

export function HistoryEvent({
  event,
  busy,
  onUndo,
}: {
  event: HistoryEventItem;
  busy?: boolean;
  onUndo?: () => void;
}) {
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
            <>
              <ToolCallCard call={event.call} />
              {onUndo ? (
                <p className="mt-3 mb-0">
                  <Button color="light" type="button" disabled={busy} onClick={onUndo}>
                    Undo
                  </Button>
                </p>
              ) : null}
            </>
          )}
        </AccordionContent>
      </AccordionPanel>
    </Accordion>
  );
}
