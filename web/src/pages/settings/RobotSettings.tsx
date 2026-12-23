import { useQueryClient } from "@tanstack/react-query";
import { Alert, Button, Label, TextInput } from "flowbite-react";
import { useState, type SubmitEvent } from "react";
import { getListRobotsQueryKey, useCreateRobot, useListRobots, useRevokeRobot } from "../../api/generated";
import { requestError } from "../../api/errors";

export function RobotSettings({ enabled }: { enabled: boolean }) {
  const queryClient = useQueryClient();
  const robots = useListRobots({ query: { enabled } });
  const create = useCreateRobot();
  const revoke = useRevokeRobot();
  const [name, setName] = useState("");
  const [credential, setCredential] = useState("");
  const [createdName, setCreatedName] = useState("");
  const [error, setError] = useState("");
  const [revoking, setRevoking] = useState("");

  async function onCreate(event: SubmitEvent) {
    event.preventDefault();
    setError("");
    try {
      const created = await create.mutateAsync({ data: { name } });
      setCredential(created.credential);
      setCreatedName(created.name);
      setName("");
      await queryClient.invalidateQueries({ queryKey: getListRobotsQueryKey() });
    } catch (err) {
      setError(requestError(err, "Could not create the robot."));
    }
  }

  async function onRevoke(id: string, robotName: string) {
    if (!window.confirm(`Revoke ${robotName}? It will not be able to create captures.`)) {
      return;
    }
    setRevoking(id);
    setError("");
    try {
      await revoke.mutateAsync({ id });
      if (createdName === robotName) {
        setCredential("");
        setCreatedName("");
      }
      await queryClient.invalidateQueries({ queryKey: getListRobotsQueryKey() });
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
        A robot exchanges its credential for a short-lived token and can only create captures. Those
        captures are untrusted, so every action needs your approval.
      </p>
      {robots.isError ? (
        <Alert className="mb-4" color="failure" role="status">
          {requestError(robots.error, "Could not load robots.")}
        </Alert>
      ) : null}
      {error ? (
        <Alert className="mb-4" color="failure" role="status">
          {error}
        </Alert>
      ) : null}
      {credential ? (
        <Alert className="mb-4" color="warning" role="status">
          Copy the credential for {createdName} now. It is shown once.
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
        <div>
          <Button type="submit" disabled={create.isPending}>
            Create robot
          </Button>
        </div>
      </form>
      {robots.isLoading ? <p>Loading robots…</p> : null}
      {robots.data && robots.data.length === 0 ? <p>No robots yet.</p> : null}
      {robots.data?.map((robot) => (
        <article key={robot.id} className="mb-4 border border-[#d9d0c1] p-3">
          <h3 className="mb-1 text-[1.1rem]">{robot.name}</h3>
          <p className="mb-2">Created {new Date(robot.created_at).toLocaleString()}</p>
          <Button
            color="light"
            type="button"
            disabled={revoking === robot.id}
            onClick={() => void onRevoke(robot.id, robot.name)}
          >
            Revoke
          </Button>
        </article>
      ))}
    </section>
  );
}
