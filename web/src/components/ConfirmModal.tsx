import { Button, Modal, ModalBody, ModalFooter, ModalHeader } from "flowbite-react";

export function ConfirmModal({
  show,
  title,
  message,
  confirmLabel,
  busy,
  onConfirm,
  onClose,
}: {
  show: boolean;
  title: string;
  message: string;
  confirmLabel: string;
  busy?: boolean;
  onConfirm: () => void;
  onClose: () => void;
}) {
  return (
    <Modal show={show} onClose={onClose} size="md" dismissible={!busy}>
      <ModalHeader>{title}</ModalHeader>
      <ModalBody>
        <p className="m-0">{message}</p>
      </ModalBody>
      <ModalFooter>
        <Button type="button" disabled={busy} onClick={onConfirm}>
          {confirmLabel}
        </Button>
        <Button color="light" type="button" disabled={busy} onClick={onClose}>
          Cancel
        </Button>
      </ModalFooter>
    </Modal>
  );
}
