import {
  createRootRoute,
  createRoute,
  createRouter,
  redirect,
} from "@tanstack/react-router";
import { Root } from "./Root";
import { Approvals } from "./screens/Approvals";
import { CaptureDetail } from "./screens/CaptureDetail";
import { Inbox } from "./screens/Inbox";
import { Memory } from "./screens/Memory";
import { Settings } from "./screens/Settings";

const rootRoute = createRootRoute({
  component: Root,
});

const indexRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/",
  beforeLoad: () => {
    throw redirect({ to: "/inbox" });
  },
});

const inboxRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/inbox",
  component: Inbox,
});

const captureRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/inbox/$captureId",
  component: CaptureDetail,
});

const approvalsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/approvals",
  component: Approvals,
});

const memoryRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/memory",
  component: Memory,
});

const settingsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/settings",
  component: Settings,
});

const routeTree = rootRoute.addChildren([
  indexRoute,
  inboxRoute,
  captureRoute,
  approvalsRoute,
  memoryRoute,
  settingsRoute,
]);

export const router = createRouter({
  routeTree,
  scrollRestoration: true,
  defaultPreloadStaleTime: 0,
});

declare module "@tanstack/react-router" {
  interface Register {
    router: typeof router;
  }
}
