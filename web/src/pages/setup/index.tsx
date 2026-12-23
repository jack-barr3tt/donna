import { Alert, Button, Label, TextInput } from "flowbite-react";
import { useState, type SubmitEvent } from "react";
import { requestError } from "../../api/errors";
import { useAuth } from "../../components/useAuth";

export function Setup() {
  const auth = useAuth();
  const [password, setPassword] = useState("");
  const [confirm, setConfirm] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  async function onSubmit(event: SubmitEvent) {
    event.preventDefault();
    if (password !== confirm) {
      setError("The passwords do not match.");
      return;
    }
    setBusy(true);
    setError("");
    try {
      await auth.setUp(password);
    } catch (err) {
      setError(requestError(err, "Could not create the account."));
    } finally {
      setBusy(false);
    }
  }

  return (
    <main className="mx-auto flex min-h-svh max-w-xl flex-col justify-center px-5 py-10">
      <h1 className="mb-2 text-[1.6rem]">Create the account</h1>
      <p className="mb-4">This is the first visit. Choose a password of at least 8 characters.</p>
      <form className="grid gap-3.5" onSubmit={(event) => void onSubmit(event)}>
        <div className="grid gap-1.5">
          <Label htmlFor="password">Password</Label>
          <TextInput
            id="password"
            type="password"
            value={password}
            onChange={(event) => setPassword(event.target.value)}
            autoComplete="new-password"
          />
        </div>
        <div className="grid gap-1.5">
          <Label htmlFor="confirm">Confirm password</Label>
          <TextInput
            id="confirm"
            type="password"
            value={confirm}
            onChange={(event) => setConfirm(event.target.value)}
            autoComplete="new-password"
          />
        </div>
        <div>
          <Button type="submit" disabled={busy || !password}>
            Create account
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
