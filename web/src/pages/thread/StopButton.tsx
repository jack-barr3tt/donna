import { Button } from "flowbite-react";
import { HiStop } from "react-icons/hi2";

export function StopButton({
  disabled,
  onClick,
}: {
  disabled?: boolean;
  onClick: () => void;
}) {
  return (
    <Button type="button" size="xs" disabled={disabled} aria-label="Stop" onClick={onClick}>
      <HiStop className="h-4 w-4" aria-hidden />
    </Button>
  );
}
