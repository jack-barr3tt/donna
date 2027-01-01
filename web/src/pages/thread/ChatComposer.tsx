import { Button, Textarea } from "flowbite-react";
import { useEffect, useRef, type KeyboardEvent, type SubmitEvent } from "react";
import { SendButton } from "../../components/SendButton";
import { StopButton } from "./StopButton";

export function ChatComposer({
  value,
  onChange,
  onSend,
  onStop,
  disabled,
  stopDisabled,
  sendLabel,
  focusKey,
}: {
  value: string;
  onChange: (value: string) => void;
  onSend: (event: SubmitEvent) => void;
  onStop?: () => void;
  disabled: boolean;
  stopDisabled?: boolean;
  sendLabel: string;
  focusKey: string;
}) {
  const inputRef = useRef<HTMLTextAreaElement>(null);

  useEffect(() => {
    inputRef.current?.focus();
  }, [focusKey]);

  function onKeyDown(event: KeyboardEvent<HTMLTextAreaElement>) {
    if (event.key !== "Enter" || event.shiftKey || event.nativeEvent.isComposing) {
      return;
    }
    event.preventDefault();
    if (disabled || onStop || value.trim() === "") {
      return;
    }
    event.currentTarget.form?.requestSubmit();
  }

  return (
    <form
      className="border-t border-[#d7d0c4] bg-[#efeae1] px-5 py-4"
      onSubmit={(event) => {
        if (onStop) {
          event.preventDefault();
          return;
        }
        onSend(event);
      }}
    >
      <div className="mx-auto max-w-6xl">
        <div className="relative w-full">
          <Textarea
            ref={inputRef}
            id="chatComposer"
            rows={3}
            autoFocus
            value={value}
            onChange={(event) => onChange(event.target.value)}
            onKeyDown={onKeyDown}
            placeholder="What's on your mind?"
            disabled={disabled}
            className="resize-none pr-12 pb-11"
          />
          <div className="absolute right-2 bottom-2">
            {onStop ? (
              <StopButton disabled={stopDisabled} onClick={onStop} />
            ) : sendLabel === "Send" ? (
              <SendButton iconOnly disabled={disabled || value.trim() === ""} />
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
