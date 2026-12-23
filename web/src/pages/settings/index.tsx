import { Alert, Button, Label, TextInput } from "flowbite-react";
import { useState, type SubmitEvent } from "react";
import { testConnection } from "../../api/connection";
import { Page } from "../../components/Page";
import { loadSettings, saveSettings } from "../../lib/settings";
import { InferenceSettings } from "./InferenceSettings";
import { ToolSettings } from "./ToolSettings";

export function Settings() {
  const initial = loadSettings();
  const [serverUrl, setServerUrl] = useState(initial.serverUrl);
  const [apiKey, setApiKey] = useState(initial.apiKey);
  const [status, setStatus] = useState("");
  const [ok, setOk] = useState(false);
  const [busy, setBusy] = useState(false);

  function onSave(event: SubmitEvent) {
    event.preventDefault();
    saveSettings({ serverUrl, apiKey });
    setOk(true);
    setStatus("Saved.");
  }

  async function onTest() {
    saveSettings({ serverUrl, apiKey });
    setBusy(true);
    setStatus("Testing…");
    try {
      const result = await testConnection();
      setOk(result.ok);
      setStatus(result.message);
    } catch (err) {
      setOk(false);
      setStatus(err instanceof Error ? err.message : "Connection failed.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <Page>
      <main className="max-w-xl">
        <h1 className="mb-2 text-[1.6rem]">Settings</h1>
        <p className="mb-4">
          Create a device key with <code>donna apikey create --name web</code>.
          Leave the server URL blank to use this origin. In development, Vite
          proxies API calls to the local backend.
        </p>
        <form className="grid gap-3.5" onSubmit={onSave}>
          <div className="grid gap-1.5">
            <Label htmlFor="serverUrl">Server URL</Label>
            <TextInput
              id="serverUrl"
              type="url"
              placeholder="Same origin"
              value={serverUrl}
              onChange={(event) => setServerUrl(event.target.value)}
              autoComplete="off"
            />
          </div>
          <div className="grid gap-1.5">
            <Label htmlFor="apiKey">API key</Label>
            <TextInput
              id="apiKey"
              type="password"
              value={apiKey}
              onChange={(event) => setApiKey(event.target.value)}
              autoComplete="off"
            />
          </div>
          <div className="flex flex-wrap gap-2.5">
            <Button type="submit">Save</Button>
            <Button color="light" type="button" onClick={() => void onTest()} disabled={busy}>
              Test connection
            </Button>
          </div>
        </form>
        {status ? (
          <Alert className="mt-4" color={ok ? "success" : "failure"} role="status">
            {status}
          </Alert>
        ) : null}
        <InferenceSettings enabled={Boolean(apiKey.trim())} />
        <ToolSettings enabled={Boolean(apiKey.trim())} />
      </main>
    </Page>
  );
}
