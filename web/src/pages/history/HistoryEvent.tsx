import { Accordion, AccordionContent, AccordionPanel, AccordionTitle, Button } from "flowbite-react";
import { ToolCallCard } from "../../components/ToolCallCard";
import { formatAnswer } from "../../lib/clarifications";
import type { HistoryEvent as HistoryEventItem } from "../../lib/history";

export function HistoryEvent({
  event,
  busy,
  onUndo,
}: {
  event: HistoryEventItem;
  busy?: boolean;
  onUndo?: () => void;
}) {
  return (
    <Accordion collapseAll>
      <AccordionPanel>
        <AccordionTitle as="h3">{event.title}</AccordionTitle>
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
