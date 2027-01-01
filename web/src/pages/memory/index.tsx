import { useQueryClient } from "@tanstack/react-query";
import { Alert, Button, Label, TextInput } from "flowbite-react";
import { useState } from "react";
import { HiOutlineMagnifyingGlass } from "react-icons/hi2";
import {
  getListMemoriesInfiniteQueryKey,
  useListMemoriesInfinite,
  useSyncPush,
  type MemoryDeletePayload,
  type MemoryUpdatePayload,
} from "../../api/generated";
import { requestError } from "../../api/errors";
import { LoadMore } from "../../components/LoadMore";
import { useAuth } from "../../components/useAuth";
import { memoryRejection } from "../../lib/memory";
import { AddMemoryForm } from "./AddMemoryForm";
import { MemoryCard } from "./MemoryCard";

export function Memory() {
  const { loggedIn } = useAuth();
  const queryClient = useQueryClient();
  const push = useSyncPush();
  const [query, setQuery] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [adding, setAdding] = useState(false);

  const params = {
    query: query.trim() || undefined,
  };
  const memoriesQuery = useListMemoriesInfinite(params, {
    query: {
      enabled: loggedIn,
      refetchInterval: 5000,
      refetchOnWindowFocus: true,
      initialPageParam: undefined,
      getNextPageParam: (lastPage) => lastPage.cursor,
    },
  });
  const memories = memoriesQuery.data?.pages.flatMap((page) => page.memories) ?? [];

  async function pushOp(
    type: "memory.update" | "memory.delete",
    payload: MemoryUpdatePayload | MemoryDeletePayload,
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
      await queryClient.invalidateQueries({ queryKey: getListMemoriesInfiniteQueryKey() });
    } catch (err) {
      setError(err instanceof Error ? err.message : requestError(err, "Could not update memory."));
      throw err;
    } finally {
      setBusy(false);
    }
  }

  return (
    <main>
      {loggedIn && adding ? (
        <AddMemoryForm
          onCreated={async () => {
            await queryClient.invalidateQueries({ queryKey: getListMemoriesInfiniteQueryKey() });
            setAdding(false);
          }}
          onCancel={() => setAdding(false)}
        />
      ) : null}
      <div className="mb-4 flex items-center gap-3">
        <div className="min-w-0 flex-1">
          <Label htmlFor="memory-search" className="sr-only">
            Search
          </Label>
          <TextInput
            id="memory-search"
            icon={HiOutlineMagnifyingGlass}
            value={query}
            onChange={(event) => setQuery(event.target.value)}
            placeholder="Search memories"
          />
        </div>
        {loggedIn && !adding ? (
          <Button type="button" onClick={() => setAdding(true)}>
            Add
          </Button>
        ) : null}
      </div>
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
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4">
        {memories.map((item) => (
          <MemoryCard
            key={item.id}
            memory={item}
            busy={busy}
            onSave={(patch) => pushOp("memory.update", { id: item.id, ...patch })}
            onDelete={() => pushOp("memory.delete", { id: item.id })}
          />
        ))}
      </div>
      <LoadMore
        hasMore={Boolean(memoriesQuery.hasNextPage)}
        loading={memoriesQuery.isFetchingNextPage}
        onLoadMore={() => void memoriesQuery.fetchNextPage()}
      />
    </main>
  );
}
