import { Alert, Button, Label, TextInput } from "flowbite-react";
import { useState, type SubmitEvent } from "react";
import { requestError } from "../../api/errors";
import { useAuth } from "../../components/useAuth";

export function Login() {
  const auth = useAuth();
  const [password, setPassword] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  async function onSubmit(event: SubmitEvent) {
    event.preventDefault();
    setBusy(true);
    setError("");
    try {
      await auth.logIn(password);
    } catch (err) {
      setError(requestError(err, "Could not log in."));
    } finally {
      setBusy(false);
    }
  }

  return (
    <main className="mx-auto flex min-h-svh max-w-xl flex-col justify-center px-5 py-10">
      <h1 className="mb-2 text-[1.6rem]">Log in</h1>
      <p className="mb-4">Enter the account password.</p>
      <form className="grid gap-3.5" onSubmit={(event) => void onSubmit(event)}>
        <div className="grid gap-1.5">
          <Label htmlFor="password">Password</Label>
          <TextInput
            id="password"
            type="password"
            value={password}
            onChange={(event) => setPassword(event.target.value)}
            autoComplete="current-password"
          />
        </div>
        <div>
          <Button type="submit" disabled={busy || !password}>
            Log in
          </Button>
        </div>
      </form>
      {error || auth.error ? (
        <Alert className="mt-4" color="failure" role="status">
          {error || auth.error}
        </Alert>
      ) : null}
    </main>
  );
}
