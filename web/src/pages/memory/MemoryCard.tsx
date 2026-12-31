import { Alert, Button } from "flowbite-react";
import { useEffect, useRef, useState, type KeyboardEvent, type TouchEvent } from "react";
import { HiOutlineTrash } from "react-icons/hi2";
import type { Memory } from "../../api/generated";
import { linkedFromMemory, parseTags } from "../../lib/memory";
import { MemoryTag } from "./MemoryTag";

type MemoryCardProps = {
  memory: Memory;
  busy: boolean;
  onSave: (patch: { content: string; tags: string[] }) => Promise<void>;
  onDelete: () => Promise<void>;
};

export function MemoryCard({ memory, busy, onSave, onDelete }: MemoryCardProps) {
  const [editingContent, setEditingContent] = useState(false);
  const [editingTags, setEditingTags] = useState(false);
  const [content, setContent] = useState(memory.content);
  const [tags, setTags] = useState(memory.tags.join(", "));
  const [error, setError] = useState("");
  const contentRef = useRef<HTMLTextAreaElement>(null);
  const tagsRef = useRef<HTMLInputElement>(null);
  const skipContentSave = useRef(false);
  const skipTagsSave = useRef(false);
  const lastContentTap = useRef(0);
  const lastTagsTap = useRef(0);

  useEffect(() => {
    const field = contentRef.current;
    if (!editingContent || !field) {
      return;
    }

    field.style.height = "auto";
    field.style.height = `${field.scrollHeight}px`;
    field.focus();
    field.setSelectionRange(field.value.length, field.value.length);
  }, [editingContent]);

  useEffect(() => {
    if (!editingContent || !contentRef.current) {
      return;
    }

    contentRef.current.style.height = "auto";
    contentRef.current.style.height = `${contentRef.current.scrollHeight}px`;
  }, [content, editingContent]);

  useEffect(() => {
    if (editingTags) {
      tagsRef.current?.focus();
      tagsRef.current?.select();
    }
  }, [editingTags]);

  function startContentEdit() {
    if (busy) {
      return;
    }

    setContent(memory.content);
    setError("");
    setEditingTags(false);
    setEditingContent(true);
  }

  function startTagsEdit() {
    if (busy) {
      return;
    }

    setTags(memory.tags.join(", "));
    setError("");
    setEditingContent(false);
    setEditingTags(true);
  }

  function onContentTouchEnd(event: TouchEvent) {
    const now = Date.now();
    if (now - lastContentTap.current < 350) {
      event.preventDefault();
      lastContentTap.current = 0;
      startContentEdit();
      return;
    }

    lastContentTap.current = now;
  }

  function onTagsTouchEnd(event: TouchEvent) {
    const now = Date.now();
    if (now - lastTagsTap.current < 350) {
      event.preventDefault();
      lastTagsTap.current = 0;
      startTagsEdit();
      return;
    }

    lastTagsTap.current = now;
  }

  async function saveContent() {
    const next = content.trim();
    if (next === memory.content) {
      setContent(memory.content);
      setEditingContent(false);
      return;
    }

    if (next === "") {
      setError("Memory text cannot be empty.");
      contentRef.current?.focus();
      return;
    }

    setError("");
    try {
      await onSave({ content: next, tags: memory.tags });
      setEditingContent(false);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Could not save.");
      contentRef.current?.focus();
    }
  }

  async function saveTags() {
    const next = parseTags(tags);
    if (next.join("\0") === memory.tags.join("\0")) {
      setTags(memory.tags.join(", "));
      setEditingTags(false);
      return;
    }

    setError("");
    try {
      await onSave({ content: memory.content, tags: next });
      setEditingTags(false);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Could not save.");
      tagsRef.current?.focus();
    }
  }

  function onContentKeyDown(event: KeyboardEvent<HTMLTextAreaElement>) {
    if (event.key === "Escape") {
      event.preventDefault();
      skipContentSave.current = true;
      setContent(memory.content);
      setError("");
      setEditingContent(false);
    }
  }

  function onTagsKeyDown(event: KeyboardEvent<HTMLInputElement>) {
    if (event.key === "Escape") {
      event.preventDefault();
      skipTagsSave.current = true;
      setTags(memory.tags.join(", "));
      setError("");
      setEditingTags(false);
    }

    if (event.key === "Enter") {
      event.preventDefault();
      event.currentTarget.blur();
    }
  }

  return (
    <article className="group relative h-full border border-[#d7d0c4] bg-[#fffdf8] px-4 py-3">
      {editingContent ? (
        <textarea
          ref={contentRef}
          aria-label="Memory text"
          className="m-0 w-full resize-none border-0 bg-transparent p-0 pr-10 font-[inherit] text-base leading-[inherit] text-inherit outline-none"
          rows={1}
          value={content}
          disabled={busy}
          onChange={(event) => setContent(event.target.value)}
          onBlur={() => {
            if (skipContentSave.current) {
              skipContentSave.current = false;
              return;
            }

            void saveContent();
          }}
          onKeyDown={onContentKeyDown}
        />
      ) : (
        <p
          className="m-0 cursor-text whitespace-pre-wrap pr-10"
          tabIndex={0}
          onDoubleClick={startContentEdit}
          onTouchEnd={onContentTouchEnd}
          onKeyDown={(event) => {
            if (event.key === "Enter" || event.key === "F2") {
              event.preventDefault();
              startContentEdit();
            }
          }}
        >
          {memory.content}
        </p>
      )}
      {editingTags ? (
        <input
          ref={tagsRef}
          aria-label="Tags"
          className="mt-2 w-full border-0 bg-transparent p-0 font-[inherit] text-base text-[#5c5348] outline-none"
          value={tags}
          disabled={busy}
          placeholder="Comma separated"
          onChange={(event) => setTags(event.target.value)}
          onBlur={() => {
            if (skipTagsSave.current) {
              skipTagsSave.current = false;
              return;
            }

            void saveTags();
          }}
          onKeyDown={onTagsKeyDown}
        />
      ) : memory.tags.length > 0 ? (
        <ul
          className="mt-2 mb-0 flex cursor-text list-none flex-wrap gap-1.5 p-0"
          onDoubleClick={startTagsEdit}
          onTouchEnd={onTagsTouchEnd}
        >
          {memory.tags.map((tag) => (
            <li key={tag}>
              <MemoryTag tag={tag} />
            </li>
          ))}
        </ul>
      ) : (
        <p
          className="mt-2 mb-0 cursor-text text-sm text-[#5c5348] opacity-100 [@media(hover:hover)]:opacity-0 [@media(hover:hover)]:group-hover:opacity-100 [@media(hover:hover)]:group-focus-within:opacity-100"
          onDoubleClick={startTagsEdit}
          onTouchEnd={onTagsTouchEnd}
        >
          Add tags
        </p>
      )}
      {memory.linked.length > 0 ? (
        <ul className="mt-2 mb-0 list-none p-0 text-sm">
          {memory.linked.map((link) => (
            <li key={link.link_id}>
              {linkedFromMemory(memory.id, link)}
            </li>
          ))}
        </ul>
      ) : null}
      {error ? (
        <Alert color="failure" role="status" className="mt-2">
          {error}
        </Alert>
      ) : null}
      <div className="absolute top-2 right-2 opacity-100 transition-opacity [@media(hover:hover)]:opacity-0 [@media(hover:hover)]:group-hover:opacity-100 [@media(hover:hover)]:group-focus-within:opacity-100">
        <Button
          color="light"
          size="xs"
          type="button"
          disabled={busy}
          aria-label="Delete"
          onClick={() => void onDelete()}
        >
          <HiOutlineTrash className="h-4 w-4" aria-hidden />
        </Button>
      </div>
    </article>
  );
}
