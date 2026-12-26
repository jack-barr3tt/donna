import { useQueryClient } from "@tanstack/react-query";
import { Alert, Button, Label, TextInput } from "flowbite-react";
import { useMemo, useState, type SubmitEvent } from "react";
import {
  getListRobotsQueryKey,
  useCreateRobot,
  useListRobotEndpoints,
  useListRobots,
  useRevokeRobot,
  useUpdateRobot,
} from "../../api/generated";
import { requestError } from "../../api/errors";
import { ConfirmModal } from "../../components/ConfirmModal";
import { EndpointPicker } from "./EndpointPicker";

const defaultEndpoints = ["CreateCapture", "GetCapture"];

export function RobotSettings({ enabled }: { enabled: boolean }) {
  const queryClient = useQueryClient();
  const robots = useListRobots({ query: { enabled } });
  const endpoints = useListRobotEndpoints({ query: { enabled } });
  const create = useCreateRobot();
  const update = useUpdateRobot();
  const revoke = useRevokeRobot();
  const [name, setName] = useState("");
  const [selected, setSelected] = useState<string[]>(defaultEndpoints);
  const [credential, setCredential] = useState("");
  const [createdName, setCreatedName] = useState("");
  const [error, setError] = useState("");
  const [revoking, setRevoking] = useState("");
  const [pendingRevoke, setPendingRevoke] = useState<{ id: string; name: string } | null>(null);
  const [saving, setSaving] = useState("");
  const [drafts, setDrafts] = useState<Record<string, string[]>>({});

  const grantable = useMemo(() => endpoints.data ?? [], [endpoints.data]);
  const grantableIds = useMemo(() => new Set(grantable.map((item) => item.id)), [grantable]);

  function toggle(list: string[], id: string, checked: boolean) {
    if (checked) {
      return list.includes(id) ? list : [...list, id];
    }
    return list.filter((item) => item !== id);
  }

  async function onCreate(event: SubmitEvent) {
    event.preventDefault();
    setError("");
    try {
      const created = await create.mutateAsync({ data: { name, endpoints: selected } });
      setCredential(created.credential);
      setCreatedName(created.name);
      setName("");
      setSelected(defaultEndpoints.filter((id) => grantableIds.has(id)));
      await queryClient.invalidateQueries({ queryKey: getListRobotsQueryKey() });
    } catch (err) {
      setError(requestError(err, "Could not create the robot."));
    }
  }

  async function onSave(id: string) {
    setSaving(id);
    setError("");
    try {
      await update.mutateAsync({ id, data: { endpoints: drafts[id] ?? [] } });
      setDrafts((current) => {
        const next = { ...current };
        delete next[id];
        return next;
      });
      await queryClient.invalidateQueries({ queryKey: getListRobotsQueryKey() });
    } catch (err) {
      setError(requestError(err, "Could not update the robot."));
    } finally {
      setSaving("");
    }
  }

  async function onRevoke() {
    if (!pendingRevoke) {
      return;
    }
    const { id, name: robotName } = pendingRevoke;
    setRevoking(id);
    setError("");
    try {
      await revoke.mutateAsync({ id });
      if (createdName === robotName) {
        setCredential("");
        setCreatedName("");
      }
      await queryClient.invalidateQueries({ queryKey: getListRobotsQueryKey() });
      setPendingRevoke(null);
    } catch (err) {
      setError(requestError(err, "Could not revoke the robot."));
    } finally {
      setRevoking("");
    }
  }

  if (!enabled) {
    return (
      <section className="mt-10">
        <h2 className="mb-2 text-[1.25rem]">Robots</h2>
        <p>Log in to manage robots.</p>
      </section>
    );
  }

  return (
    <section className="mt-10">
      <h2 className="mb-2 text-[1.25rem]">Robots</h2>
      <p className="mb-4">
        A robot exchanges its credential for a short-lived token and can call only the operations you
        allow. Capture trust comes from the request body and defaults to untrusted.
      </p>
      {robots.isError ? (
        <Alert className="mb-4" color="failure" role="status">
          {requestError(robots.error, "Could not load robots.")}
        </Alert>
      ) : null}
      {endpoints.isError ? (
        <Alert className="mb-4" color="failure" role="status">
          {requestError(endpoints.error, "Could not load operations.")}
        </Alert>
      ) : null}
      {error ? (
        <Alert className="mb-4" color="failure" role="status">
          {error}
        </Alert>
      ) : null}
      {credential ? (
        <Alert className="mb-4" color="warning" role="status">
          Copy the credential for {createdName} now. It is shown once. Exchange it at POST
          /robots/token.
          <pre className="mt-2 overflow-x-auto whitespace-pre-wrap break-all">{credential}</pre>
        </Alert>
      ) : null}
      <form className="mb-6 grid gap-3" onSubmit={(event) => void onCreate(event)}>
        <div>
          <Label htmlFor="robot-name">Name</Label>
          <TextInput
            id="robot-name"
            value={name}
            onChange={(event) => setName(event.target.value)}
            required
          />
        </div>
        <EndpointPicker
          legend="Operations"
          grantable={grantable}
          selected={selected}
          onToggle={(id, checked) => setSelected((current) => toggle(current, id, checked))}
        />
        <div>
          <Button type="submit" disabled={create.isPending}>
            Create robot
          </Button>
        </div>
      </form>
      {robots.isLoading ? <p>Loading robots…</p> : null}
      {robots.data && robots.data.length === 0 ? <p>No robots yet.</p> : null}
      {robots.data?.map((robot) => {
        const current = drafts[robot.id] ?? robot.endpoints;
        const dirty = drafts[robot.id] !== undefined;
        return (
          <article key={robot.id} className="mb-4 border border-[#d9d0c1] p-3">
            <h3 className="mb-1 text-[1.1rem]">{robot.name}</h3>
            <p className="mb-2">Created {new Date(robot.created_at).toLocaleString()}</p>
            <EndpointPicker
              legend={`${robot.name} operations`}
              grantable={grantable}
              selected={current}
              onToggle={(id, checked) =>
                setDrafts((existing) => ({
                  ...existing,
                  [robot.id]: toggle(existing[robot.id] ?? robot.endpoints, id, checked),
                }))
              }
            />
            <div className="mt-3 flex gap-2">
              <Button
                type="button"
                disabled={!dirty || saving === robot.id}
                onClick={() => void onSave(robot.id)}
              >
                Save operations
              </Button>
              <Button
                color="light"
                type="button"
                disabled={revoking === robot.id}
                onClick={() => setPendingRevoke({ id: robot.id, name: robot.name })}
              >
                Revoke
              </Button>
            </div>
          </article>
        );
      })}
      <ConfirmModal
        show={pendingRevoke !== null}
        title="Revoke robot"
        message={
          pendingRevoke
            ? `Revoke ${pendingRevoke.name}? It will not be able to call the API.`
            : ""
        }
        confirmLabel="Revoke"
        busy={revoking !== ""}
        onConfirm={() => void onRevoke()}
        onClose={() => {
          if (revoking === "") {
            setPendingRevoke(null);
          }
        }}
      />
    </section>
  );
}
