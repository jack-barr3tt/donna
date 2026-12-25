import { Button, Label, TextInput } from "flowbite-react";
import { useState } from "react";

export function CallDecision({
  id,
  busy,
  onApprove,
  onReject,
}: {
  id: string;
  busy: boolean;
  onApprove?: () => void;
  onReject: (reason: string) => void;
}) {
  const [reason, setReason] = useState("");
  const fieldId = `rejectReason-${id}`;

  return (
    <div className="mt-3 grid gap-2">
      <div className="grid gap-1.5">
        <Label htmlFor={fieldId}>Rejection reason</Label>
        <TextInput
          id={fieldId}
          value={reason}
          onChange={(event) => setReason(event.target.value)}
        />
      </div>
      <div className="flex flex-wrap gap-2">
        {onApprove ? (
          <Button type="button" disabled={busy || reason !== ""} onClick={onApprove}>
            Approve
          </Button>
        ) : null}
        <Button color="light" type="button" disabled={busy} onClick={() => onReject(reason.trim())}>
          Reject
        </Button>
      </div>
    </div>
  );
}
