import { useSearch } from "@tanstack/react-router";
import { TabItem, Tabs, type TabsRef } from "flowbite-react";
import { useEffect, useRef, useState } from "react";
import { HiOutlineCheck, HiOutlineXMark } from "react-icons/hi2";
import { testConnection } from "../../api/connection";
import { useAuth } from "../../components/useAuth";
import { Page } from "../../components/Page";
import { InferenceSettings } from "./InferenceSettings";
import { RobotSettings } from "./RobotSettings";
import { ToolSettings } from "./ToolSettings";

type ConnectionState =
  | { phase: "testing" }
  | { phase: "done"; ok: boolean };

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

const toolsTabIndex = 2;

export function Settings() {
  const auth = useAuth();
  const search = useSearch({ from: "/settings" });
  const tabsRef = useRef<TabsRef>(null);
  const [connection, setConnection] = useState<ConnectionState>({ phase: "testing" });

  useEffect(() => {
    let cancelled = false;

    async function run() {
      setConnection({ phase: "testing" });
      try {
        const result = await testConnection();
        if (!cancelled) {
          setConnection({ phase: "done", ok: result.ok });
        }
      } catch {
        if (!cancelled) {
          setConnection({ phase: "done", ok: false });
        }
      }
    }

    void run();

    return () => {
      cancelled = true;
    };
  }, [auth.loggedIn]);

  return (
    <Page>
      <main className="max-w-2xl">
        <h1 className="mb-4 text-[1.6rem]">Settings</h1>
        <BackendConnectionStatus state={connection} />
        <Tabs
          ref={tabsRef}
          variant="underline"
          clearTheme={{
            tablist: {
              tabitem: {
                base: true,
                variant: { underline: { base: true, active: { on: true, off: true } } },
              },
            },
          }}
        >
          <TabItem title="Inference">
            <InferenceSettings enabled={auth.loggedIn} />
          </TabItem>
          <TabItem title="Robots">
            <RobotSettings
              enabled={auth.loggedIn}
              onGoToTools={() => tabsRef.current?.setActiveTab(toolsTabIndex)}
            />
          </TabItem>
          <TabItem active={search.oauth !== undefined} title="Tools">
            <ToolSettings enabled={auth.loggedIn} oauth={search.oauth} />
          </TabItem>
        </Tabs>
      </main>
    </Page>
  );
}