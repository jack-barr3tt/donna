import { useQueryClient } from "@tanstack/react-query";
import { Alert, Button, Label, Select, Textarea, TextInput } from "flowbite-react";
import { useEffect, useState } from "react";
import {
  getGetToolServerQueryKey,
  getListToolsQueryKey,
  getToolServer,
  listTools,
  probeToolServer,
  startToolOAuth,
  useCreateToolServer,
  useUpdateToolServer,
  type ProbeTool,
} from "../../api/generated";
import { requestError } from "../../api/errors";
import {
  classificationsFromDrafts,
  draftsFromProbe,
  draftsFromSaved,
  isServerName,
  suggestServerName,
  type ToolAuth,
  type ToolDraft,
  type ToolTrust,
} from "../../lib/tools";
import { ToolClassifyList } from "./ToolClassifyList";

type Step = "connect" | "auth" | "classify";

export function ToolWizard({
  mode,
  serverName,
  onClose,
}: {
  mode: "add" | "edit";
  serverName?: string;
  onClose: () => void;
}) {
  const queryClient = useQueryClient();
  const create = useCreateToolServer();
  const update = useUpdateToolServer();

  const [step, setStep] = useState<Step>(mode === "edit" ? "classify" : "connect");
  const [name, setName] = useState(serverName ?? "");
  const [url, setUrl] = useState("");
  const [auth, setAuth] = useState<ToolAuth>("none");
  const [token, setToken] = useState("");
  const [tokenSet, setTokenSet] = useState(false);
  const [clientId, setClientId] = useState("");
  const [clientSecret, setClientSecret] = useState("");
  const [trust, setTrust] = useState<ToolTrust>("untrusted");
  const [note, setNote] = useState("");
  const [tools, setTools] = useState<ToolDraft[]>([]);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [loaded, setLoaded] = useState(mode === "add");

  useEffect(() => {
    if (mode !== "edit" || !serverName) {
      return;
    }
    const nameToLoad = serverName;
    let cancelled = false;
    async function load() {
      setBusy(true);
      setError("");
      try {
        const [saved, listed] = await Promise.all([getToolServer(nameToLoad), listTools()]);
        if (cancelled) {
          return;
        }
        const live = listed.find((server) => server.name === nameToLoad);
        setName(saved.name);
        setUrl(saved.url);
        setAuth(saved.auth);
        setTokenSet(saved.token_set);
        setTrust(saved.trust);
        setNote(saved.note ?? "");
        setTools(draftsFromSaved(saved.tools, live?.tools ?? []));
        setLoaded(true);
      } catch (err) {
        if (!cancelled) {
          setError(requestError(err, "Could not load the tool server."));
        }
      } finally {
        if (!cancelled) {
          setBusy(false);
        }
      }
    }
    void load();
    return () => {
      cancelled = true;
    };
  }, [mode, serverName]);

  async function discover(nextToken = token) {
    setBusy(true);
    setError("");
    try {
      const probed = await probeToolServer({
        url: url.trim(),
        ...(nextToken.trim() ? { token: nextToken.trim() } : {}),
      });
      setAuth(probed.auth);
      applyProbe(probed.tools, probed.auth, nextToken);
      return probed;
    } catch (err) {
      setError(requestError(err, "Could not probe the MCP server."));
      return null;
    } finally {
      setBusy(false);
    }
  }

  function applyProbe(probed: ProbeTool[], detected: ToolAuth, usedToken: string) {
    if (detected === "bearer" && probed.length === 0 && !usedToken.trim() && !tokenSet) {
      setStep("auth");
      setTools([]);
      return;
    }
    if (detected === "oauth" && probed.length === 0) {
      setStep(mode === "add" ? "auth" : "classify");
      if (mode === "add") {
        setTools([]);
      }
      return;
    }
    if (mode === "edit" && probed.length === 0) {
      setError("The probe did not list any tools. Stored classification is unchanged.");
      setStep("classify");
      return;
    }
    setTools((current) => mergeProbe(current, probed, mode === "edit"));
    setStep("classify");
  }

  async function onProbe() {
    if (!url.trim()) {
      setError("Enter the MCP server URL.");
      return;
    }
    if (mode === "add") {
      const suggested = name.trim() || suggestServerName(url.trim());
      if (!name.trim() && suggested) {
        setName(suggested);
      }
      if (!isServerName(suggested) && !isServerName(name.trim())) {
        setError("Name must be a lowercase identifier.");
        return;
      }
    }
    await discover();
  }

  async function connectOAuth(savedName: string) {
    const started = await startToolOAuth({ server: savedName });
    window.location.assign(started.authorization_url);
  }

  async function onSave() {
    setBusy(true);
    setError("");
    try {
      const body = {
        url: url.trim(),
        auth,
        trust,
        note: note.trim(),
        enabled: true,
        tools: classificationsFromDrafts(tools),
        ...(auth === "bearer" && token.trim() ? { token: token.trim() } : {}),
        ...(auth === "oauth" && clientId.trim() ? { client_id: clientId.trim() } : {}),
        ...(auth === "oauth" && clientSecret.trim() ? { client_secret: clientSecret.trim() } : {}),
      };
      const savedName = mode === "add" ? name.trim() : (serverName ?? name);
      if (mode === "add") {
        if (!isServerName(savedName)) {
          setError("Name must be a lowercase identifier.");
          return;
        }
        if (auth === "bearer" && !token.trim()) {
          setError("Enter the bearer token.");
          return;
        }
        await create.mutateAsync({ data: { name: savedName, ...body } });
      } else {
        await update.mutateAsync({ name: savedName, data: body });
      }
      await queryClient.invalidateQueries({ queryKey: getListToolsQueryKey() });
      await queryClient.invalidateQueries({ queryKey: getGetToolServerQueryKey(savedName) });
      if (auth === "oauth" && !(mode === "edit" && tokenSet)) {
        try {
          await connectOAuth(savedName);
        } catch (oauthErr) {
          setError(requestError(oauthErr, "The server was saved, but OAuth could not start."));
        }
        return;
      }
      onClose();
    } catch (err) {
      setError(requestError(err, "Could not save the tool server."));
    } finally {
      setBusy(false);
    }
  }

  async function onConnect() {
    const savedName = serverName ?? name.trim();
    setBusy(true);
    setError("");
    try {
      if (mode === "edit") {
        await update.mutateAsync({
          name: savedName,
          data: {
            url: url.trim(),
            auth,
            trust,
            note: note.trim(),
            enabled: true,
            tools: classificationsFromDrafts(tools),
            ...(clientId.trim() ? { client_id: clientId.trim() } : {}),
            ...(clientSecret.trim() ? { client_secret: clientSecret.trim() } : {}),
          },
        });
      }
      await connectOAuth(savedName);
    } catch (err) {
      setError(requestError(err, "Could not start OAuth."));
      setBusy(false);
    }
  }

  if (!loaded) {
    return (
      <section className="mb-6 border border-[#d9d0c1] p-3">
        <h3 className="mb-2 text-[1.1rem]">{mode === "add" ? "Add a tool server" : `Edit ${serverName}`}</h3>
        {error ? (
          <Alert className="mb-4" color="failure" role="status">
            {error}
          </Alert>
        ) : (
          <p>Loading…</p>
        )}
        <Button color="light" type="button" onClick={onClose}>
          Cancel
        </Button>
      </section>
    );
  }

  return (
    <section className="mb-6 border border-[#d9d0c1] p-3">
      <h3 className="mb-2 text-[1.1rem]">{mode === "add" ? "Add a tool server" : `Edit ${name}`}</h3>
      {error ? (
        <Alert className="mb-4" color="failure" role="status">
          {error}
        </Alert>
      ) : null}

      {step === "connect" ? (
        <div className="grid gap-3.5">
          <div className="grid gap-1.5">
            <Label htmlFor="toolServerUrl">MCP URL</Label>
            <TextInput
              id="toolServerUrl"
              type="url"
              value={url}
              onChange={(event) => setUrl(event.target.value)}
              autoComplete="off"
            />
          </div>
          <div className="grid gap-1.5">
            <Label htmlFor="toolServerName">Name</Label>
            <TextInput
              id="toolServerName"
              value={name}
              onChange={(event) => setName(event.target.value)}
              autoComplete="off"
            />
          </div>
          <div className="flex flex-wrap gap-2.5">
            <Button type="button" onClick={() => void onProbe()} disabled={busy}>
              Probe
            </Button>
            <Button color="light" type="button" onClick={onClose}>
              Cancel
            </Button>
          </div>
        </div>
      ) : null}

      {step === "auth" ? (
        <div className="grid gap-3.5">
          <p className="m-0">
            Detected auth: {auth === "oauth" ? "OAuth" : auth === "bearer" ? "bearer token" : "none"}.
          </p>
          {auth === "bearer" ? (
            <div className="grid gap-1.5">
              <Label htmlFor="toolServerToken">Bearer token</Label>
              <TextInput
                id="toolServerToken"
                type="password"
                value={token}
                onChange={(event) => setToken(event.target.value)}
                autoComplete="off"
              />
            </div>
          ) : null}
          {auth === "oauth" ? (
            <>
              <p className="m-0">
                Save the server, then the browser will open the authorization page. Enter a client ID
                and secret only when the authorization server needs a pre-registered client.
              </p>
              <div className="grid gap-1.5">
                <Label htmlFor="toolServerClientId">OAuth client ID</Label>
                <TextInput
                  id="toolServerClientId"
                  value={clientId}
                  onChange={(event) => setClientId(event.target.value)}
                  autoComplete="off"
                />
              </div>
              <div className="grid gap-1.5">
                <Label htmlFor="toolServerClientSecret">OAuth client secret</Label>
                <TextInput
                  id="toolServerClientSecret"
                  type="password"
                  value={clientSecret}
                  onChange={(event) => setClientSecret(event.target.value)}
                  autoComplete="off"
                />
              </div>
            </>
          ) : null}
          <div className="flex flex-wrap gap-2.5">
            {auth === "bearer" ? (
              <Button type="button" onClick={() => void discover()} disabled={busy || !token.trim()}>
                Discover tools
              </Button>
            ) : null}
            {auth === "oauth" ? (
              <Button type="button" onClick={() => setStep("classify")} disabled={busy}>
                Continue
              </Button>
            ) : null}
            <Button color="light" type="button" onClick={() => setStep("connect")}>
              Back
            </Button>
            <Button color="light" type="button" onClick={onClose}>
              Cancel
            </Button>
          </div>
        </div>
      ) : null}

      {step === "classify" ? (
        <div className="grid gap-3.5">
          {mode === "edit" ? (
            <>
              <div className="grid gap-1.5">
                <Label htmlFor="toolServerUrl">MCP URL</Label>
                <TextInput
                  id="toolServerUrl"
                  type="url"
                  value={url}
                  onChange={(event) => setUrl(event.target.value)}
                  autoComplete="off"
                />
              </div>
              <p className="m-0">
                Auth: {auth === "oauth" ? "OAuth" : auth === "bearer" ? "bearer token" : "none"}
                {tokenSet ? " · a credential is stored" : ""}
              </p>
            </>
          ) : (
            <p className="m-0">
              {name} · {url} · {auth === "oauth" ? "OAuth" : auth === "bearer" ? "bearer token" : "no auth"}
            </p>
          )}
          {auth === "bearer" ? (
            <div className="grid gap-1.5">
              <Label htmlFor="toolServerToken">Bearer token</Label>
              <TextInput
                id="toolServerToken"
                type="password"
                placeholder={tokenSet ? "A token is stored" : "No token stored"}
                value={token}
                onChange={(event) => setToken(event.target.value)}
                autoComplete="off"
              />
            </div>
          ) : null}
          {auth === "oauth" ? (
            <>
              <div className="grid gap-1.5">
                <Label htmlFor="toolServerClientId">OAuth client ID</Label>
                <TextInput
                  id="toolServerClientId"
                  value={clientId}
                  onChange={(event) => setClientId(event.target.value)}
                  autoComplete="off"
                />
              </div>
              <div className="grid gap-1.5">
                <Label htmlFor="toolServerClientSecret">OAuth client secret</Label>
                <TextInput
                  id="toolServerClientSecret"
                  type="password"
                  placeholder={tokenSet ? "Leave blank to keep the stored secret" : "Optional"}
                  value={clientSecret}
                  onChange={(event) => setClientSecret(event.target.value)}
                  autoComplete="off"
                />
              </div>
            </>
          ) : null}
          <div className="grid gap-1.5">
            <Label htmlFor="toolServerTrust">Trust</Label>
            <Select
              id="toolServerTrust"
              value={trust}
              onChange={(event) => setTrust(event.target.value === "trusted" ? "trusted" : "untrusted")}
            >
              <option value="untrusted">Untrusted</option>
              <option value="trusted">Trusted</option>
            </Select>
          </div>
          <div className="grid gap-1.5">
            <Label htmlFor="toolServerNote">Note</Label>
            <Textarea
              id="toolServerNote"
              rows={3}
              value={note}
              onChange={(event) => setNote(event.target.value)}
            />
          </div>
          <div>
            <h4 className="mb-2 text-[1.05rem]">Classify tools</h4>
            <p className="mb-3">
              Enable the tools Donna may use. A pure tool only reads or computes. An impure tool
              changes something. A read that sends private data elsewhere is impure, because its
              arguments can carry that data to another party.
            </p>
            <ToolClassifyList tools={tools} trust={trust} onChange={setTools} />
          </div>
          <div className="flex flex-wrap gap-2.5">
            <Button type="button" onClick={() => void onSave()} disabled={busy}>
              {auth === "oauth" && !(mode === "edit" && tokenSet) ? "Save and connect" : "Save"}
            </Button>
            {mode === "edit" && auth === "oauth" ? (
              <Button color="light" type="button" onClick={() => void onConnect()} disabled={busy}>
                Connect
              </Button>
            ) : null}
            {mode === "edit" ? (
              <Button color="light" type="button" onClick={() => void discover()} disabled={busy}>
                Discover tools
              </Button>
            ) : (
              <Button
                color="light"
                type="button"
                onClick={() => setStep(auth === "none" ? "connect" : "auth")}
              >
                Back
              </Button>
            )}
            <Button color="light" type="button" onClick={onClose}>
              Cancel
            </Button>
          </div>
        </div>
      ) : null}
    </section>
  );
}

function mergeProbe(current: ToolDraft[], probed: ProbeTool[], editing: boolean): ToolDraft[] {
  if (!editing || current.length === 0) {
    return draftsFromProbe(probed);
  }
  const currentByName = new Map(current.map((tool) => [tool.name, tool]));
  return probed
    .map((tool) => {
      const existing = currentByName.get(tool.name);
      if (existing) {
        return {
          ...existing,
          description: tool.description ?? existing.description,
          inputSchema: tool.input_schema,
        };
      }
      return {
        name: tool.name,
        description: tool.description ?? "",
        access: "impure" as const,
        approval: "manual" as const,
        enabled: false,
        inputSchema: tool.input_schema,
        newlyDiscovered: true,
      };
    })
    .sort((a, b) => a.name.localeCompare(b.name));
}
