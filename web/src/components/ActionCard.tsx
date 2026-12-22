import type { ActionDisplay } from "../api/generated";
import { actionStatusLabel, safeHttpUrl } from "../lib/plan";

export function ActionCard({
  display,
  rationale,
  status,
}: {
  display: ActionDisplay;
  rationale: string;
  status: string;
}) {
  const href = safeHttpUrl(display.link);
  const title = display.title || "Action";

  return (
    <article className="border border-[#d7d0c4] bg-[#fffdf8] px-4 py-3">
      <div className="flex items-start gap-3">
        {display.icon ? (
          <span
            className="mt-0.5 inline-flex h-8 w-8 shrink-0 items-center justify-center border border-[#c4bbae] text-sm text-[#5c5348]"
            title={display.icon}
            aria-hidden="true"
          >
            {display.icon.slice(0, 1).toUpperCase()}
          </span>
        ) : null}
        <div className="min-w-0 flex-1">
          <p className="m-0">
            {href ? (
              <a href={href} className="text-[#1c1915]" target="_blank" rel="noreferrer">
                {title}
              </a>
            ) : (
              title
            )}
          </p>
          {display.subtitle ? (
            <p className="mt-1 mb-0 text-sm text-[#5c5348]">{display.subtitle}</p>
          ) : null}
          {rationale ? <p className="mt-2 mb-0">{rationale}</p> : null}
          <p className="mt-2 mb-0 text-sm text-[#5c5348]">{actionStatusLabel(status)}</p>
        </div>
      </div>
    </article>
  );
}
