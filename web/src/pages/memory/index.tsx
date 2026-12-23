import { useQueryClient } from "@tanstack/react-query";
import { Alert, Label, TextInput } from "flowbite-react";
import { useState } from "react";
import {
  getListMemoriesQueryKey,
  useListMemories,
  useSyncPush,
  type MemoryDeletePayload,
  type MemoryPinPayload,
  type MemoryUpdatePayload,
} from "../../api/generated";
import { requestError } from "../../api/errors";
import { useAuth } from "../../components/useAuth";
import { Page } from "../../components/Page";
import { memoryRejection } from "../../lib/memory";
import { MemoryCard } from "./MemoryCard";

export function Memory() {
  const { loggedIn } = useAuth();
  const queryClient = useQueryClient();
  const push = useSyncPush();
  const [query, setQuery] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  const params = {
    query: query.trim() || undefined,
  };
  const memoriesQuery = useListMemories(params, {
    query: {
      enabled: loggedIn,
      refetchInterval: 5000,
      refetchOnWindowFocus: true,
    },
  });
  const memories = memoriesQuery.data?.memories ?? [];
  const unconfirmed = memories.filter((item) => item.unconfirmed);
  const confirmed = memories.filter((item) => !item.unconfirmed);
  const overBudget =
    (memoriesQuery.data?.pinned_tokens ?? 0) > (memoriesQuery.data?.pinned_token_budget ?? 0);

  async function pushOp(
    type: "memory.update" | "memory.pin" | "memory.delete",
    payload: MemoryUpdatePayload | MemoryPinPayload | MemoryDeletePayload,
  ) {
    setBusy(true);
    setError("");
    try {
      const response = await push.mutateAsync({
        data: {
          ops: [
            {
              op_id: crypto.randomUUID(),
              type,
              client_time: new Date().toISOString(),
              payload,
            },
          ],
        },
      });
      const rejected = response.results.find((result) => result.status === "rejected");
      if (rejected) {
        throw new Error(memoryRejection(rejected.reason));
      }
      await queryClient.invalidateQueries({ queryKey: getListMemoriesQueryKey() });
    } catch (err) {
      setError(err instanceof Error ? err.message : requestError(err, "Could not update memory."));
      throw err;
    } finally {
      setBusy(false);
    }
  }

  return (
    <Page>
      <main className="max-w-xl">
        <h1 className="mb-2 text-[1.6rem]">Memory</h1>
        <div className="mb-4">
          <Label htmlFor="memory-search">Search</Label>
          <TextInput
            id="memory-search"
            value={query}
            onChange={(event) => setQuery(event.target.value)}
            placeholder="Search memories"
          />
        </div>
        {overBudget ? (
          <Alert color="info" role="status" className="mb-3">
            Pinned memories use {memoriesQuery.data?.pinned_tokens} tokens, over the budget of{" "}
            {memoriesQuery.data?.pinned_token_budget}.
          </Alert>
        ) : null}
        {memoriesQuery.isPending ? <p>Loading…</p> : null}
        {memoriesQuery.isError ? (
          <Alert color="failure" role="status">
            {requestError(memoriesQuery.error, "Could not load memories.")}
          </Alert>
        ) : null}
        {error ? (
          <Alert color="failure" role="status">
            {error}
          </Alert>
        ) : null}
        {loggedIn && memoriesQuery.isSuccess && memories.length === 0 ? <p>No memories yet.</p> : null}
        {unconfirmed.length > 0 ? (
          <section className="mb-6">
            <h2 className="mb-2 text-[1.2rem]">Unconfirmed</h2>
            <div className="grid gap-3">
              {unconfirmed.map((item) => (
                <MemoryCard
                  key={item.id}
                  memory={item}
                  busy={busy}
                  onSave={(patch) => pushOp("memory.update", { id: item.id, ...patch })}
                  onConfirm={() => pushOp("memory.update", { id: item.id, confirmed: true })}
                  onDelete={() => pushOp("memory.delete", { id: item.id })}
                  onPin={(pinned) => pushOp("memory.pin", { id: item.id, pinned })}
                />
              ))}
            </div>
          </section>
        ) : null}
        <div className="grid gap-3">
          {confirmed.map((item) => (
            <MemoryCard
              key={item.id}
              memory={item}
              busy={busy}
              onSave={(patch) => pushOp("memory.update", { id: item.id, ...patch })}
              onConfirm={() => pushOp("memory.update", { id: item.id, confirmed: true })}
              onDelete={() => pushOp("memory.delete", { id: item.id })}
              onPin={(pinned) => pushOp("memory.pin", { id: item.id, pinned })}
            />
          ))}
        </div>
      </main>
    </Page>
  );
}
