import { Button, TextInput } from "flowbite-react";
import { useEffect, useRef, useState, type KeyboardEvent } from "react";
import { HiOutlinePencil } from "react-icons/hi2";

export function ToolServerUrl({
  url,
  busy,
  onSave,
}: {
  url: string;
  busy: boolean;
  onSave: (url: string) => void;
}) {
  const [editing, setEditing] = useState(false);
  const [value, setValue] = useState(url);
  const inputRef = useRef<HTMLInputElement>(null);
  const skipSave = useRef(false);
  const closed = useRef(false);

  useEffect(() => {
    if (editing) {
      inputRef.current?.focus();
      inputRef.current?.select();
    }
  }, [editing]);

  function startEdit() {
    if (busy) {
      return;
    }
    closed.current = false;
    setValue(url);
    setEditing(true);
  }

  function cancel() {
    skipSave.current = true;
    closed.current = true;
    setValue(url);
    setEditing(false);
  }

  function save() {
    if (skipSave.current) {
      skipSave.current = false;
      return;
    }
    if (closed.current) {
      return;
    }
    closed.current = true;
    const next = value.trim();
    setEditing(false);
    if (!next || next === url) {
      setValue(url);
      return;
    }
    onSave(next);
  }

  function onKeyDown(event: KeyboardEvent<HTMLInputElement>) {
    if (event.key === "Enter") {
      event.preventDefault();
      save();
    }
    if (event.key === "Escape") {
      event.preventDefault();
      cancel();
    }
  }

  if (editing) {
    return (
      <div className="mb-2">
        <TextInput
          ref={inputRef}
          aria-label="MCP URL"
          type="url"
          value={value}
          disabled={busy}
          autoComplete="off"
          onChange={(event) => setValue(event.target.value)}
          onBlur={save}
          onKeyDown={onKeyDown}
        />
      </div>
    );
  }

  return (
    <p className="mb-2 flex items-center gap-2">
      <span className="min-w-0 wrap-break-word">{url}</span>
      <Button
        color="light"
        size="xs"
        type="button"
        disabled={busy}
        aria-label="Edit MCP URL"
        onClick={startEdit}
      >
        <HiOutlinePencil className="h-4 w-4" aria-hidden />
      </Button>
    </p>
  );
}
