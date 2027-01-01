import { useEffect, useMemo, useState } from "react";
import { useGetAttachment } from "../api/generated";
import type { AttachmentMeta } from "../api/generated";

export function AttachmentThumb({
  attachment,
  size = "sm",
}: {
  attachment: AttachmentMeta;
  size?: "sm" | "lg";
}) {
  const uploaded = Boolean(attachment.uploaded_at) && !attachment.purged_at;
  const query = useGetAttachment(attachment.id, {
    query: { enabled: uploaded && attachment.kind === "image" },
  });
  const blob = query.data;
  const url = useMemo(() => (blob ? URL.createObjectURL(blob) : ""), [blob]);
  const [broken, setBroken] = useState(false);

  useEffect(() => {
    return () => {
      if (url) {
        URL.revokeObjectURL(url);
      }
    };
  }, [url]);

  const box = size === "lg" ? "h-40 w-40" : "h-14 w-14";

  if (attachment.purged_at) {
    return (
      <span className={`${box} inline-flex items-center justify-center border border-[#d7d0c4] text-sm text-[#5c5348]`}>
        Purged
      </span>
    );
  }
  if (!attachment.uploaded_at) {
    return (
      <span className={`${box} inline-flex items-center justify-center border border-[#d7d0c4] text-sm text-[#5c5348]`}>
        Waiting
      </span>
    );
  }
  if (attachment.kind !== "image") {
    return (
      <span className={`${box} inline-flex items-center justify-center border border-[#d7d0c4] px-1 text-center text-sm text-[#5c5348]`}>
        {attachment.kind}
      </span>
    );
  }
  if (query.isError || !url || broken) {
    return (
      <span className={`${box} inline-flex items-center justify-center border border-[#d7d0c4] text-sm text-[#5c5348]`}>
        {query.isError || broken ? "Image" : "…"}
      </span>
    );
  }

  return (
    <img
      src={url}
      alt=""
      className={`${box} border border-[#d7d0c4] object-cover`}
      onError={() => setBroken(true)}
    />
  );
}
