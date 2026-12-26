import { Link } from "@tanstack/react-router";
import { Button } from "flowbite-react";

export function OpenCaptureButton({
  captureId,
  children = "Open capture",
}: {
  captureId: string;
  children?: string;
}) {
  return (
    <Button
      {...({
        as: Link,
        to: "/captures/$captureId",
        params: { captureId },
      } as unknown as { href: string })}
      color="alternative"
      className="h-auto w-fit shrink-0 px-2 py-0.5 text-sm"
    >
      {children}
    </Button>
  );
}
