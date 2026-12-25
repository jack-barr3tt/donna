import { Link } from "@tanstack/react-router";
import { Alert, Button, Select } from "flowbite-react";
import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { useListCaptures, useListPlans } from "../../api/generated";
import { requestError } from "../../api/errors";
import { isUnauthorized } from "../../api/mutator";
import { AttachmentThumb } from "../../components/AttachmentThumb";
import {
  dayMs,
  formatCaptureTime,
  inboxRanges,
  rangeStart,
  statusLabel,
  type InboxRange,
} from "../../lib/inbox";
import { useAuth } from "../../components/useAuth";
import { CaptureForm } from "./CaptureForm";

export function Inbox() {
  const { loggedIn } = useAuth();
  const [range, setRange] = useState<InboxRange>("24h");
  const [since, setSince] = useState<Date | null>(() => rangeStart("24h"));
  const listRef = useRef<HTMLDivElement>(null);
  const stickToBottom = useRef(true);
  const previousHeight = useRef(0);
  const loadingOlder = useRef(false);

  const inbox = useListCaptures(since ? { since: since.toISOString() } : undefined, {
    query: {
      enabled: loggedIn,
      refetchInterval: 5000,
      refetchOnWindowFocus: true,
      placeholderData: (previous) => previous,
    },
  });
  const allCaptures = useListCaptures(undefined, {
    query: {
      enabled: loggedIn,
      refetchInterval: 5000,
      refetchOnWindowFocus: true,
    },
  });
  const plans = useListPlans({
    query: {
      enabled: loggedIn,
      refetchInterval: 5000,
      refetchOnWindowFocus: true,
    },
  });
  const older = useListCaptures(since ? { until: since.toISOString() } : undefined, {
    query: {
      enabled: loggedIn && since !== null,
      refetchOnWindowFocus: true,
    },
  });
  const canLoadOlder = (older.data?.length ?? 0) > 0;

  const captures = inbox.data ?? [];
  const captureCount = captures.length;
  const newestId = captures[captureCount - 1]?.id ?? "";
  const clarifyingCount = (allCaptures.data ?? []).filter((capture) => capture.status === "clarifying").length;
  const attentionCount = clarifyingCount + (plans.data?.length ?? 0);

  useLayoutEffect(() => {
    const list = listRef.current;
    if (!list) {
      return;
    }
    if (loadingOlder.current) {
      list.scrollTop = list.scrollHeight - previousHeight.current;
      loadingOlder.current = false;
      return;
    }
    if (stickToBottom.current) {
      list.scrollTop = list.scrollHeight;
    }
  }, [captureCount, newestId, inbox.dataUpdatedAt]);

  useEffect(() => {
    stickToBottom.current = true;
  }, [range]);

  function onRange(value: string) {
    const next = inboxRanges.find((item) => item.id === value || item.label === value)?.id ?? "24h";
    setRange(next);
    setSince(rangeStart(next));
  }

  function loadOlder() {
    if (!since || !listRef.current) {
      return;
    }
    previousHeight.current = listRef.current.scrollHeight;
    loadingOlder.current = true;
    stickToBottom.current = false;
    setSince(new Date(since.getTime() - dayMs));
  }

  return (
    <main className="flex min-h-0 flex-1 flex-col">
      <div className="flex flex-wrap items-end justify-between gap-3 px-5 pt-4 pb-3">
        <h1 className="m-0 text-[1.6rem]">Inbox</h1>
        {attentionCount > 0 ? (
          <p className="m-0 text-sm">
            <Link to="/review" className="text-[#1c1915]">
              {attentionCount} need you
            </Link>
          </p>
        ) : null}
        <label className="grid gap-1 text-sm">
          Show
          <Select
            value={range}
            onChange={(event) => onRange(event.target.value)}
          >
            {inboxRanges.map((item) => (
              <option key={item.id} value={item.id}>
                {item.label}
              </option>
            ))}
          </Select>
        </label>
      </div>
      {inbox.isError ? (
        <Alert className="mx-5 mb-3" color="failure" role="status">
          {isUnauthorized(inbox.error)
            ? "The session was rejected."
            : requestError(inbox.error, "Could not load the inbox.")}
        </Alert>
      ) : null}
      <div
        ref={listRef}
        className="min-h-0 flex-1 overflow-y-auto px-5 pb-4"
        onScroll={(event) => {
          const list = event.currentTarget;
          stickToBottom.current = list.scrollHeight - list.scrollTop - list.clientHeight < 48;
        }}
      >
        {canLoadOlder ? (
          <div className="mb-4 flex justify-center">
            <Button color="light" type="button" onClick={loadOlder} disabled={inbox.isFetching}>
              Load previous day
            </Button>
          </div>
        ) : null}
        {loggedIn && inbox.isPending ? <p>Loading…</p> : null}
        {loggedIn && inbox.isSuccess && captures.length === 0 ? (
          <p>No captures in this period.</p>
        ) : null}
        <ul className="m-0 grid list-none gap-3 p-0">
          {captures.map((capture) => {
            const attachments = capture.attachments ?? [];
            const card = (
              <>
                <p className="m-0 whitespace-pre-wrap">{capture.body || "(no text)"}</p>
                <p className="mt-1 mb-0 text-sm text-[#5c5348]">
                  {formatCaptureTime(capture.captured_at)}
                  {" · "}
                  {statusLabel(capture.status)}
                  {capture.status_reason ? ` · ${capture.status_reason}` : ""}
                </p>
                {attachments.length > 0 ? (
                  <div className="mt-2 flex flex-wrap gap-2">
                    {attachments.map((attachment) => (
                      <AttachmentThumb key={attachment.id} attachment={attachment} />
                    ))}
                  </div>
                ) : null}
              </>
            );
            const cardClass =
              "block border border-[#d7d0c4] bg-[#fffdf8] px-4 py-3 text-inherit no-underline hover:bg-[#efeae1]";
            const needsReview = capture.status === "clarifying" || capture.status === "awaiting_approval";
            return (
              <li key={capture.id}>
                {needsReview ? (
                  <Link to="/review" className={cardClass}>
                    {card}
                  </Link>
                ) : (
                  <Link to="/inbox/$captureId" params={{ captureId: capture.id }} className={cardClass}>
                    {card}
                  </Link>
                )}
              </li>
            );
          })}
        </ul>
      </div>
      {loggedIn ? <CaptureForm /> : null}
    </main>
  );
}
