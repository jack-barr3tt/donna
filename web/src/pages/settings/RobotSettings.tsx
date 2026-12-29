import { useQueryClient } from "@tanstack/react-query";
import { Alert, Button, ClipboardWithIconText, Label, Select, TextInput } from "flowbite-react";
import { useMemo, useState, type SubmitEvent } from "react";
import {
  CreateRobotRequestExpiry,
  getListRobotsQueryKey,
  useCreateRobot,
  useListRobotEndpoints,
  useListRobots,
  useRevokeRobot,
} from "../../api/generated";
import { requestError } from "../../api/errors";
import { ConfirmModal } from "../../components/ConfirmModal";
import { EndpointPicker } from "./EndpointPicker";

const expiryOptions: { value: CreateRobotRequestExpiry; label: string }[] = [
  { value: CreateRobotRequestExpiry["7d"], label: "7 days" },
  { value: CreateRobotRequestExpiry["30d"], label: "30 days" },
  { value: CreateRobotRequestExpiry["90d"], label: "90 days" },
  { value: CreateRobotRequestExpiry["6m"], label: "6 months" },
  { value: CreateRobotRequestExpiry.never, label: "No expiry" },
];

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
  const [expiry, setExpiry] = useState<CreateRobotRequestExpiry>(CreateRobotRequestExpiry["30d"]);
  const [selected, setSelected] = useState<string[]>([]);
  const [token, setToken] = useState("");
  const [createdName, setCreatedName] = useState("");
  const [error, setError] = useState("");
  const [revoking, setRevoking] = useState("");
  const [pendingRevoke, setPendingRevoke] = useState<{ id: string; name: string } | null>(null);
  const [showCreateForm, setShowCreateForm] = useState(false);

  const grantable = useMemo(() => endpoints.data ?? [], [endpoints.data]);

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
      const created = await create.mutateAsync({ data: { name, endpoints: selected, expiry } });
      setToken(created.token);
      setCreatedName(created.name);
      setName("");
      setExpiry(CreateRobotRequestExpiry["30d"]);
      setSelected([]);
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
        setToken("");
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
      {token ? (
        <div className="mb-4 grid gap-1.5" role="status">
          <p className="m-0">
            Copy the token for {createdName} now. It is shown once. Send it as Authorization:
            Bearer.
          </p>
          <p className="m-0 flex flex-wrap items-center gap-2">
            <code className="min-w-0 break-all">{token}</code>
            <ClipboardWithIconText
              type="button"
              valueToCopy={token}
              aria-label="Copy robot token"
            />
          </p>
        </div>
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
          <div>
            <Label htmlFor="robot-expiry">Expiry</Label>
            <Select
              id="robot-expiry"
              value={expiry}
              onChange={(event) => setExpiry(event.target.value as CreateRobotRequestExpiry)}
            >
              {expiryOptions.map((option) => (
                <option key={option.value} value={option.value}>
                  {option.label}
                </option>
              ))}
            </Select>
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
          <p className="mb-2">
            {robot.expires_at
              ? `Expires ${new Date(robot.expires_at).toLocaleString()}`
              : "No expiry"}
          </p>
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
