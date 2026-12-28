import { Button } from "flowbite-react";
import type { Followup } from "../api/generated";
import { formatFollowupTime } from "../lib/followups";
import { OpenThreadButton } from "./OpenThreadButton";

type FollowupCardProps = {
  followup: Followup;
  busy: boolean;
  onCancel?: () => void;
};

export function FollowupCard({ followup, busy, onCancel }: FollowupCardProps) {
  return (
    <article className="border border-[#d7d0c4] bg-[#fffdf8] px-4 py-3">
      <div className="mb-3 flex items-start justify-between gap-3">
        <div>
          <p className="mt-0 mb-2 whitespace-pre-wrap">{followup.instruction}</p>
          <p className="mt-0 mb-0 text-sm text-[#5c5348]">
            {followup.status === "scheduled" ? "Donna will check back" : followup.status} · {formatFollowupTime(followup.run_at)}
          </p>
        </div>
        <OpenThreadButton threadId={followup.parent_thread_id} />
      </div>
      {followup.thread_id ? (
        <div className="flex">
          <OpenThreadButton threadId={followup.thread_id}>Follow-up thread</OpenThreadButton>
        </div>
      ) : null}
      {followup.status === "scheduled" && onCancel ? (
        <p className="mt-3 mb-0">
          <Button color="light" type="button" disabled={busy} onClick={onCancel}>
            Cancel
          </Button>
        </p>
      ) : null}
    </article>
  );
}
