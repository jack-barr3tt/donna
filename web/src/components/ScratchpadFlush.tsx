import { useEffect, useRef } from "react";
import { useCreateThread } from "../api/generated";
import {
  getScratchpadSnapshot,
  scratchpadHasContent,
  scratchpadIdleMs,
  scratchpadIsOpen,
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
    let awaySince = 0;

    function flushIdle() {
      if (scratchpadIsOpen()) {
        awaySince = 0;
        return;
      }
      const snapshot = getScratchpadSnapshot();
      if (!snapshot.autoSendOnLeave) {
        awaySince = 0;
        return;
      }
      if (!scratchpadHasContent(snapshot)) {
        awaySince = 0;
        return;
      }
      if (snapshot.sending) {
        return;
      }
      if (!awaySince) {
        awaySince = Date.now();
        return;
      }
      if (Date.now() - awaySince < scratchpadIdleMs) {
        return;
      }
      void sendScratchpad().then(() => {
        if (scratchpadHasContent(getScratchpadSnapshot()) && !scratchpadIsOpen()) {
          awaySince = Date.now();
        }
      });
    }

    const timer = window.setInterval(flushIdle, 250);
    return () => window.clearInterval(timer);
  }, []);

  return null;
}
