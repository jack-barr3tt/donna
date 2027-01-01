import { Alert, Button, Label, Select, TextInput } from "flowbite-react";
import { useState } from "react";
import type { RegistryLocal, RegistryServer, ToolEnvVar } from "../../api/generated";

export function RegistryLocalForm({
  server,
  local,
  onCancel,
  onReady,
}: {
  server: RegistryServer;
  local: RegistryLocal;
  onCancel: () => void;
  onReady: (input: { command: string; args: string[]; env: ToolEnvVar[] }) => void;
}) {
  const [command, setCommand] = useState(local.command);
  const [args, setArgs] = useState(local.args.join(" "));
  const [values, setValues] = useState<Record<string, string>>(() => {
    const initial: Record<string, string> = {};
    for (const item of local.env) {
      initial[item.name] = "";
    }
    return initial;
  });
  const [error, setError] = useState("");

  function onContinue() {
    if (command !== "npx" && command !== "uvx") {
      setError("Command must be npx or uvx.");
      return;
    }
    for (const item of local.env) {
      if (item.required && !(values[item.name] ?? "").trim()) {
        setError(`Enter ${item.name}.`);
        return;
      }
    }
    onReady({
      command,
      args: args
        .split(/\s+/)
        .map((item) => item.trim())
        .filter(Boolean),
      env: local.env.map((item) => ({
        name: item.name,
        value: values[item.name] ?? "",
        secret: item.secret,
      })),
    });
  }

  return (
    <section className="mb-6 border border-[#d9d0c1] p-3">
      <h3 className="mb-2 text-[1.1rem]">{server.title?.trim() || server.name}</h3>
      {error ? (
        <Alert className="mb-4" color="failure" role="status">
          {error}
        </Alert>
      ) : null}
      <div className="grid gap-3.5">
        <div className="grid gap-1.5">
          <Label htmlFor="registryLocalCommand">Command</Label>
          <Select
            id="registryLocalCommand"
            value={command}
            onChange={(event) => setCommand(event.target.value)}
          >
            <option value="npx">npx</option>
            <option value="uvx">uvx</option>
          </Select>
        </div>
        <div className="grid gap-1.5">
          <Label htmlFor="registryLocalArgs">Arguments</Label>
          <TextInput
            id="registryLocalArgs"
            value={args}
            autoComplete="off"
            onChange={(event) => setArgs(event.target.value)}
          />
        </div>
        {local.env.map((item) => (
          <div key={item.name} className="grid gap-1.5">
            <Label htmlFor={`registryEnv-${item.name}`}>{item.name}</Label>
            <TextInput
              id={`registryEnv-${item.name}`}
              type={item.secret ? "password" : "text"}
              value={values[item.name] ?? ""}
              placeholder={item.placeholder}
              autoComplete="off"
              onChange={(event) =>
                setValues((current) => ({ ...current, [item.name]: event.target.value }))
              }
            />
          </div>
        ))}
        <div className="flex flex-wrap gap-2.5">
          <Button type="button" onClick={onContinue}>
            Continue
          </Button>
          <Button color="light" type="button" onClick={onCancel}>
            Back
          </Button>
        </div>
      </div>
    </section>
  );
}
