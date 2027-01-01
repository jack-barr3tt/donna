import { Button } from "flowbite-react";

export function ReviewActionBar({
  leftLabel,
  onLeft,
  leftDisabled,
  showSubmit,
  submitDisabled,
  formId,
  showApproveAll,
  approveAllDisabled,
  onApproveAll,
}: {
  leftLabel: string;
  onLeft: () => void;
  leftDisabled?: boolean;
  showSubmit: boolean;
  submitDisabled?: boolean;
  formId: string;
  showApproveAll: boolean;
  approveAllDisabled?: boolean;
  onApproveAll: () => void;
}) {
  return (
    <div className="border-t border-[#d7d0c4] bg-[#efeae1] px-5 py-4">
      <div className="mx-auto flex w-full max-w-6xl items-center justify-between gap-3">
        <Button color="light" type="button" disabled={leftDisabled} onClick={onLeft}>
          {leftLabel}
        </Button>
        {showSubmit ? (
          <Button type="submit" form={formId} disabled={submitDisabled}>
            Submit answers
          </Button>
        ) : showApproveAll ? (
          <Button type="button" disabled={approveAllDisabled} onClick={onApproveAll}>
            Approve all
          </Button>
        ) : (
          <span />
        )}
      </div>
    </div>
  );
}
