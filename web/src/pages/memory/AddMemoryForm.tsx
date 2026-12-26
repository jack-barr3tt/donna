import Axios from "axios";
import { Alert, Button, Label, Textarea, TextInput } from "flowbite-react";
import { useState, type SubmitEvent } from "react";
import { useCreateMemory, type Memory } from "../../api/generated";
import { requestError } from "../../api/errors";
import { parseTags } from "../../lib/memory";

type AddMemoryFormProps = {
  onCreated: () => Promise<void>;
  onCancel: () => void;
};

export function AddMemoryForm({ onCreated, onCancel }: AddMemoryFormProps) {
  const create = useCreateMemory();
  const [content, setContent] = useState("");
  const [tags, setTags] = useState("");
  const [error, setError] = useState("");
  const [matches, setMatches] = useState<Memory[]>([]);

  async function submit(force: boolean) {
    setError("");
    try {
      await create.mutateAsync({
        data: {
          content,
          tags: parseTags(tags),
          force: force || undefined,
        },
      });
      setContent("");
      setTags("");
      setMatches([]);
      await onCreated();
    } catch (err) {
      if (Axios.isAxiosError(err) && err.response?.status === 409) {
        const candidates = err.response.data?.candidates;
        setMatches(Array.isArray(candidates) ? candidates : []);
        setError(requestError(err, "Matching memories already exist."));
        return;
      }

      setMatches([]);
      setError(requestError(err, "Could not add memory."));
    }
  }

  async function onSubmit(event: SubmitEvent) {
    event.preventDefault();
    await submit(false);
  }

  return (
    <form className="mb-6 grid max-w-xl gap-3" onSubmit={(event) => void onSubmit(event)}>
      <div>
        <Label htmlFor="memory-content">Add memory</Label>
        <Textarea
          id="memory-content"
          rows={3}
          value={content}
          onChange={(event) => {
            setContent(event.target.value);
            setMatches([]);
          }}
          placeholder="One or two sentences about a person, place or fact"
          required
        />
      </div>
      <div>
        <Label htmlFor="memory-tags">Tags</Label>
        <TextInput
          id="memory-tags"
          value={tags}
          onChange={(event) => setTags(event.target.value)}
          placeholder="Optional, comma separated"
        />
      </div>
      {error ? (
        <Alert color="failure" role="status">
          {error}
        </Alert>
      ) : null}
      {matches.length > 0 ? (
        <ul className="m-0 list-none p-0 text-sm">
          {matches.map((item) => (
            <li key={item.id} className="border border-[#d7d0c4] bg-[#fffdf8] px-3 py-2">
              {item.content}
            </li>
          ))}
        </ul>
      ) : null}
      <div className="flex flex-wrap gap-2">
        <Button type="submit" disabled={create.isPending}>
          Add
        </Button>
        {matches.length > 0 ? (
          <Button color="light" type="button" disabled={create.isPending} onClick={() => void submit(true)}>
            Add anyway
          </Button>
        ) : null}
        <Button color="light" type="button" disabled={create.isPending} onClick={onCancel}>
          Cancel
        </Button>
      </div>
    </form>
  );
}
