import { Button } from "flowbite-react";

export function ChatActionBar({
  onNewChat,
  submitDisabled,
  formId,
}: {
  onNewChat: () => void;
  submitDisabled?: boolean;
  formId: string;
}) {
  return (
    <div className="border-t border-[#d7d0c4] bg-[#efeae1] px-5 py-4">
      <div className="mx-auto max-w-6xl">
        <div className="flex w-full items-center justify-between gap-3">
          <Button color="light" type="button" onClick={onNewChat}>
            New chat
          </Button>
          <Button type="submit" form={formId} disabled={submitDisabled}>
            Submit answers
          </Button>
        </div>
      </div>
    </div>
  );
}
