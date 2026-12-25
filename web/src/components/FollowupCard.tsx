import { Link } from "@tanstack/react-router";
import { Button } from "flowbite-react";
import type { Followup } from "../api/generated";
import { formatFollowupTime } from "../lib/followups";

type FollowupCardProps = {
  followup: Followup;
  busy: boolean;
  onCancel?: () => void;
};

export function FollowupCard({ followup, busy, onCancel }: FollowupCardProps) {
  return (
    <article className="border border-[#d7d0c4] bg-[#fffdf8] px-4 py-3">
      <p className="mt-0 mb-2 whitespace-pre-wrap">{followup.instruction}</p>
      <p className="mt-0 mb-2 text-sm text-[#5c5348]">
        {followup.status === "scheduled" ? "Donna will check back" : followup.status} · {formatFollowupTime(followup.run_at)}
      </p>
      <p className="mt-0 mb-0 text-sm">
        <Link to="/captures/$captureId" params={{ captureId: followup.parent_capture_id }} className="text-[#1c1915]">
          Original capture
        </Link>
        {followup.capture_id ? (
          <>
            {" · "}
            <Link to="/captures/$captureId" params={{ captureId: followup.capture_id }} className="text-[#1c1915]">
              Follow-up capture
            </Link>
          </>
        ) : null}
      </p>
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
