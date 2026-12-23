import { useQueryClient } from "@tanstack/react-query";
import { Alert } from "flowbite-react";
import { useState } from "react";
import { useListPlans, useSyncPush } from "../../api/generated";
import { requestError } from "../../api/errors";
import { Page } from "../../components/Page";
import { proposedCalls, rejectionMessage } from "../../lib/approvals";
import { loadSettings } from "../../lib/settings";
import { AwaitingPlanCard } from "./AwaitingPlanCard";

export function Approvals() {
  const hasKey = Boolean(loadSettings().apiKey);
  const queryClient = useQueryClient();
  const push = useSyncPush();
  const plansQuery = useListPlans({
    query: {
      enabled: hasKey,
      refetchInterval: 5000,
      refetchOnWindowFocus: true,
    },
  });
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const plans = plansQuery.data ?? [];

  async function pushOps(ops: { type: "call.approve" | "call.reject"; payload: { id: string; reason?: string } }[]) {
    setBusy(true);
    setError("");
    try {
      const response = await push.mutateAsync({
        data: {
          ops: ops.map((op) => ({
            op_id: crypto.randomUUID(),
            type: op.type,
            client_time: new Date().toISOString(),
            payload: op.payload,
          })),
        },
      });
      const rejected = response.results.find((result) => result.status === "rejected");
      if (rejected) {
        throw new Error(rejectionMessage(rejected.reason));
      }
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: ["/plans"] }),
        queryClient.invalidateQueries({ queryKey: ["/captures"] }),
        plansQuery.refetch(),
      ]);
    } catch (err) {
      setError(requestError(err, "Could not save the decision."));
    } finally {
      setBusy(false);
    }
  }

  return (
    <Page>
      <main className="max-w-xl">
        <h1 className="mb-2 text-[1.6rem]">Approvals</h1>
        {!hasKey ? (
          <Alert color="failure" role="status">
            Save a device API key on Settings first.
          </Alert>
        ) : null}
        {plansQuery.isPending ? <p>Loading…</p> : null}
        {plansQuery.isError ? (
          <Alert color="failure" role="status">
            {requestError(plansQuery.error, "Could not load approvals.")}
          </Alert>
        ) : null}
        {hasKey && plansQuery.isSuccess && plans.length === 0 ? <p>No plans need a decision.</p> : null}
        <ul className="m-0 grid list-none gap-4 p-0">
          {plans.map((plan) => (
            <li key={plan.id}>
              <AwaitingPlanCard
                plan={plan}
                busy={busy}
                onApprove={(callId) => void pushOps([{ type: "call.approve", payload: { id: callId } }])}
                onReject={(callId, reason) =>
                  void pushOps([{ type: "call.reject", payload: { id: callId, reason: reason || undefined } }])
                }
                onApproveAll={() =>
                  void pushOps(
                    proposedCalls(plan.calls).map((call) => ({
                      type: "call.approve" as const,
                      payload: { id: call.id },
                    })),
                  )
                }
              />
            </li>
          ))}
        </ul>
        {error ? (
          <Alert className="mt-4" color="failure" role="status">
            {error}
          </Alert>
        ) : null}
      </main>
    </Page>
  );
}
