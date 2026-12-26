import { useQueryClient } from "@tanstack/react-query";
import { Alert, Button, Label, TextInput } from "flowbite-react";
import { useMemo, useState, type SubmitEvent } from "react";
import {
  getListRobotsQueryKey,
  useCreateRobot,
  useListRobotEndpoints,
  useListRobots,
  useRevokeRobot,
} from "../../api/generated";
import { requestError } from "../../api/errors";
import { ConfirmModal } from "../../components/ConfirmModal";
import { EndpointPicker } from "./EndpointPicker";

const defaultEndpoints = ["CreateCapture", "GetCapture"];

export function RobotSettings({
  enabled,
  onGoToTools,
}: {
  enabled: boolean;
  onGoToTools: () => void;
}) {
  const queryClient = useQueryClient();
  const robots = useListRobots({ query: { enabled } });
  const endpoints = useListRobotEndpoints({ query: { enabled } });
  const create = useCreateRobot();
  const revoke = useRevokeRobot();
  const [name, setName] = useState("");
  const [selected, setSelected] = useState<string[]>(defaultEndpoints);
  const [credential, setCredential] = useState("");
  const [createdName, setCreatedName] = useState("");
  const [error, setError] = useState("");
  const [revoking, setRevoking] = useState("");
  const [pendingRevoke, setPendingRevoke] = useState<{ id: string; name: string } | null>(null);
  const [showCreateForm, setShowCreateForm] = useState(false);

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
      setShowCreateForm(false);
      await queryClient.invalidateQueries({ queryKey: getListRobotsQueryKey() });
    } catch (err) {
      setError(requestError(err, "Could not create the robot."));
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
    return <p>Log in to manage robots.</p>;
  }

  return (
    <section>
      <p className="mb-4">
        Robot users are API keys with configurable permissions. 
        Use them to allow third-party services to control Donna. 
        If you&apos;re trying to allow Donna to connect to third-party MCPs, use the{" "}
        <button type="button" className="underline" onClick={onGoToTools}>
          Tools
        </button>{" "}
        tab instead.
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
      {showCreateForm ? (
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
          <div className="flex gap-2">
            <Button type="submit" disabled={create.isPending}>
              Create robot
            </Button>
            <Button
              color="light"
              type="button"
              disabled={create.isPending}
              onClick={() => setShowCreateForm(false)}
            >
              Cancel
            </Button>
          </div>
        </form>
      ) : (
        <nav className="mb-6">
          <Button type="button" onClick={() => setShowCreateForm(true)}>
            Create robot
          </Button>
        </nav>
      )}
      {robots.isLoading ? <p>Loading robots…</p> : null}
      {robots.data && robots.data.length === 0 ? <p>No robots yet.</p> : null}
      {robots.data?.map((robot) => (
        <article key={robot.id} className="mb-4 border border-[#d9d0c1] p-3">
          <h3 className="mb-1 text-[1.1rem]">{robot.name}</h3>
          <p className="mb-2">Created {new Date(robot.created_at).toLocaleString()}</p>
          <EndpointPicker
            readOnly
            legend="Operations"
            grantable={grantable}
            selected={robot.endpoints}
          />
          <div className="mt-3">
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
      ))}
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
