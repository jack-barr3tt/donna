import { Badge } from "flowbite-react";
import { tagColor } from "../../lib/memory";

export function MemoryTag({ tag }: { tag: string }) {
  const color = tagColor(tag);

  return (
    <Badge color="gray" style={{ borderColor: color, color }}>
      <span className="inline-flex items-center gap-1.5">
        <span className="h-1.5 w-1.5 shrink-0 rounded-full" style={{ backgroundColor: color }} aria-hidden />
        {tag}
      </span>
    </Badge>
  );
}
