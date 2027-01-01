import { Outlet, useNavigate, useRouterState } from "@tanstack/react-router";
import { Button, TabItem, Tabs } from "flowbite-react";
import { HiOutlineCheck, HiOutlineXMark } from "react-icons/hi2";
import { useGetHealth, useSyncPull } from "../../api/generated";
import { useAuth } from "../../components/useAuth";
import { Page } from "../../components/Page";

type ConnectionState =
  | { phase: "testing" }
  | { phase: "done"; ok: boolean };

const connectionStaleMs = 15_000;

const tabs = [
  { to: "/settings/tools", label: "Tools" },
  { to: "/settings/registry", label: "Registry" },
  { to: "/settings/usage", label: "Usage" },
  { to: "/settings/memory", label: "Memory" },
  { to: "/settings/followups", label: "Follow-ups" },
  { to: "/settings/robots", label: "Robots" },
  { to: "/settings/inference", label: "Inference" },
] as const;

function tabActive(pathname: string, to: string): boolean {
  return pathname === to || pathname.startsWith(`${to}/`);
}

function BackendConnectionStatus({ state }: { state: ConnectionState }) {
  if (state.phase === "testing") {
    return (
      <p className="mb-6 text-[#5c5348]" role="status">
        Checking backend connection…
      </p>
    );
  }

  const Icon = state.ok ? HiOutlineCheck : HiOutlineXMark;
  const label = state.ok ? "Backend connection succeeded" : "Backend connection failed";

  return (
    <p className="mb-6 flex items-center gap-2" role="status">
      <Icon
        className={`h-5 w-5 shrink-0 ${state.ok ? "text-[#1c1915]" : "text-[#8b3a3a]"}`}
        aria-hidden
      />
      <span>{label}</span>
    </p>
  );
}

export function Settings() {
  const auth = useAuth();
  const navigate = useNavigate();
  const pathname = useRouterState({ select: (state) => state.location.pathname });
  const health = useGetHealth({ query: { staleTime: connectionStaleMs } });
  const pull = useSyncPull(
    { since: 0, limit: 1 },
    { query: { enabled: auth.loggedIn, staleTime: connectionStaleMs } },
  );
  const connection: ConnectionState =
    health.isPending || pull.isPending
      ? { phase: "testing" }
      : { phase: "done", ok: health.isSuccess && pull.isSuccess };

  return (
    <Page>
      <main>
        <div className="mb-4 flex items-center justify-between gap-4">
          <h1 className="text-[1.6rem]">Manage</h1>
          <Button color="light" type="button" onClick={() => void auth.logOut()}>
            Log out
          </Button>
        </div>
        <BackendConnectionStatus state={connection} />
        <Tabs
          key={pathname}
          variant="underline"
          onActiveTabChange={(index) => {
            const tab = tabs[index];
            if (tab && !tabActive(pathname, tab.to)) {
              void navigate({ to: tab.to });
            }
          }}
          clearTheme={{
            tablist: {
              tabitem: {
                base: true,
                variant: { underline: { base: true, active: { on: true, off: true } } },
              },
            },
          }}
        >
          {tabs.map((tab) => (
            <TabItem key={tab.to} title={tab.label} active={tabActive(pathname, tab.to)}>
              {tabActive(pathname, tab.to) ? <Outlet /> : null}
            </TabItem>
          ))}
        </Tabs>
      </main>
    </Page>
  );
}
