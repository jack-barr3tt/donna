import { Link, useRouterState } from "@tanstack/react-router";
import { Navbar, NavbarBrand, NavbarLink } from "flowbite-react";
import type { ReactNode } from "react";

const links = [
  { to: "/inbox", label: "Inbox" },
  { to: "/approvals", label: "Approvals" },
  { to: "/memory", label: "Memory" },
  { to: "/settings", label: "Settings" },
] as const;

function routerLink(to: (typeof links)[number]["to"]) {
  // Flowbite types NavbarLink as an anchor; TanStack Router's Link uses `to`.
  return { as: Link, to } as unknown as { href: string };
}

export default function Shell({ children }: { children: ReactNode }) {
  const pathname = useRouterState({ select: (state) => state.location.pathname });

  return (
    <div className="min-h-svh">
      <Navbar fluid rounded={false}>
        <NavbarBrand as="p">Donna</NavbarBrand>
        <ul className="m-0 flex list-none flex-wrap gap-x-4 gap-y-3 p-0">
          {links.map((link) => (
            <NavbarLink
              key={link.to}
              {...routerLink(link.to)}
              active={pathname === link.to}
            >
              {link.label}
            </NavbarLink>
          ))}
        </ul>
      </Navbar>
      <div className="px-5 pt-6 pb-10">{children}</div>
    </div>
  );
}
