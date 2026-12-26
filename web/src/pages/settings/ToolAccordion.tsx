import { Accordion, AccordionContent, AccordionPanel, AccordionTitle, Checkbox } from "flowbite-react";
import type { MouseEvent } from "react";
import type { ToolInfo } from "../../api/generated";
import { ToolAccessSelect } from "./ToolAccessSelect";
import { ToolRuleSelect } from "./ToolRuleSelect";

function stopToggle(event: MouseEvent) {
  event.stopPropagation();
}

export function ToolAccordion({
  server,
  tool,
  busy,
  editable,
  onEnabled,
  onAccess,
  onRule,
}: {
  server: string;
  tool: ToolInfo;
  busy: boolean;
  editable: boolean;
  onEnabled?: (tool: string, enabled: boolean) => void;
  onAccess?: (tool: string, access: "pure" | "impure") => void;
  onRule?: (tool: string, mode: "auto" | "manual") => void;
}) {
  const showRule = Boolean(onRule) && tool.access === "impure" && Boolean(tool.approval);
  const showAccess = editable && Boolean(onAccess);
  const showControls = showAccess || showRule;
  const titlePad = [
    editable ? "**:data-[testid=flowbite-accordion-heading]:pl-8" : "",
    showControls ? "**:data-[testid=flowbite-accordion-heading]:min-w-0 **:data-[testid=flowbite-accordion-heading]:flex-1" : "",
    showAccess && showRule
      ? "max-sm:**:data-[testid=flowbite-accordion-heading]:pb-24"
      : showControls
        ? "max-sm:**:data-[testid=flowbite-accordion-heading]:pb-10"
        : "",
    showAccess && showRule
      ? "sm:**:data-[testid=flowbite-accordion-heading]:pr-64"
      : showAccess
        ? "sm:**:data-[testid=flowbite-accordion-heading]:pr-40"
        : showRule
          ? "sm:**:data-[testid=flowbite-accordion-heading]:pr-40"
          : "",
  ]
    .filter(Boolean)
    .join(" ");

  return (
    <Accordion collapseAll>
      <AccordionPanel>
        <div className="relative">
          <AccordionTitle as="h4" className={titlePad || undefined}>
            <span className="min-w-0 wrap-break-word">
              {tool.name}
              {editable ? "" : tool.enabled ? "" : " · disabled"}
              {showAccess ? "" : ` · ${tool.access}`}
            </span>
          </AccordionTitle>
          {editable && onEnabled ? (
            <div
              className="absolute top-2 left-3 z-10 sm:top-1/2 sm:-translate-y-1/2"
              onClick={stopToggle}
              onMouseDown={stopToggle}
            >
              <Checkbox
                aria-label={`Enable ${tool.name}`}
                checked={tool.enabled}
                disabled={busy}
                onChange={(event) => onEnabled(tool.name, event.target.checked)}
              />
            </div>
          ) : null}
          {showControls ? (
            <div
              className="absolute right-10 bottom-2 left-10 z-10 flex min-w-0 flex-col items-stretch gap-2 sm:top-1/2 sm:bottom-auto sm:left-auto sm:flex-row sm:items-center sm:-translate-y-1/2"
              onClick={stopToggle}
              onMouseDown={stopToggle}
            >
              {showRule && onRule ? (
                <ToolRuleSelect
                  server={server}
                  tool={tool}
                  busy={busy}
                  onChange={(mode) => onRule(tool.name, mode)}
                />
              ) : null}
              {showAccess && onAccess ? (
                <ToolAccessSelect
                  server={server}
                  tool={tool}
                  busy={busy}
                  onChange={(access) => onAccess(tool.name, access)}
                />
              ) : null}
            </div>
          ) : null}
        </div>
        <AccordionContent>
          {tool.description ? <p className="m-0">{tool.description}</p> : <p className="m-0">No description.</p>}
          {tool.access === "impure" ? (
            <p className="mt-2 mb-0 text-sm text-[#5c5348]">
              {tool.approved_count} approved · {tool.rejected_count} rejected
            </p>
          ) : null}
        </AccordionContent>
      </AccordionPanel>
    </Accordion>
  );
}
