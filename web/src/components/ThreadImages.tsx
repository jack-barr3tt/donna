import type { AttachmentMeta } from "../api/generated";
import { AttachmentThumb } from "./AttachmentThumb";

export function ThreadImages({ attachments }: { attachments?: AttachmentMeta[] }) {
  const images = (attachments ?? []).filter((attachment) => attachment.kind === "image");

  if (images.length === 0) {
    return null;
  }

  return (
    <ul className="mt-3 mb-0 flex list-none flex-wrap gap-2 p-0">
      {images.map((attachment) => (
        <li key={attachment.id}>
          <AttachmentThumb attachment={attachment} size="lg" />
        </li>
      ))}
    </ul>
  );
}
