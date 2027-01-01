import { useQueryClient } from "@tanstack/react-query";
import { Alert, Button, Label, Select, Textarea, TextInput } from "flowbite-react";
import { useState } from "react";
import {
  getListToolsQueryKey,
  probeToolServer,
  startToolOAuth,
  useCreateToolServer,
  type ToolEnvVar,
} from "../../api/generated";
import { requestError } from "../../api/errors";
import {
  authLabel,
  classificationsFromDrafts,
  draftsFromProbe,
  isServerName,
  suggestServerName,
  type ToolAuth,
  type ToolDraft,
  type ToolTrust,
} from "../../lib/tools";
import { ToolAuthFields } from "./ToolAuthFields";
import { ToolClassifyList } from "./ToolClassifyList";

type Step = "connect" | "auth" | "classify";

export type ToolWizardPrefill = {
  name: string;
  url?: string;
  transport?: "streamable-http" | "sse" | "stdio";
  command?: string;
  args?: string[];
  env?: ToolEnvVar[];
  note: string;
  template: string;
  preferBearer?: boolean;
  tokenHint?: string;
};

export function ToolWizard({
  onClose,
  onSaved,
  prefill,
}: {
  onClose: () => void;
  onSaved?: () => void;
  prefill?: ToolWizardPrefill;
}) {
  const queryClient = useQueryClient();
  const create = useCreateToolServer();

  const [step, setStep] = useState<Step>("connect");
  const [name, setName] = useState(prefill?.name ?? "");
  const [mode, setMode] = useState<"url" | "local">(prefill?.transport === "stdio" ? "local" : "url");
  const [url, setUrl] = useState(prefill?.url ?? "");
  const [transport, setTransport] = useState<"streamable-http" | "sse" | "stdio">(
    prefill?.transport ?? "streamable-http",
  );
  const [command, setCommand] = useState(prefill?.command ?? "npx");
  const [args, setArgs] = useState((prefill?.args ?? []).join(" "));
  const [env, setEnv] = useState<ToolEnvVar[]>(prefill?.env ?? []);
  const [detected, setDetected] = useState<ToolAuth>("none");
  const [auth, setAuth] = useState<ToolAuth>(prefill?.preferBearer ? "bearer" : "none");
  const [token, setToken] = useState("");
  const [clientId, setClientId] = useState("");
  const [clientSecret, setClientSecret] = useState("");
  const [trust, setTrust] = useState<ToolTrust>("untrusted");
  const [note, setNote] = useState(prefill?.note ?? "");
  const [tools, setTools] = useState<ToolDraft[]>([]);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  function parsedArgs(): string[] {
    return args
      .split(/\s+/)
      .map((item) => item.trim())
      .filter(Boolean);
  }

  async function onProbe() {
    if (mode === "url" && !url.trim()) {
      setError("Enter the MCP server URL.");
      return;
    }
    if (mode === "local" && command !== "npx" && command !== "uvx") {
      setError("Command must be npx or uvx.");
      return;
    }
    const suggested =
      name.trim() || (mode === "local" ? command : suggestServerName(url.trim()));
    if (!name.trim() && suggested) {
      setName(suggested);
    }
    if (!isServerName(suggested) && !isServerName(name.trim())) {
      setError("Name must be a lowercase identifier.");
      return;
    }
    setBusy(true);
    setError("");
    try {
      const probed = await probeToolServer(
        mode === "local"
          ? { transport: "stdio", command, args: parsedArgs(), env }
          : {
              url: url.trim(),
              ...(prefill?.transport && prefill.transport !== "stdio"
                ? { transport: prefill.transport }
                : {}),
            },
      );
      setDetected(probed.auth);
      setAuth(prefill?.preferBearer ? "bearer" : probed.auth);
      setTransport(probed.transport);
      setTools(draftsFromProbe(probed.tools));
      if (probed.transport === "stdio") {
        setAuth("none");
        setStep("classify");
        return;
      }
      setStep("auth");
    } catch (err) {
      setError(requestError(err, "Could not probe the MCP server."));
    } finally {
      setBusy(false);
    }
  }

  async function connectOAuth(savedName: string) {
    const started = await startToolOAuth({ server: savedName });
    window.location.assign(started.authorization_url);
  }

  async function onAuthContinue() {
    setError("");
    if (auth === "bearer") {
      if (!token.trim()) {
        setError("Enter the bearer token.");
        return;
      }
      setBusy(true);
      try {
        const probed = await probeToolServer({
          url: url.trim(),
          token: token.trim(),
          transport,
        });
        setTools(draftsFromProbe(probed.tools));
        setStep("classify");
      } catch (err) {
        setError(requestError(err, "Could not probe the MCP server."));
      } finally {
        setBusy(false);
      }
      return;
    }
    if (auth === "none" && tools.length === 0) {
      setBusy(true);
      try {
        const probed = await probeToolServer({ url: url.trim(), transport });
        if (probed.tools.length === 0 && probed.auth !== "none") {
          setError("This server needs a bearer token or OAuth.");
          return;
        }
        setTools(draftsFromProbe(probed.tools));
      } catch (err) {
        setError(requestError(err, "Could not probe the MCP server."));
        return;
      } finally {
        setBusy(false);
      }
    }
    setStep("classify");
  }

  async function onSave() {
    setBusy(true);
    setError("");
    try {
      const savedName = name.trim();
      if (!isServerName(savedName)) {
        setError("Name must be a lowercase identifier.");
        return;
      }
      if (mode !== "local" && auth === "bearer" && !token.trim()) {
        setError("Enter the bearer token.");
        return;
      }
      await create.mutateAsync({
        data: {
          name: savedName,
          url: mode === "local" ? undefined : url.trim(),
          transport,
          ...(mode === "local" ? { command, args: parsedArgs(), env } : {}),
          auth: mode === "local" ? "none" : auth,
          trust,
          note: note.trim(),
          tools: classificationsFromDrafts(tools),
          ...(prefill?.template ? { template: prefill.template } : {}),
          ...(auth === "bearer" && token.trim() ? { token: token.trim() } : {}),
          ...(auth === "oauth" && clientId.trim() ? { client_id: clientId.trim() } : {}),
          ...(auth === "oauth" && clientSecret.trim() ? { client_secret: clientSecret.trim() } : {}),
        },
      });
      await queryClient.invalidateQueries({ queryKey: getListToolsQueryKey() });
      if (auth === "oauth") {
        try {
          await connectOAuth(savedName);
        } catch (oauthErr) {
          setError(requestError(oauthErr, "The server was saved, but OAuth could not start."));
        }
        return;
      }
      onSaved?.();
      onClose();
    } catch (err) {
      setError(requestError(err, "Could not save the tool server."));
    } finally {
      setBusy(false);
    }
  }

  return (
    <section className="mb-6 border border-[#d9d0c1] p-3">
      <h3 className="mb-2 text-[1.1rem]">Add a tool server</h3>
      {error ? (
        <Alert className="mb-4" color="failure" role="status">
          {error}
        </Alert>
      ) : null}

      {step === "connect" ? (
        <div className="grid gap-3.5">
          <div className="grid gap-1.5">
            <Label htmlFor="toolServerMode">Connection</Label>
            <Select
              id="toolServerMode"
              value={mode}
              onChange={(event) => setMode(event.target.value === "local" ? "local" : "url")}
            >
              <option value="url">Remote URL</option>
              <option value="local">Local command</option>
            </Select>
          </div>
          {mode === "url" ? (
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
          ) : (
            <>
              <div className="grid gap-1.5">
                <Label htmlFor="toolServerCommand">Command</Label>
                <Select
                  id="toolServerCommand"
                  value={command}
                  onChange={(event) => setCommand(event.target.value)}
                >
                  <option value="npx">npx</option>
                  <option value="uvx">uvx</option>
                </Select>
              </div>
              <div className="grid gap-1.5">
                <Label htmlFor="toolServerArgs">Arguments</Label>
                <TextInput
                  id="toolServerArgs"
                  value={args}
                  onChange={(event) => setArgs(event.target.value)}
                  autoComplete="off"
                />
              </div>
              {env.map((item, index) => (
                <div key={`${item.name}-${index}`} className="grid gap-1.5">
                  <Label htmlFor={`toolServerEnv-${index}`}>{item.name || "Environment"}</Label>
                  <TextInput
                    id={`toolServerEnv-${index}`}
                    type={item.secret ? "password" : "text"}
                    value={item.value ?? ""}
                    autoComplete="off"
                    onChange={(event) =>
                      setEnv((current) =>
                        current.map((row, rowIndex) =>
                          rowIndex === index ? { ...row, value: event.target.value } : row,
                        ),
                      )
                    }
                  />
                </div>
              ))}
            </>
          )}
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
          <p className="m-0">Detected auth: {authLabel(detected)}.</p>
          <ToolAuthFields
            idPrefix="toolServer"
            auth={auth}
            token={token}
            clientId={clientId}
            clientSecret={clientSecret}
            disabled={busy}
            onAuth={setAuth}
            onToken={setToken}
            onClientId={setClientId}
            onClientSecret={setClientSecret}
            tokenHint={prefill?.tokenHint}
          />
          <div className="flex flex-wrap gap-2.5">
            <Button type="button" onClick={() => void onAuthContinue()} disabled={busy}>
              {auth === "bearer" ? "Discover tools" : "Continue"}
            </Button>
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
          <p className="m-0">
            {name} · {mode === "local" ? `${command} ${args}`.trim() : url} · {authLabel(auth)}
          </p>
          {mode === "local" ? null : (
            <ToolAuthFields
              idPrefix="toolServerClassify"
              auth={auth}
              token={token}
              clientId={clientId}
              clientSecret={clientSecret}
              disabled={busy}
              onAuth={setAuth}
              onToken={setToken}
              onClientId={setClientId}
              onClientSecret={setClientSecret}
              tokenHint={prefill?.tokenHint}
            />
          )}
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
              {auth === "oauth" ? "Save and connect" : "Save"}
            </Button>
            <Button
              color="light"
              type="button"
              onClick={() => setStep(mode === "local" ? "connect" : "auth")}
            >
              Back
            </Button>
            <Button color="light" type="button" onClick={onClose}>
              Cancel
            </Button>
          </div>
        </div>
      ) : null}
    </section>
  );
}
