import { Button } from "flowbite-react";
import { HiOutlineXMark } from "react-icons/hi2";
import type { PendingImage } from "../lib/images";

export function PendingImages({
  images,
  disabled,
  onRemove,
}: {
  images: PendingImage[];
  disabled?: boolean;
  onRemove: (id: string) => void;
}) {
  if (images.length === 0) {
    return null;
  }

  return (
    <ul className="m-0 mb-3 flex list-none flex-wrap gap-2 p-0">
      {images.map((image) => (
        <li key={image.id} className="relative">
          {image.contentType === "image/heic" ? (
            <span className="inline-flex h-16 w-16 items-center justify-center border border-[#d7d0c4] bg-[#fffdf8] px-1 text-center text-xs text-[#5c5348]">
              HEIC
            </span>
          ) : (
            <img
              src={image.previewUrl}
              alt=""
              className="h-16 w-16 border border-[#d7d0c4] object-cover"
            />
          )}
          <Button
            type="button"
            color="light"
            size="xs"
            disabled={disabled}
            aria-label="Remove image"
            className="absolute -top-2 -right-2"
            onClick={() => onRemove(image.id)}
          >
            <HiOutlineXMark className="h-3 w-3" aria-hidden />
          </Button>
        </li>
      ))}
    </ul>
  );
}
