import { Alert, ToggleSwitch } from "flowbite-react";
import { useEffect, useRef, useSyncExternalStore } from "react";
import { SendButton } from "../../components/SendButton";
import { sendScratchpad } from "../../lib/scratchpadSend";
import {
  getScratchpadSnapshot,
  setScratchpadAutoSendOnLeave,
  setScratchpadEditor,
  setScratchpadText,
  subscribeScratchpad,
} from "../../lib/scratchpad";

export function Scratchpad() {
  const scratchpad = useSyncExternalStore(subscribeScratchpad, getScratchpadSnapshot);
  const textareaRef = useRef<HTMLTextAreaElement>(null);
  const canSend = scratchpad.text.trim() !== "" && !scratchpad.sending;

  useEffect(() => {
    setScratchpadEditor(textareaRef.current);
    textareaRef.current?.focus();
    return () => setScratchpadEditor(null);
  }, []);

  return (
    <main className="relative flex min-h-0 flex-1 flex-col">
      <div className="flex min-h-0 flex-1 flex-col px-5 pt-6">
        <div className="mx-auto flex min-h-0 w-full max-w-6xl flex-1 flex-col">
          <h1 className="mb-2 text-[1.6rem]">Scratchpad</h1>
          {scratchpad.error ? (
            <Alert className="mb-3" color="failure" role="status">
              {scratchpad.error}
            </Alert>
          ) : null}
          <textarea
            ref={textareaRef}
            id="scratchpad"
            value={scratchpad.text}
            onChange={(event) => setScratchpadText(event.target.value)}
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
            <div className="pointer-events-auto inline-flex">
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
