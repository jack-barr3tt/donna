import { Alert, ToggleSwitch } from "flowbite-react";
import { useEffect, useRef, useSyncExternalStore, type ClipboardEvent, type DragEvent } from "react";
import { AttachImagesButton } from "../../components/AttachImagesButton";
import { PendingImages } from "../../components/PendingImages";
import { SendButton } from "../../components/SendButton";
import { clipboardImageFiles, pendingImagesFromFiles } from "../../lib/images";
import { sendScratchpad } from "../../lib/scratchpadSend";
import {
  addScratchpadImages,
  getScratchpadSnapshot,
  removeScratchpadImage,
  scratchpadHasContent,
  setScratchpadAutoSendOnLeave,
  setScratchpadEditor,
  setScratchpadText,
  subscribeScratchpad,
} from "../../lib/scratchpad";

export function Scratchpad() {
  const scratchpad = useSyncExternalStore(subscribeScratchpad, getScratchpadSnapshot);
  const textareaRef = useRef<HTMLTextAreaElement>(null);
  const canSend = scratchpadHasContent(scratchpad) && !scratchpad.sending;

  useEffect(() => {
    setScratchpadEditor(textareaRef.current);
    textareaRef.current?.focus();
    return () => setScratchpadEditor(null);
  }, []);

  function addFiles(files: File[]) {
    addScratchpadImages(pendingImagesFromFiles(files));
  }

  function onPaste(event: ClipboardEvent<HTMLTextAreaElement>) {
    const files = clipboardImageFiles(event.clipboardData);
    if (files.length === 0) {
      return;
    }
    event.preventDefault();
    addFiles(files);
  }

  function onDrop(event: DragEvent<HTMLElement>) {
    event.preventDefault();
    addFiles([...event.dataTransfer.files]);
  }

  return (
    <main
      className="relative flex min-h-0 flex-1 flex-col"
      onDragOver={(event) => event.preventDefault()}
      onDrop={onDrop}
    >
      <div className="flex min-h-0 flex-1 flex-col px-5 pt-6">
        <div className="mx-auto flex min-h-0 w-full max-w-6xl flex-1 flex-col">
          <h1 className="mb-2 text-[1.6rem]">Scratchpad</h1>
          {scratchpad.error ? (
            <Alert className="mb-3" color="failure" role="status">
              {scratchpad.error}
            </Alert>
          ) : null}
          <PendingImages
            images={scratchpad.images}
            disabled={scratchpad.sending}
            onRemove={removeScratchpadImage}
          />
          <textarea
            ref={textareaRef}
            id="scratchpad"
            value={scratchpad.text}
            onChange={(event) => setScratchpadText(event.target.value)}
            onPaste={onPaste}
            placeholder="What's on your mind?"
            spellCheck
            className="min-h-0 flex-1 resize-none border-0 bg-transparent px-0 pt-0 pb-20 text-lg leading-7 text-[#1c1915] outline-none placeholder:text-[#5c5348]/70"
          />
        </div>
      </div>
      <form
        className="pointer-events-none absolute inset-x-0 bottom-0 pt-2 pb-[max(1rem,env(safe-area-inset-bottom))]"
        onSubmit={(event) => {
          event.preventDefault();
          if (!canSend) {
            return;
          }
          void sendScratchpad();
        }}
      >
        <div className="px-5">
          <div className="mx-auto flex w-full max-w-6xl items-center justify-between gap-3">
            <div className="pointer-events-auto inline-flex items-center gap-3">
              <AttachImagesButton disabled={scratchpad.sending} onPick={addFiles} />
              <ToggleSwitch
                checked={scratchpad.autoSendOnLeave}
                label="Auto send"
                onChange={setScratchpadAutoSendOnLeave}
              />
            </div>
            <div className="pointer-events-auto inline-flex shrink-0">
              <SendButton disabled={!canSend} />
            </div>
          </div>
        </div>
      </form>
    </main>
  );
}
