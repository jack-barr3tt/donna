import { Button } from "flowbite-react";
import { useRef } from "react";
import { HiOutlinePhoto } from "react-icons/hi2";
import { imageAccept } from "../lib/images";

export function AttachImagesButton({
  disabled,
  onPick,
}: {
  disabled?: boolean;
  onPick: (files: File[]) => void;
}) {
  const inputRef = useRef<HTMLInputElement>(null);

  return (
    <>
      <input
        ref={inputRef}
        type="file"
        accept={imageAccept}
        multiple
        className="sr-only"
        onChange={(event) => {
          const files = event.target.files ? [...event.target.files] : [];
          event.target.value = "";
          if (files.length > 0) {
            onPick(files);
          }
        }}
      />
      <Button
        type="button"
        color="light"
        size="xs"
        disabled={disabled}
        aria-label="Attach images"
        onClick={() => inputRef.current?.click()}
      >
        <HiOutlinePhoto className="h-4 w-4" aria-hidden />
      </Button>
    </>
  );
}
