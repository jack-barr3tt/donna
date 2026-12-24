import { useQueryClient } from "@tanstack/react-query";
import { Alert } from "flowbite-react";
import { useEffect, useRef, useState, type FormEvent, type KeyboardEvent } from "react";
import { HiOutlineMicrophone, HiOutlinePaperAirplane, HiOutlinePaperClip } from "react-icons/hi2";
import {
  getListCapturesQueryKey,
  putAttachment,
  useCreateCapture,
} from "../../api/generated";
import { requestError } from "../../api/errors";
import {
  attachmentKind,
  capturedTimeZone,
  fileContentType,
} from "../../lib/inbox";

export function CaptureForm() {
  const queryClient = useQueryClient();
  const create = useCreateCapture();
  const [body, setBody] = useState("");
  const [files, setFiles] = useState<File[]>([]);
  const [previews, setPreviews] = useState<{ name: string; url: string; image: boolean }[]>([]);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const fileInput = useRef<HTMLInputElement>(null);
  const canSend = body.trim().length > 0 || files.length > 0;

  useEffect(() => {
    return () => {
      for (const preview of previews) {
        URL.revokeObjectURL(preview.url);
      }
    };
  }, [previews]);

  function onFiles(next: File[]) {
    setFiles(next);
    setPreviews(
      next.map((file) => ({
        name: file.name,
        url: URL.createObjectURL(file),
        image: file.type.startsWith("image/"),
      })),
    );
  }

  async function submit() {
    const text = body.trim();
    if (!text && files.length === 0) {
      return;
    }

    setBusy(true);
    setError("");
    const captureId = crypto.randomUUID();
    const attachments = files.map((file) => ({
      id: crypto.randomUUID(),
      kind: attachmentKind(file),
      content_type: fileContentType(file),
      file,
    }));

    try {
      await create.mutateAsync({
        data: {
          id: captureId,
          source: files.some((file) => file.type.startsWith("image/")) ? "photo" : "text",
          body: text,
          captured_at: new Date().toISOString(),
          captured_tz: capturedTimeZone(),
          trust: "trusted",
          attachments: attachments.map(({ id, kind, content_type }) => ({
            id,
            kind,
            content_type,
          })),
        },
      });

      for (const attachment of attachments) {
        await putAttachment(attachment.id, attachment.file, {
          headers: {
            "Content-Type": attachment.content_type,
            "X-Capture-Id": captureId,
          },
        });
      }

      setBody("");
      onFiles([]);
      if (fileInput.current) {
        fileInput.current.value = "";
      }
      await queryClient.invalidateQueries({ queryKey: getListCapturesQueryKey() });
    } catch (err) {
      await queryClient.invalidateQueries({ queryKey: getListCapturesQueryKey() });
      setError(requestError(err, "Could not save the capture."));
    } finally {
      setBusy(false);
    }
  }

  function onSubmit(event: FormEvent) {
    event.preventDefault();
    void submit();
  }

  function onKeyDown(event: KeyboardEvent<HTMLTextAreaElement>) {
    if (event.key === "Enter" && !event.shiftKey) {
      event.preventDefault();
      void submit();
    }
  }

  return (
    <form className="border-t border-[#d7d0c4] bg-[#efeae1] px-4 py-3" onSubmit={onSubmit}>
      {previews.length > 0 ? (
        <ul className="mb-2 flex list-none flex-wrap gap-2 p-0">
          {previews.map((preview) => (
            <li key={preview.url}>
              {preview.image ? (
                <img src={preview.url} alt="" className="h-14 w-14 border border-[#d7d0c4] object-cover" />
              ) : (
                <span className="inline-flex h-14 items-center border border-[#d7d0c4] px-2 text-sm">
                  {preview.name}
                </span>
              )}
            </li>
          ))}
        </ul>
      ) : null}
      <div className="flex items-end gap-2">
        <input
          ref={fileInput}
          id="captureFiles"
          className="sr-only"
          type="file"
          multiple
          onChange={(event) => onFiles([...(event.target.files ?? [])])}
        />
        <button
          type="button"
          className="inline-flex h-10 w-10 shrink-0 items-center justify-center bg-[#3a342c] text-[#f4f0e8] hover:bg-[#4a433a]"
          aria-label="Attach files"
          onClick={() => fileInput.current?.click()}
        >
          <HiOutlinePaperClip className="h-6 w-6" />
        </button>
        <textarea
          id="captureBody"
          rows={1}
          placeholder="What's on your mind?"
          value={body}
          onChange={(event) => setBody(event.target.value)}
          onKeyDown={onKeyDown}
          className="max-h-32 min-h-10 flex-1 resize-none border border-[#c4bbae] bg-[#fffdf8] px-3 py-[7px] text-base leading-6 text-[#1c1915] outline-none"
        />
        {canSend ? (
          <button
            type="submit"
            className="inline-flex h-10 w-10 shrink-0 items-center justify-center bg-[#1c1915] text-[#f4f0e8] disabled:opacity-60"
            aria-label="Send"
            disabled={busy}
          >
            <HiOutlinePaperAirplane className="h-5 w-5" />
          </button>
        ) : (
          <button
            type="button"
            className="inline-flex h-10 w-10 shrink-0 items-center justify-center bg-[#3a342c] text-[#f4f0e8] disabled:opacity-80"
            aria-label="Voice capture is available on iOS"
            title="Voice capture is available on iOS"
            disabled
          >
            <HiOutlineMicrophone className="h-6 w-6" />
          </button>
        )}
      </div>
      {error ? (
        <Alert className="mt-2" color="failure" role="status">
          {error}
        </Alert>
      ) : null}
    </form>
  );
}
