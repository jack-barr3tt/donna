import { Alert } from "flowbite-react";
import { useEffect, useRef, useSyncExternalStore } from "react";
import { SendButton } from "../../components/SendButton";
import { sendScratchpad } from "../../lib/scratchpadSend";
import {
  getScratchpadSnapshot,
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
    <main className="flex min-h-0 flex-1 flex-col">
      <div className="mx-auto flex min-h-0 w-full max-w-6xl flex-1 flex-col px-5">
        <h1 className="sr-only">Scratchpad</h1>
        {scratchpad.error ? (
          <Alert className="mt-3" color="failure" role="status">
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
          className="min-h-0 flex-1 resize-none border-0 bg-transparent py-4 text-lg leading-7 text-[#1c1915] outline-none placeholder:text-[#5c5348]/70"
        />
      </div>
      <form
        className="border-t border-[#d7d0c4] bg-[#efeae1] px-5 py-4"
        onSubmit={(event) => {
          event.preventDefault();
          if (!canSend) {
            return;
          }
          void sendScratchpad();
        }}
      >
        <div className="mx-auto w-full max-w-6xl">
          <SendButton disabled={!canSend} />
        </div>
      </form>
    </main>
  );
}
