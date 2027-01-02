import { Outlet, useNavigate, useRouterState } from "@tanstack/react-router";
import { TabItem, Tabs } from "flowbite-react";

const tabs = [
  { to: "/settings/usage", label: "Tokens" },
  { to: "/settings/usage/tools", label: "Tools" },
] as const;

function tabActive(pathname: string, to: string): boolean {
  if (to === "/settings/usage") {
    return pathname === to;
  }

  return pathname === to || pathname.startsWith(`${to}/`);
}

export function SettingsUsage() {
  const navigate = useNavigate();
  const pathname = useRouterState({ select: (state) => state.location.pathname });

  return (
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
  );
}
