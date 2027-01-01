import { Link, useMatchRoute } from "@tanstack/react-router";
import { Navbar, NavbarBrand, NavbarLink } from "flowbite-react";
import type { ReactNode } from "react";
import { useInstalledWebApp } from "../../lib/installedWebApp";
import { ScratchpadFlush } from "../ScratchpadFlush";
import { ReviewNavLabel } from "./ReviewNavLabel";

const links = [
  { to: "/scratchpad", label: "Scratchpad" },
  { to: "/chats", label: "Chats" },
  { to: "/review", label: <ReviewNavLabel /> },
  { to: "/settings", label: "Manage" },
] as const;

function routerLink(to: (typeof links)[number]["to"]) {
  // Flowbite types NavbarLink as an anchor; TanStack Router's Link uses `to`.
  return { as: Link, to } as unknown as { href: string };
}

export default function Shell({ children }: { children: ReactNode }) {
  const matchRoute = useMatchRoute();
  const installedWebApp = useInstalledWebApp();

  return (
    <div className="flex h-dvh flex-col overflow-hidden">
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
        </ul>
      </Navbar>
      <div className="flex min-h-0 flex-1 flex-col">{children}</div>
    </div>
  );
}
