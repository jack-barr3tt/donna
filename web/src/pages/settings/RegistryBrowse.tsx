import { Link, useNavigate, useParams } from "@tanstack/react-router";
import { Alert, Button, Label, TextInput } from "flowbite-react";
import { useState } from "react";
import {
  getRegistryServer,
  useGetRegistryCategoryInfinite,
  useGetRegistryHome,
  useSearchRegistryServersInfinite,
  type RegistryRemote,
  type RegistryServer,
  type ToolEnvVar,
} from "../../api/generated";
import { requestError } from "../../api/errors";
import { LoadMore } from "../../components/LoadMore";
import { RegistryLocalForm } from "./RegistryLocalForm";
import { RegistryRemoteForm } from "./RegistryRemoteForm";
import { RegistryResult } from "./RegistryResult";

const cardGrid = "grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-3";

export function RegistryBrowse({
  onAddRemote,
  onAddLocal,
}: {
  onAddRemote: (input: {
    server: RegistryServer;
    remote: RegistryRemote;
    url: string;
  }) => void;
  onAddLocal: (input: {
    server: RegistryServer;
    command: string;
    args: string[];
    env: ToolEnvVar[];
  }) => void;
}) {
  const navigate = useNavigate();
  const params = useParams({ strict: false }) as { category?: string };
  const category = params.category ?? "";
  const [draft, setDraft] = useState("");
  const [search, setSearch] = useState("");
  const [adding, setAdding] = useState("");
  const [error, setError] = useState("");
  const [pending, setPending] = useState<{ server: RegistryServer; remote: RegistryRemote } | null>(
    null,
  );
  const [pendingLocal, setPendingLocal] = useState<RegistryServer | null>(null);
  const home = useGetRegistryHome({ query: { enabled: search === "" && category === "" } });
  const listed = useGetRegistryCategoryInfinite(category, undefined, {
    query: {
      enabled: search === "" && category !== "",
      initialPageParam: 0,
      getNextPageParam: (lastPage, pages) =>
        lastPage.has_more ? pages.reduce((offset, page) => offset + page.servers.length, 0) : undefined,
    },
  });
  const found = useSearchRegistryServersInfinite(
    { q: search },
    {
      query: {
        enabled: search !== "",
        initialPageParam: 0,
        getNextPageParam: (lastPage, pages) =>
          lastPage.has_more ? pages.reduce((offset, page) => offset + page.servers.length, 0) : undefined,
      },
    },
  );
  const listedServers = listed.data?.pages.flatMap((page) => page.servers) ?? [];
  const foundServers = found.data?.pages.flatMap((page) => page.servers) ?? [];
  const listedName = listed.data?.pages[0]?.name ?? category;

  function onSearch() {
    setSearch(draft.trim());
  }

  function showHome() {
    setDraft("");
    setSearch("");
    void navigate({ to: "/settings/registry" });
  }

  async function onCardAdd(server: RegistryServer) {
    setError("");
    setAdding(server.name);
    try {
      const listing = await getRegistryServer(server.name);
      if (listing.local) {
        if (!listing.installable || !listing.local.installable) {
          setError(listing.reason ?? listing.local.reason ?? "Donna cannot add this server.");
          return;
        }
        setPendingLocal(listing);
        return;
      }
      const remote = listing.remotes.find((item) => item.installable);
      if (!listing.installable || !remote) {
        setError(listing.reason ?? "Donna cannot add this server.");
        return;
      }
      if (remote.variables.length === 0) {
        onAddRemote({ server: listing, remote, url: remote.url });
        return;
      }
      setPending({ server: listing, remote });
    } catch (err) {
      setError(requestError(err, "Could not load that registry listing."));
    } finally {
      setAdding("");
    }
  }

  if (pendingLocal?.local) {
    return (
      <RegistryLocalForm
        server={pendingLocal}
        local={pendingLocal.local}
        onCancel={() => setPendingLocal(null)}
        onReady={(input) => onAddLocal({ server: pendingLocal, ...input })}
      />
    );
  }

  if (pending) {
    return (
      <RegistryRemoteForm
        server={pending.server}
        remote={pending.remote}
        onCancel={() => setPending(null)}
        onReady={(url) => onAddRemote({ server: pending.server, remote: pending.remote, url })}
      />
    );
  }

  const loading = search !== "" ? found.isLoading : category !== "" ? listed.isLoading : home.isLoading;
  const loadError =
    search !== "" ? found.error : category !== "" ? listed.error : home.error;
  const failed = search !== "" ? found.isError : category !== "" ? listed.isError : home.isError;

  return (
    <section>
      <p className="mb-4">
        Browse mcp.tc by category, or search. Each category shows its six most popular servers Donna
        can add, including remote HTTP and SSE servers and local npx or uvx servers. Catalogue from{" "}
        <a href="https://mcp.tc" target="_blank" rel="noreferrer" className="underline">
          mcp.tc
        </a>
        .{" "}
        <Link to="/settings/tools" className="underline">
          Installed tools
        </Link>
      </p>
      <div className="mb-4 grid gap-1.5">
        <Label htmlFor="registrySearch">Search</Label>
        <div className="flex flex-wrap gap-2.5">
          <TextInput
            id="registrySearch"
            className="min-w-56 flex-1"
            value={draft}
            autoComplete="off"
            onChange={(event) => setDraft(event.target.value)}
            onKeyDown={(event) => {
              if (event.key === "Enter") {
                event.preventDefault();
                onSearch();
              }
            }}
          />
          <Button type="button" onClick={onSearch}>
            Search
          </Button>
          {search !== "" || category !== "" ? (
            <Button color="light" type="button" onClick={showHome}>
              All categories
            </Button>
          ) : null}
        </div>
      </div>
      {failed ? (
        <Alert className="mb-4" color="failure" role="status">
          {requestError(loadError, "Could not load the mcp.tc catalogue.")}
        </Alert>
      ) : null}
      {error ? (
        <Alert className="mb-4" color="failure" role="status">
          {error}
        </Alert>
      ) : null}
      {loading ? <p>Loading registry…</p> : null}
      {search !== "" ? (
        <>
          {found.isSuccess && foundServers.length === 0 ? <p>No registry servers matched.</p> : null}
          <div className={cardGrid}>
            {foundServers.map((server) => (
              <RegistryResult
                key={server.name}
                server={server}
                adding={adding === server.name}
                onAdd={() => void onCardAdd(server)}
              />
            ))}
          </div>
          <LoadMore
            hasMore={Boolean(found.hasNextPage)}
            loading={found.isFetchingNextPage}
            onLoadMore={() => void found.fetchNextPage()}
          />
        </>
      ) : null}
      {search === "" && category !== "" ? (
        <>
          <h3 className="mb-3 text-[1.15rem]">{listedName}</h3>
          <div className={cardGrid}>
            {listedServers.map((server) => (
              <RegistryResult
                key={server.name}
                server={server}
                adding={adding === server.name}
                onAdd={() => void onCardAdd(server)}
              />
            ))}
          </div>
          <LoadMore
            hasMore={Boolean(listed.hasNextPage)}
            loading={listed.isFetchingNextPage}
            onLoadMore={() => void listed.fetchNextPage()}
          />
        </>
      ) : null}
      {search === "" && category === ""
        ? (home.data?.categories ?? []).map((item) => (
            <section key={item.slug} className="mb-8">
              <h3 className="mb-3 text-[1.15rem]">
                <Link
                  to="/settings/registry/$category"
                  params={{ category: item.slug }}
                  className="underline"
                >
                  {item.name}
                </Link>
              </h3>
              <div className={cardGrid}>
                {item.servers.map((server) => (
                  <RegistryResult
                    key={server.name}
                    server={server}
                    adding={adding === server.name}
                    onAdd={() => void onCardAdd(server)}
                  />
                ))}
              </div>
            </section>
          ))
        : null}
    </section>
  );
}
