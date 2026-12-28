import { useEffect, useState } from "react";
import { useGetThread, type Thread } from "../api/generated";
import { requestError } from "../api/errors";
import { ensureAccessToken } from "../api/mutator";
import { accessTokenValue } from "./session";

const pollMs = 2000;

export function threadLiveUrl(threadId: string): string {
  const protocol = window.location.protocol === "https:" ? "wss:" : "ws:";
  return `${protocol}//${window.location.host}/api/threads/${threadId}/live`;
}

export function useThreadLive(threadId: string | undefined): {
  thread: Thread | undefined;
  error: string;
  connected: boolean;
} {
  const [socketThread, setSocketThread] = useState<Thread | undefined>();
  const [connected, setConnected] = useState(false);
  const poll = useGetThread(threadId ?? "", {
    query: {
      enabled: Boolean(threadId),
      refetchInterval: threadId && !connected ? pollMs : false,
      refetchOnWindowFocus: true,
    },
  });

  useEffect(() => {
    if (!threadId) {
      return;
    }

    let stopped = false;
    let socket: WebSocket | undefined;
    let retry: number | undefined;
    let attempt = 0;

    async function connect() {
      if (stopped || !threadId) {
        return;
      }
      try {
        await ensureAccessToken();
        const token = accessTokenValue();
        if (!token) {
          return;
        }
        const next = new WebSocket(threadLiveUrl(threadId));
        socket = next;
        next.addEventListener("open", () => {
          if (stopped) {
            next.close();
            return;
          }
          next.send(JSON.stringify({ access_token: token }));
          attempt = 0;
          setConnected(true);
        });
        next.addEventListener("message", (event) => {
          if (typeof event.data !== "string") {
            return;
          }
          try {
            setSocketThread(JSON.parse(event.data) as Thread);
          } catch {
            next.close();
          }
        });
        next.addEventListener("close", () => {
          setConnected(false);
          if (stopped) {
            return;
          }
          const delay = Math.min(4000, 400 * 2 ** attempt);
          attempt += 1;
          retry = window.setTimeout(() => {
            void connect();
          }, delay);
        });
        next.addEventListener("error", () => {
          next.close();
        });
      } catch {
        if (!stopped) {
          retry = window.setTimeout(() => {
            void connect();
          }, 1000);
        }
      }
    }

    void connect();

    return () => {
      stopped = true;
      if (retry !== undefined) {
        window.clearTimeout(retry);
      }
      socket?.close();
    };
  }, [threadId]);

  const socketMatch = socketThread?.id === threadId ? socketThread : undefined;
  const pollMatch = poll.data?.id === threadId ? poll.data : undefined;
  const thread = connected && socketMatch ? socketMatch : (pollMatch ?? socketMatch);
  const error =
    threadId && !thread && poll.isError ? requestError(poll.error, "Could not load the thread.") : "";

  return {
    thread,
    error,
    connected: Boolean(threadId && connected),
  };
}
