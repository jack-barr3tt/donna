import { Alert, Button, Label, Select, TextInput } from "flowbite-react";
import { useState } from "react";
import type { RegistryRemote, RegistryServer } from "../../api/generated";
import { fillRemoteURL, remoteURLReady } from "../../lib/tools";

export function RegistryRemoteForm({
  server,
  remote,
  onCancel,
  onReady,
}: {
  server: RegistryServer;
  remote: RegistryRemote;
  onCancel: () => void;
  onReady: (url: string) => void;
}) {
  const [values, setValues] = useState<Record<string, string>>(() => {
    const initial: Record<string, string> = {};
    for (const variable of remote.variables) {
      initial[variable.name] = variable.default ?? "";
    }
    return initial;
  });
  const [error, setError] = useState("");

  function onContinue() {
    for (const variable of remote.variables) {
      if (variable.required && !(values[variable.name] ?? "").trim()) {
        setError(`Enter ${variable.name}.`);
        return;
      }
    }
    const url = fillRemoteURL(remote.url, values).trim();
    if (!remoteURLReady(url)) {
      setError("Fill every URL variable.");
      return;
    }
    onReady(url);
  }

  return (
    <section className="mb-6 border border-[#d9d0c1] p-3">
      <h3 className="mb-2 text-[1.1rem]">{server.title?.trim() || server.name}</h3>
      <p className="mb-3">{remote.url}</p>
      {error ? (
        <Alert className="mb-4" color="failure" role="status">
          {error}
        </Alert>
      ) : null}
      <div className="grid gap-3.5">
        {remote.variables.map((variable) => (
          <div key={variable.name} className="grid gap-1.5">
            <Label htmlFor={`registryVar-${variable.name}`}>{variable.name}</Label>
            {variable.description ? <p className="m-0 text-[#5c5348]">{variable.description}</p> : null}
            {variable.choices && variable.choices.length > 0 ? (
              <Select
                id={`registryVar-${variable.name}`}
                value={values[variable.name] ?? ""}
                onChange={(event) =>
                  setValues((current) => ({ ...current, [variable.name]: event.target.value }))
                }
              >
                <option value="">Choose…</option>
                {variable.choices.map((choice) => (
                  <option key={choice} value={choice}>
                    {choice}
                  </option>
                ))}
              </Select>
            ) : (
              <TextInput
                id={`registryVar-${variable.name}`}
                type={variable.secret ? "password" : "text"}
                value={values[variable.name] ?? ""}
                placeholder={variable.placeholder}
                autoComplete="off"
                onChange={(event) =>
                  setValues((current) => ({ ...current, [variable.name]: event.target.value }))
                }
              />
            )}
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
