import { useEffect, useRef } from "react";
import { useCreateThread } from "../api/generated";
import {
  getScratchpadSnapshot,
  scratchpadIdleMs,
  scratchpadIsFocused,
} from "../lib/scratchpad";
import { sendScratchpad, setScratchpadCreateThread } from "../lib/scratchpadSend";

export function ScratchpadFlush() {
  const create = useCreateThread();
  const createRef = useRef(create.mutateAsync);

  useEffect(() => {
    createRef.current = create.mutateAsync;
    setScratchpadCreateThread(create.mutateAsync);
    return () => {
      if (createRef.current === create.mutateAsync) {
        setScratchpadCreateThread(null);
      }
    };
  }, [create.mutateAsync]);

  useEffect(() => {
    function flushIdle() {
      const snapshot = getScratchpadSnapshot();
      if (
        !snapshot.text.trim() ||
        scratchpadIsFocused() ||
        Date.now() - snapshot.editedAt < scratchpadIdleMs
      ) {
        return;
      }
      void sendScratchpad();
    }

    const timer = window.setInterval(flushIdle, 250);
    return () => window.clearInterval(timer);
  }, []);

  return null;
}
