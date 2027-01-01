import { Textarea } from "flowbite-react";
import { useEffect, useRef, type ClipboardEvent, type KeyboardEvent, type SubmitEvent } from "react";
import { AttachImagesButton } from "../../components/AttachImagesButton";
import { PendingImages } from "../../components/PendingImages";
import { SendButton } from "../../components/SendButton";
import { clipboardImageFiles, type PendingImage } from "../../lib/images";
import { StopButton } from "./StopButton";

export function ChatComposer({
  value,
  images,
  onChange,
  onPickImages,
  onRemoveImage,
  onSend,
  onStop,
  disabled,
  stopDisabled,
  focusKey,
}: {
  value: string;
  images: PendingImage[];
  onChange: (value: string) => void;
  onPickImages: (files: File[]) => void;
  onRemoveImage: (id: string) => void;
  onSend: (event: SubmitEvent) => void;
  onStop?: () => void;
  disabled: boolean;
  stopDisabled?: boolean;
  focusKey: string;
}) {
  const inputRef = useRef<HTMLTextAreaElement>(null);
  const canSend = !disabled && (value.trim() !== "" || images.length > 0);

  useEffect(() => {
    inputRef.current?.focus();
  }, [focusKey]);

  function onKeyDown(event: KeyboardEvent<HTMLTextAreaElement>) {
    if (event.key !== "Enter" || event.shiftKey || event.nativeEvent.isComposing) {
      return;
    }
    event.preventDefault();
    if (!canSend || onStop) {
      return;
    }
    event.currentTarget.form?.requestSubmit();
  }

  function onPaste(event: ClipboardEvent<HTMLTextAreaElement>) {
    if (disabled || onStop) {
      return;
    }
    const files = clipboardImageFiles(event.clipboardData);
    if (files.length === 0) {
      return;
    }
    event.preventDefault();
    onPickImages(files);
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
        <PendingImages images={images} disabled={disabled} onRemove={onRemoveImage} />
        <div className="relative w-full">
          <Textarea
            ref={inputRef}
            id="chatComposer"
            rows={3}
            autoFocus
            value={value}
            onChange={(event) => onChange(event.target.value)}
            onKeyDown={onKeyDown}
            onPaste={onPaste}
            placeholder="What's on your mind?"
            disabled={disabled}
            className="resize-none pr-12 pb-11"
          />
          <div className="absolute bottom-2 left-2">
            {onStop ? null : <AttachImagesButton disabled={disabled} onPick={onPickImages} />}
          </div>
          <div className="absolute right-2 bottom-2">
            {onStop ? (
              <StopButton disabled={stopDisabled} onClick={onStop} />
            ) : (
              <SendButton iconOnly disabled={!canSend} />
            )}
          </div>
        </div>
      </div>
    </form>
  );
}
