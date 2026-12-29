import { Button } from "flowbite-react";
import { HiOutlinePaperAirplane } from "react-icons/hi2";

export function SendButton({ disabled }: { disabled?: boolean }) {
  return (
    <Button type="submit" disabled={disabled}>
      <span className="inline-flex items-center gap-2">
        <HiOutlinePaperAirplane className="h-4 w-4" aria-hidden />
        Send
      </span>
    </Button>
  );
}
