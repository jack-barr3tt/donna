import { Alert, Button, Label, Textarea, TextInput, ToggleSwitch } from "flowbite-react";
import { useState } from "react";
import type { Memory } from "../../api/generated";
import { parseTags } from "../../lib/memory";

type MemoryCardProps = {
  memory: Memory;
  busy: boolean;
  onSave: (patch: { subject: string; content: string; tags: string[] }) => Promise<void>;
  onConfirm: () => Promise<void>;
  onDelete: () => Promise<void>;
  onPin: (pinned: boolean) => Promise<void>;
};

export function MemoryCard({ memory, busy, onSave, onConfirm, onDelete, onPin }: MemoryCardProps) {
  const [editing, setEditing] = useState(false);
  const [subject, setSubject] = useState(memory.subject);
  const [content, setContent] = useState(memory.content);
  const [tags, setTags] = useState(memory.tags.join(", "));
  const [error, setError] = useState("");

  async function save() {
    setError("");
    try {
      await onSave({ subject, content, tags: parseTags(tags) });
      setEditing(false);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Could not save.");
    }
  }

  const flags = [memory.unconfirmed ? "unconfirmed" : "", memory.pinned ? "pinned" : ""].filter(Boolean);

  return (
    <article className="border border-[#d7d0c4] bg-[#fffdf8] px-4 py-3">
      <div className="flex flex-wrap items-baseline justify-between gap-2">
        <h2 className="m-0 text-[1.15rem]">{memory.subject}</h2>
        {flags.length > 0 ? <p className="m-0 text-sm text-[#5c5348]">{flags.join(" · ")}</p> : null}
      </div>
      {editing ? (
        <div className="mt-3 grid gap-3">
          <div>
            <Label htmlFor={`subject-${memory.id}`}>Subject</Label>
            <TextInput id={`subject-${memory.id}`} value={subject} onChange={(event) => setSubject(event.target.value)} />
          </div>
          <div>
            <Label htmlFor={`content-${memory.id}`}>Content</Label>
            <Textarea id={`content-${memory.id}`} rows={3} value={content} onChange={(event) => setContent(event.target.value)} />
          </div>
          <div>
            <Label htmlFor={`tags-${memory.id}`}>Tags</Label>
            <TextInput id={`tags-${memory.id}`} value={tags} onChange={(event) => setTags(event.target.value)} />
          </div>
          <div className="flex flex-wrap gap-2">
            <Button type="button" disabled={busy} onClick={() => void save()}>
              Save
            </Button>
            <Button color="light" type="button" disabled={busy} onClick={() => setEditing(false)}>
              Cancel
            </Button>
          </div>
        </div>
      ) : (
        <p className="mt-2 mb-0 whitespace-pre-wrap">{memory.content}</p>
      )}
      {memory.tags.length > 0 && !editing ? (
        <p className="mt-2 mb-0 text-sm text-[#5c5348]">{memory.tags.join(", ")}</p>
      ) : null}
      {memory.linked.length > 0 ? (
        <ul className="mt-2 mb-0 list-none p-0 text-sm">
          {memory.linked.map((link) => (
            <li key={`${link.id}-${link.relation}`}>
              {link.relation}: {link.subject}
              {link.unconfirmed ? " (unconfirmed)" : ""}
            </li>
          ))}
        </ul>
      ) : null}
      {error ? (
        <Alert color="failure" role="status" className="mt-2">
          {error}
        </Alert>
      ) : null}
      <div className="mt-3 flex flex-wrap items-center gap-2">
        {memory.unconfirmed ? (
          <Button type="button" disabled={busy} onClick={() => void onConfirm()}>
            Confirm
          </Button>
        ) : null}
        <Button color="light" type="button" disabled={busy} onClick={() => setEditing(true)}>
          Edit
        </Button>
        <Button color="light" type="button" disabled={busy} onClick={() => void onDelete()}>
          Delete
        </Button>
        <ToggleSwitch checked={memory.pinned} disabled={busy} label="Pin" onChange={(checked) => void onPin(checked)} />
      </div>
    </article>
  );
}
