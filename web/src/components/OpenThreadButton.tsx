import { Link } from "@tanstack/react-router";
import { Button } from "flowbite-react";

export function OpenThreadButton({
  threadId,
  children = "Open thread",
}: {
  threadId: string;
  children?: string;
}) {
  return (
    <Button
      {...({
        as: Link,
        to: "/threads/$threadId",
        params: { threadId },
      } as unknown as { href: string })}
      color="alternative"
      className="h-auto w-fit shrink-0 px-2 py-0.5 text-sm"
    >
      {children}
    </Button>
  );
}
