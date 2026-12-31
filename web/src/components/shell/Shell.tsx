import { Link, useMatchRoute } from "@tanstack/react-router";
import { Button, Navbar, NavbarBrand, NavbarLink } from "flowbite-react";
import type { ReactNode } from "react";
import { useAppViewport } from "../../lib/appViewport";
import { useInstalledWebApp } from "../../lib/installedWebApp";
import { ScratchpadFlush } from "../ScratchpadFlush";
import { useAuth } from "../useAuth";
import { ReviewNavLabel } from "./ReviewNavLabel";

const links = [
  { to: "/scratchpad", label: "Scratchpad" },
  { to: "/chat", label: "Chat" },
  { to: "/review", label: <ReviewNavLabel /> },
  { to: "/followups", label: "Follow-ups" },
  { to: "/memory", label: "Memory" },
  { to: "/history", label: "History" },
  { to: "/settings", label: "Settings" },
] as const;

function routerLink(to: (typeof links)[number]["to"]) {
  // Flowbite types NavbarLink as an anchor; TanStack Router's Link uses `to`.
  return { as: Link, to } as unknown as { href: string };
}

export default function Shell({ children }: { children: ReactNode }) {
  const matchRoute = useMatchRoute();
  const auth = useAuth();
  const installedWebApp = useInstalledWebApp();
  useAppViewport();

  return (
    <div
      className="fixed inset-x-0 flex flex-col overflow-hidden"
      style={{
        top: "var(--app-offset-top, 0px)",
        height: "var(--app-height, 100dvh)",
      }}
    >
      <ScratchpadFlush />
      <Navbar fluid rounded={false}>
        {installedWebApp ? null : (
          <NavbarBrand
            {...({ as: Link, to: "/scratchpad" } as unknown as { href: string })}
            className="no-underline"
          >
            Donna
          </NavbarBrand>
        )}
        <ul className="m-0 flex list-none flex-wrap items-center gap-x-4 gap-y-3 p-0">
          {links.map((link) => (
            <NavbarLink
              key={link.to}
              {...routerLink(link.to)}
              active={Boolean(matchRoute({ to: link.to, fuzzy: true }))}
            >
              {link.label}
            </NavbarLink>
          ))}
          <li>
            <Button color="light" type="button" onClick={() => void auth.logOut()}>
              Log out
            </Button>
          </li>
        </ul>
      </Navbar>
      <div className="flex min-h-0 flex-1 flex-col">{children}</div>
    </div>
  );
}
