import { useSearch } from "@tanstack/react-router";
import { Alert, Button } from "flowbite-react";
import { useState } from "react";
import { testConnection } from "../../api/connection";
import { useAuth } from "../../components/useAuth";
import { Page } from "../../components/Page";
import { InferenceSettings } from "./InferenceSettings";
import { RobotSettings } from "./RobotSettings";
import { ToolSettings } from "./ToolSettings";

export function Settings() {
  const auth = useAuth();
  const search = useSearch({ from: "/settings" });
  const [status, setStatus] = useState("");
  const [ok, setOk] = useState(false);
  const [busy, setBusy] = useState(false);

  async function onTest() {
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
      <main className="max-w-2xl">
        <h1 className="mb-2 text-[1.6rem]">Settings</h1>
        <p className="mb-4">
          The browser talks to this origin. In development, Vite proxies API
          calls to the local backend.
        </p>
        <Button color="light" type="button" onClick={() => void onTest()} disabled={busy}>
          Test connection
        </Button>
        {status ? (
          <Alert className="mt-4" color={ok ? "success" : "failure"} role="status">
            {status}
          </Alert>
        ) : null}
        <InferenceSettings enabled={auth.loggedIn} />
        <RobotSettings enabled={auth.loggedIn} />
        <ToolSettings enabled={auth.loggedIn} oauth={search.oauth} />
      </main>
    </Page>
  );
}
