import { Button, Textarea } from "flowbite-react";
import type { KeyboardEvent, SubmitEvent } from "react";
import { SendButton } from "../../components/SendButton";

export function ChatComposer({
  value,
  onChange,
  onSend,
  disabled,
  sendLabel,
}: {
  value: string;
  onChange: (value: string) => void;
  onSend: (event: SubmitEvent) => void;
  disabled: boolean;
  sendLabel: string;
}) {
  function onKeyDown(event: KeyboardEvent<HTMLTextAreaElement>) {
    if (event.key !== "Enter" || event.shiftKey || event.nativeEvent.isComposing) {
      return;
    }
    event.preventDefault();
    if (disabled || value.trim() === "") {
      return;
    }
    event.currentTarget.form?.requestSubmit();
  }

  return (
    <form className="border-t border-[#d7d0c4] bg-[#efeae1] px-5 py-4" onSubmit={onSend}>
      <div className="mx-auto max-w-6xl">
        <div className="grid w-full gap-3">
          <Textarea
            id="chatComposer"
            rows={3}
            value={value}
            onChange={(event) => onChange(event.target.value)}
            onKeyDown={onKeyDown}
            placeholder="What's on your mind?"
            disabled={disabled}
          />
          <div>
            {sendLabel === "Send" ? (
              <SendButton disabled={disabled || value.trim() === ""} />
            ) : (
              <Button type="submit" disabled={disabled || value.trim() === ""}>
                {sendLabel}
              </Button>
            )}
          </div>
        </div>
      </div>
    </form>
  );
}
