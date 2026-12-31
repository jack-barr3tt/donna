import { useLayoutEffect, useRef, useState } from "react";
import { AgentMarkdown } from "./Markdown";

const collapsedMaxPx = 256;

export function ClampedMarkdown({ children }: { children: string }) {
  const bodyRef = useRef<HTMLDivElement>(null);
  const [expanded, setExpanded] = useState(false);
  const [overflows, setOverflows] = useState(false);

  useLayoutEffect(() => {
    const el = bodyRef.current;
    if (!el) {
      return;
    }

    function measure() {
      const node = bodyRef.current;
      if (!node) {
        return;
      }

      setOverflows(node.scrollHeight > collapsedMaxPx + 1);
    }

    measure();
    const observer = new ResizeObserver(measure);
    observer.observe(el);

    return () => observer.disconnect();
  }, [children]);

  return (
    <div className="min-w-0">
      <div ref={bodyRef} className={overflows && !expanded ? "max-h-64 overflow-hidden" : undefined}>
        <AgentMarkdown>{children}</AgentMarkdown>
      </div>
      {overflows ? (
        <button
          className="mt-2 cursor-pointer border-0 bg-transparent p-0 font-[inherit] text-sm text-[#5c5348] underline"
          type="button"
          onClick={() => setExpanded((open) => !open)}
        >
          {expanded ? "Show less" : "Show more"}
        </button>
      ) : null}
    </div>
  );
}
