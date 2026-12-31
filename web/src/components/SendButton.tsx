import { Button } from "flowbite-react";
import { HiOutlinePaperAirplane } from "react-icons/hi2";

export function SendButton({
  disabled,
  iconOnly,
}: {
  disabled?: boolean;
  iconOnly?: boolean;
}) {
  if (iconOnly) {
    return (
      <Button type="submit" size="xs" disabled={disabled} aria-label="Send">
        <HiOutlinePaperAirplane className="h-4 w-4" aria-hidden />
      </Button>
    );
  }

  return (
    <Button type="submit" disabled={disabled}>
      <span className="inline-flex items-center gap-2">
        <HiOutlinePaperAirplane className="h-4 w-4" aria-hidden />
        Send
      </span>
    </Button>
  );
}
